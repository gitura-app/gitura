package inbox

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"app/internal/agentstore"
	"app/internal/model"
)

const (
	maxLine     = 300
	maxMarkdown = 256 << 10
	maxActions  = 8
	maxLinks    = 20
	maxArgv     = 64
	maxURL      = 4096
	// MaxPostBytes caps the JSON `gitura inbox post` and `reply` read.
	MaxPostBytes = 1 << 20
)

var (
	idPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	// An owner has an underscore only when it is an enterprise managed user, such as octocat_acme.
	repoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,38}/[A-Za-z0-9._-]{1,100}$`)
)

// normalize trims and validates a post, filling its defaults.
func normalize(p model.InboxPost) (model.InboxPost, error) {
	p.Key, p.Source, p.Title, p.Summary = strings.TrimSpace(p.Key), strings.TrimSpace(p.Source), strings.TrimSpace(p.Title), strings.TrimSpace(p.Summary)
	p.Repo, p.Session = strings.TrimSpace(p.Repo), trimSession(p.Session)
	if p.Source == "" || p.Title == "" {
		return p, errors.New("validation: source and title are required")
	}
	err := errors.Join(
		agentstore.CheckLen("key", p.Key, maxLine), agentstore.CheckLen("source", p.Source, maxLine), agentstore.CheckLen("title", p.Title, maxLine), agentstore.CheckLen("summary", p.Summary, maxLine),
		agentstore.CheckLen("body_md", p.BodyMD, maxMarkdown), checkLinks(p.Links), checkRepo(p.Repo), checkSession(p.Session), checkActions(p.Actions), CheckReplyCommand(p.ReplyCommand),
	)
	if err != nil {
		return p, err
	}
	if p.Links == nil {
		p.Links = []model.InboxLink{}
	}
	if p.Actions == nil {
		p.Actions = []model.InboxAction{}
	}
	defaultStyles(p.Actions)
	if p.AllowReply == nil {
		yes := true
		p.AllowReply = &yes
	}
	return p, nil
}

func defaultStyles(actions []model.InboxAction) {
	for i := range actions {
		if actions[i].Style == "" {
			actions[i].Style = "default"
		}
	}
}

func checkLinks(links []model.InboxLink) error {
	if len(links) > maxLinks {
		return fmt.Errorf("validation: an item has at most %d links", maxLinks)
	}
	for i, l := range links {
		if err := checkWebURL(fmt.Sprintf("links[%d].url", i), l.URL); err != nil {
			return err
		}
		if strings.TrimSpace(l.Label) == "" {
			return fmt.Errorf("validation: links[%d].label is required", i)
		}
		if err := agentstore.CheckLen(fmt.Sprintf("links[%d].label", i), l.Label, maxLine); err != nil {
			return err
		}
	}
	return nil
}

// checkWebURL refuses file:, javascript: and custom schemes, since the URL opens from the app.
func checkWebURL(name, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("validation: %s %q must be an http or https URL", name, raw)
	}
	return agentstore.CheckLen(name, raw, maxURL)
}

// checkRepo validates a trimmed owner/repo; "" is none.
func checkRepo(repo string) error {
	if repo == "" {
		return nil
	}
	if !repoPattern.MatchString(repo) || strings.HasSuffix(repo, "/.") || strings.HasSuffix(repo, "/..") {
		return fmt.Errorf("validation: repo %q must be a GitHub repository as owner/repo", repo)
	}
	return nil
}

func trimSession(s *model.InboxSession) *model.InboxSession {
	if s == nil {
		return nil
	}
	return &model.InboxSession{App: strings.TrimSpace(s.App), ID: strings.TrimSpace(s.ID), URL: strings.TrimSpace(s.URL)}
}

// checkSession validates a trimmed session; nil is none.
func checkSession(s *model.InboxSession) error {
	if s == nil {
		return nil
	}
	if !idPattern.MatchString(s.App) {
		return fmt.Errorf("validation: session.app %q must be 1-64 letters, digits, dot, underscore or dash", s.App)
	}
	if s.ID == "" {
		return errors.New("validation: session.id is required")
	}
	if strings.ContainsFunc(s.ID, unicode.IsControl) {
		return fmt.Errorf("validation: session.id %q must be one line without control characters", s.ID)
	}
	if err := agentstore.CheckLen("session.id", s.ID, maxLine); err != nil || s.URL == "" {
		return err
	}
	return checkWebURL("session.url", s.URL)
}

func checkActions(actions []model.InboxAction) error {
	if len(actions) > maxActions {
		return fmt.Errorf("validation: an item has at most %d actions", maxActions)
	}
	seen := map[string]bool{}
	for i, a := range actions {
		if !idPattern.MatchString(a.ID) || seen[a.ID] {
			return fmt.Errorf("validation: actions[%d].id %q must be 1-64 letters, digits, dot, underscore or dash, unique in the item", i, a.ID)
		}
		seen[a.ID] = true
		if strings.TrimSpace(a.Label) == "" {
			return fmt.Errorf("validation: actions[%d].label is required", i)
		}
		switch a.Style {
		case "", "default", "primary", "danger":
		default:
			return fmt.Errorf("validation: actions[%d].style %q must be default, primary or danger", i, a.Style)
		}
		if err := errors.Join(agentstore.CheckLen(fmt.Sprintf("actions[%d].label", i), a.Label, maxLine), agentstore.CheckLen(fmt.Sprintf("actions[%d].message", i), a.Message, maxMarkdown)); err != nil {
			return err
		}
	}
	return nil
}

// CheckReplyCommand validates a reply command; nil is none.
func CheckReplyCommand(c *model.InboxReplyCommand) error {
	if c == nil {
		return nil
	}
	if len(c.Argv) == 0 || c.Argv[0] == "" {
		return errors.New("validation: reply_command.argv needs a program")
	}
	if len(c.Argv) > maxArgv {
		return fmt.Errorf("validation: reply_command.argv has more than %d entries", maxArgv)
	}
	for i, a := range c.Argv {
		if err := agentstore.CheckLen(fmt.Sprintf("reply_command.argv[%d]", i), a, 4096); err != nil {
			return err
		}
	}
	if c.Cwd != "" && !filepath.IsAbs(c.Cwd) {
		return fmt.Errorf("validation: reply_command.cwd %q must be absolute", c.Cwd)
	}
	return nil
}

// Message is the plain text a response sends to the agent that posted it: self-contained, so a reply command
// that only reads stdin knows which item and what the user decided.
func Message(it model.InboxItem, action *model.InboxAction, text string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The user responded to a gitura inbox item.\n\nItem: %s\n", it.ID)
	if it.Key != "" {
		fmt.Fprintf(&b, "Key: %s\n", it.Key)
	}
	fmt.Fprintf(&b, "Source: %s\nTitle: %s\n", it.Source, it.Title)
	if action != nil {
		fmt.Fprintf(&b, "\nAction: %s (%s)\n", action.Label, action.ID)
		if action.Message != "" {
			fmt.Fprintf(&b, "%s\n", action.Message)
		}
	}
	if text != "" {
		fmt.Fprintf(&b, "\nReply from the user:\n%s\n", text)
	}
	return b.String()
}
