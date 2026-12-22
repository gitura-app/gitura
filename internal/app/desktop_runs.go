package app

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"

	"app/internal/logger"
	"app/internal/model"
	"app/internal/review"
	"app/internal/runner"
)

// RunCommands launches one or more commands in parallel against
// the same input text. For each command a pending RunResult with
// Running=true is emitted immediately via the "command:run:pending" event.
// While each process runs, raw stdout/stderr chunks are emitted via the
// "command:run:output" event. When each process finishes, the completed
// result is emitted via the "command:run:complete" event.
//
// Returns the pending RunResult stubs (one per command) so the frontend can
// seed its run list synchronously before events arrive.
//
// Error prefixes: "validation:" — empty command names; "settings:" — load failure; else as the review's LoadPR.
func (a *App) RunCommands(commandNames []string, input string, runCtx model.RunContext) ([]model.RunResult, error) {
	if len(commandNames) == 0 {
		return nil, fmt.Errorf("validation: at least one command name required")
	}
	if err := a.loadConfig(); err != nil {
		return nil, fmt.Errorf("settings: load: %w", err)
	}

	loaded, localPath, err := a.runTarget(runCtx)
	if err != nil {
		return nil, err
	}

	vars := a.runVars(loaded, runCtx)

	// Build a lookup map for fast name -> command resolution.
	commands := a.conf().Commands
	cmdMap := make(map[string]model.CommandDTO, len(commands))
	for _, c := range commands {
		cmdMap[c.Name] = c
	}

	pendingResults := make([]model.RunResult, 0, len(commandNames))
	now := time.Now().UTC().Format(time.RFC3339)

	var wg sync.WaitGroup
	for _, name := range commandNames {
		cmd, ok := cmdMap[name]
		if !ok {
			logger.L.Warn("RunCommands: unknown command name", "name", name)
			continue
		}

		runID := uuid.NewString()

		// Create a cancellable context for this run and register the cancel func.
		cancelCtx, cancel := context.WithCancel(context.Background())
		a.runCancelsMu.Lock()
		a.runCancels[runID] = cancel
		a.runCancelsMu.Unlock()

		// Emit pending immediately so the frontend can show a spinner.
		pending := model.RunResult{
			RunID:        runID,
			CommandName:  cmd.Name,
			Input:        input,
			StartedAt:    now,
			Running:      true,
			ThreadRootID: runCtx.ThreadRootID,
			CommentID:    runCtx.CommentID,
		}
		pendingResults = append(pendingResults, pending)
		a.emit("command:run:pending", pending)

		wg.Add(1)
		go func(c model.CommandDTO, rID string, ctx context.Context, lp string, rc model.RunContext) {
			defer wg.Done()
			defer func() {
				a.runCancelsMu.Lock()
				delete(a.runCancels, rID)
				a.runCancelsMu.Unlock()
			}()
			result := runner.Run(ctx, c, input, lp, vars, func(stream string, chunk string) {
				a.emit("command:run:output", model.RunOutput{RunID: rID, Stream: stream, Chunk: chunk})
			})
			result.RunID = rID
			result.Running = false
			result.ThreadRootID = rc.ThreadRootID
			result.CommentID = rc.CommentID
			a.emit("command:run:complete", result)
			a.runNotice(result)
			logger.L.Info("run complete",
				"run_id", rID,
				"command", c.Name,
				"exit_code", result.ExitCode,
				"cancelled", result.Cancelled,
			)
		}(cmd, runID, cancelCtx, localPath, runCtx)
	}

	return pendingResults, nil
}

// runTarget returns the pull request or the local checkout a run is about, loaded, and the folder it runs in.
//
// Error prefixes: "conflict:" — the checkout is no longer open; else as review.Session.Ensure's.
func (a *App) runTarget(runCtx model.RunContext) (loaded review.Loaded, dir string, err error) {
	pr := runCtx.PR
	if pr == nil {
		local := a.Reviews().Local()
		loaded = local.Loaded()
		return loaded, loaded.LocalDir, local.CheckLocal(runCtx.LocalSession)
	}
	err = a.Reviews().With(*pr, func(s *review.Session) error {
		loaded, err = s.Ensure()
		return err
	})
	if err != nil {
		return review.Loaded{}, "", err
	}
	return loaded, a.prLocalPath(pr.Owner, pr.Repo, pr.Number), nil
}

// runVars fills every placeholder from loaded and runCtx, unknown ones with "", so none reaches the command as a
// literal "{{...}}".
func (a *App) runVars(loaded review.Loaded, runCtx model.RunContext) map[string]string {
	vars := make(map[string]string, len(runner.Variables))
	for _, v := range runner.Variables {
		vars[v.Name] = ""
	}
	if pr := loaded.PR; pr != nil {
		vars["pr_number"] = strconv.Itoa(pr.Number)
		vars["pr_title"] = pr.Title
		vars["pr_url"] = pr.HTMLURL
		vars["repo"] = pr.Owner + "/" + pr.Repo
		vars["head_branch"] = pr.HeadBranch
		vars["base_branch"] = pr.BaseBranch
		vars["author"] = pr.AuthorLogin
	}
	a.commentVars(vars, loaded.Threads, runCtx)

	return vars
}

// commentVars fills the commented file, line and author from runCtx's thread among threads, or else from its
// pending comment.
func (a *App) commentVars(vars map[string]string, threads []model.CommentThreadDTO, runCtx model.RunContext) {
	if runCtx.Path != "" {
		vars["file"] = runCtx.Path
		if runCtx.Line > 0 {
			vars["line"] = strconv.Itoa(runCtx.Line)
		}
		vars["comment_author"] = a.knownLogin()
	}
	for _, t := range threads {
		if t.RootID != runCtx.ThreadRootID || runCtx.ThreadRootID == 0 {
			continue
		}
		vars["file"] = t.Path
		if t.Line > 0 {
			vars["line"] = strconv.Itoa(t.Line)
		}
		for _, c := range t.Comments {
			if c.ID == runCtx.CommentID {
				vars["comment_author"] = c.AuthorLogin
			}
		}
	}
}

// CancelRun stops an in-flight command by its run ID.
// If the run has already finished or the ID is unknown, this is a no-op.
//
// Error prefix: "not_found:" — unknown or already-finished run ID.
func (a *App) CancelRun(runID string) error {
	a.runCancelsMu.Lock()
	cancel, ok := a.runCancels[runID]
	a.runCancelsMu.Unlock()
	if !ok {
		return fmt.Errorf("not_found: run %q is not in-flight", runID)
	}
	cancel()
	return nil
}
