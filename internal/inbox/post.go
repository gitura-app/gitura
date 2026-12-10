package inbox

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"app/internal/model"
)

const (
	maxLine     = 300
	maxMarkdown = 256 << 10
	maxActions  = 8
	maxLinks    = 20
	maxArgv     = 64
	// MaxPostBytes caps the JSON `gitura inbox post` reads.
	MaxPostBytes = 1 << 20
)

var actionID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func checkLen(name, v string, limit int) error {
	if len(v) > limit {
		return fmt.Errorf("validation: %s is longer than %d bytes", name, limit)
	}
	return nil
}

// normalize trims and validates a post, filling its defaults.
func normalize(p model.InboxPost) (model.InboxPost, error) {
	p.Key, p.Source, p.Title, p.Summary = strings.TrimSpace(p.Key), strings.TrimSpace(p.Source), strings.TrimSpace(p.Title), strings.TrimSpace(p.Summary)
	if p.Source == "" || p.Title == "" {
		return p, errors.New("validation: source and title are required")
	}
	err := errors.Join(
		checkLen("key", p.Key, maxLine), checkLen("source", p.Source, maxLine), checkLen("title", p.Title, maxLine), checkLen("summary", p.Summary, maxLine),
		checkLen("body_md", p.BodyMD, maxMarkdown), checkLinks(p.Links), checkActions(p.Actions), CheckReplyCommand(p.ReplyCommand),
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
	for i := range p.Actions {
		if p.Actions[i].Style == "" {
			p.Actions[i].Style = "default"
		}
	}
	if p.AllowReply == nil {
		yes := true
		p.AllowReply = &yes
	}
	return p, nil
}

func checkLinks(links []model.InboxLink) error {
	if len(links) > maxLinks {
		return fmt.Errorf("validation: an item has at most %d links", maxLinks)
	}
	for i, l := range links {
		u, err := url.Parse(l.URL)
		// Links open from the app, so only web URLs: no file:, javascript: or custom schemes.
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("validation: links[%d].url %q must be an http or https URL", i, l.URL)
		}
		if strings.TrimSpace(l.Label) == "" {
			return fmt.Errorf("validation: links[%d].label is required", i)
		}
		if err := errors.Join(checkLen(fmt.Sprintf("links[%d].label", i), l.Label, maxLine), checkLen(fmt.Sprintf("links[%d].url", i), l.URL, 4096)); err != nil {
			return err
		}
	}
	return nil
}

func checkActions(actions []model.InboxAction) error {
	if len(actions) > maxActions {
		return fmt.Errorf("validation: an item has at most %d actions", maxActions)
	}
	seen := map[string]bool{}
	for i, a := range actions {
		if !actionID.MatchString(a.ID) || seen[a.ID] {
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
		if err := errors.Join(checkLen(fmt.Sprintf("actions[%d].label", i), a.Label, maxLine), checkLen(fmt.Sprintf("actions[%d].message", i), a.Message, maxMarkdown)); err != nil {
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
		if err := checkLen(fmt.Sprintf("reply_command.argv[%d]", i), a, 4096); err != nil {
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
