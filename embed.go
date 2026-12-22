//go:build !bridge

package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"app/bootstrap"
	"app/internal/app"
	"app/internal/embed"
	"app/internal/live"
	"app/models"
)

// embedIdle is long enough for a page to reload, or for its program to move it to another pane.
const embedIdle = 30 * time.Second

// embedShutdown is how long a request may still run, such as a review being submitted, once the UI closes.
const embedShutdown = 10 * time.Second

// runEmbed runs `gitura embed`: the desktop's UI and JSON routes for another program on this machine. It prints
// their address, and exits once the last page or event stream has closed or stdin ends, as it does when the program
// dies.
func runEmbed(args []string) error {
	flags := flag.NewFlagSet("gitura embed", flag.ContinueOnError)
	ancestors := flags.String("ancestors", "", "comma-separated `origins` of the pages that may frame the UI")
	idle := flags.Duration("idle", embedIdle, "how `long` to stay after the last page closes; unsubmitted review comments keep it open longer")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *idle < 0 {
		return errors.New("--idle must not be negative")
	}
	origins, err := frameOrigins(*ancestors)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Outlives ctx: a review being submitted still talks to GitHub while the server shuts down.
	appCtx, stopApp := context.WithCancel(context.Background())
	defer stopApp()
	a, hub := app.New(githubClientID), live.NewHub()
	web, err := bootstrap.NewEmbedded(appCtx, a, hub)
	if err != nil {
		return err
	}
	defer func() { _ = web.Close() }()
	user, err := models.LocalUser(web.Context(appCtx))
	if err != nil {
		return err
	}
	if user.GitHubToken == nil {
		return errors.New("not signed in to GitHub: open gitura and sign in first")
	}
	a.Emit = func(name string, data any) { hub.Publish(user.ID, live.Event{Name: name, Data: data}) }
	a.Listening = func() bool { return hub.Listening(user.ID) }
	app.StartEmbedded(appCtx, a, web)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		return err
	}
	guard := &embed.Guard{Next: embeddedUI(web, spa(), func() error { return app.FollowStoredSignIn(a) }), Key: rand.Text(), Public: staticAsset, Port: port, Ancestors: origins, Idle: *idle, Busy: a.Reviews().Holding}
	return serveEmbedded(ctx, ln, guard)
}

// serveEmbedded prints the UI's address and serves it on ln until its page closes, stdin ends or ctx is done.
func serveEmbedded(ctx context.Context, ln net.Listener, guard *embed.Guard) error {
	srv := &http.Server{Handler: guard, ReadHeaderTimeout: 10 * time.Second}
	parentGone := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		close(parentGone)
	}()
	served := make(chan error, 1)
	idle := guard.Start()
	go func() { served <- srv.Serve(ln) }()
	fmt.Printf("http://127.0.0.1:%s/?key=%s\n", guard.Port, guard.Key)

	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	case <-idle:
	case <-parentGone:
	}
	done, cancel := context.WithTimeout(context.Background(), embedShutdown)
	defer cancel()
	guard.Stop()
	if err := srv.Shutdown(done); err != nil {
		log.Printf("gitura embed: closed with requests still open: %v", err)
	}
	return nil
}

// staticAsset reports whether path p is one of the built frontend's files, the same in every copy of gitura.
func staticAsset(p string) bool {
	return p != "/" && p != "/index.html" && !app.Routed(p)
}

// embeddedUI serves the desktop's routes and the frontend, which it tells it runs in a browser without the Wails
// runtime, as the server build's does.
// Before each route it runs follow, as the user signs in and out in the desktop app.
func embeddedUI(web http.Handler, files fs.FS, follow func() error) http.Handler {
	static := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case p == app.UIPrefix+"/build":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"server":true,"embedded":true}`)
		case app.Routed(p):
			if err := follow(); err != nil {
				log.Printf("gitura embed: could not follow the GitHub sign-in: %v", err)
			}
			web.ServeHTTP(w, r)
		default:
			static.ServeHTTP(w, r)
		}
	})
}

// frameOrigins splits and checks the --ancestors list, whose origins go into a response header.
func frameOrigins(list string) ([]string, error) {
	var origins []string
	for origin := range strings.SplitSeq(list, ",") {
		if origin == "" {
			continue
		}
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || origin != u.Scheme+"://"+u.Host || strings.ContainsAny(origin, " ;*") {
			return nil, fmt.Errorf("--ancestors: %q is not an origin such as http://127.0.0.1:8799", origin)
		}
		origins = append(origins, origin)
	}
	return origins, nil
}
