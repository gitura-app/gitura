package grill

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/guide"
	"app/internal/model"
)

const instructions = `Grills: gitura shows the user an interview that settles a topic (a plan, a decision, an idea, a design)
before anyone acts on it. You ask questions with lettered options,
ratings and a recommendation; the user answers them in any order, discusses them with you, and sends
their changes in batches. At the end you write a doc of what was decided.

1. start_grill with the topic, the user's intent, the project directory, the doc path and round 1: every
   question that assumes no other question's answer.
2. Loop on wait_for_grill_events with the last_seq from start_grill, then from each wait. Every send is
   user input: act on it in that turn. gitura already applied its answers, defers and notes; reply to
   each note, write explore rows, add the next round (questions whose deps are settled) and call
   update_grill once with all of it, for every send the wait returned, then wait again. Passing that
   wait's last_seq as after_seq to update_grill, or to the next wait, acknowledges its sends, which ends
   the user's "Working" state.
3. visualize and visual_feedback ask you to draw the visual (set_visual); continue asks for the next
   round even if you judged the tree walked; finish asks you to write the doc, then call finish_grill.
No sends after a timeout only means the timeout passed: wait again.`

// MCPTools returns the grill tools for the guide MCP server; open shows a grill to the user.
func MCPTools(store *Store, open func(sessionID string)) guide.MCPTools {
	t := tools{store: store, open: open}
	return guide.MCPTools{Instructions: instructions, Add: func(s *mcp.Server) {
		mcp.AddTool(s, &mcp.Tool{Name: "start_grill", Description: "Start a grill and show it to the user, with its first round of questions."}, t.start)
		mcp.AddTool(s, &mcp.Tool{Name: "update_grill", Description: "Add or revise questions, reply in discussions, write explore rows, reopen questions, update terms and the note. Send everything from one wait's sends in one call, with its last_seq as after_seq."}, t.update)
		mcp.AddTool(s, &mcp.Tool{Name: "wait_for_grill_events", Description: "Wait for the user's sends after after_seq; acknowledges every send up to after_seq. Returns no sends when the timeout passes first."}, t.wait)
		mcp.AddTool(s, &mcp.Tool{Name: "set_visual", Description: "Publish a new version of the grill's visual (html or html_path), or mark a draw started or failed."}, t.setVisual)
		mcp.AddTool(s, &mcp.Tool{Name: "finish_grill", Description: "End the grill once the doc is written."}, t.finish)
		mcp.AddTool(s, &mcp.Tool{Name: "get_grill", Description: "Get a grill's questions, answers, discussions and status; the visual's HTML is left out."}, t.get)
		mcp.AddTool(s, &mcp.Tool{Name: "list_grills", Description: "List grills, most recently changed first, to resume one."}, t.list)
	}}
}

type tools struct {
	store *Store
	open  func(string)
}

type startIn struct {
	Topic     string                    `json:"topic" jsonschema:"what the grill decides, a short title"`
	Intent    string                    `json:"intent,omitempty" jsonschema:"why this grill exists, 1-2 sentences in the user's words"`
	Project   string                    `json:"project" jsonschema:"absolute path of the project directory"`
	Doc       string                    `json:"doc,omitempty" jsonschema:"where the doc of what was decided goes, relative to project; default docs/grill.md"`
	Axes      []model.GrillAxis         `json:"axes,omitempty" jsonschema:"what options are rated on; default ux, correct, risk, cost, which fit software. Fixed for the whole grill"`
	Terms     []model.GrillTerm         `json:"terms,omitempty"`
	Questions []model.GrillQuestionSpec `json:"questions" jsonschema:"round 1: every question that assumes no other question's answer"`
	Note      string                    `json:"note,omitempty" jsonschema:"one sentence shown above the questions"`
}

type startOut struct {
	GrillID   string `json:"grill_id"`
	LastSeq   int64  `json:"last_seq"`
	Doc       string `json:"doc"`
	Questions int    `json:"questions"`
}

func (t tools) start(ctx context.Context, _ *mcp.CallToolRequest, in startIn) (*mcp.CallToolResult, startOut, error) {
	g, err := t.store.Create(ctx, Start{
		Topic: in.Topic, Intent: in.Intent, Doc: in.Doc, Project: in.Project, Axes: in.Axes, Terms: in.Terms, Questions: in.Questions, Note: in.Note,
	})
	if err != nil {
		return nil, startOut{}, err
	}
	if t.open != nil {
		t.open(g.ID)
	}
	return nil, startOut{GrillID: g.ID, LastSeq: g.LastSeq, Doc: g.Doc, Questions: len(g.Questions)}, nil
}

type updateIn struct {
	GrillID   string                    `json:"grill_id"`
	Questions []model.GrillQuestionSpec `json:"questions,omitempty" jsonschema:"new questions (the next round) and new versions of known ones by id; a changed rec on an unanswered question is marked updated for the user, and reopens one whose answer was to accept the rec; changed option keys clear its explore rows"`
	Reopen    []string                  `json:"reopen,omitempty" jsonschema:"ids of answered questions to ask again; their answers are cleared"`
	Answers   []Answered                `json:"answers,omitempty" jsonschema:"answers the user gave you outside gitura, e.g. in the terminal; sends already carry theirs"`
	Replies   []Reply                   `json:"replies,omitempty" jsonschema:"your replies in discussions, after the user's notes"`
	Explore   []Explored                `json:"explore,omitempty" jsonschema:"pros and cons for questions the user asked to compare"`
	Terms     []model.GrillTerm         `json:"terms,omitempty" jsonschema:"settled vocabulary; a known term is replaced"`
	Note      *string                   `json:"note,omitempty" jsonschema:"one sentence shown above the questions, e.g. that every branch is settled; empty clears it"`
	Settled   *bool                     `json:"settled,omitempty" jsonschema:"true when every branch is settled and the doc is next: the user's main button then writes the doc instead of asking for another round; new questions clear it"`
	AfterSeq  int64                     `json:"after_seq,omitempty" jsonschema:"last_seq from the wait whose sends this update handles, once it handles all of them; acknowledges them so the user can send again"`
}

type updateOut struct {
	Questions int `json:"questions"`
	Open      int `json:"open" jsonschema:"questions without an answer"`
}

func (t tools) update(ctx context.Context, _ *mcp.CallToolRequest, in updateIn) (*mcp.CallToolResult, updateOut, error) {
	err := t.store.Update(ctx, in.GrillID, Update{
		Questions: in.Questions, Reopen: in.Reopen, Answers: in.Answers, Replies: in.Replies, Explore: in.Explore, Terms: in.Terms, Note: in.Note,
		Settled: in.Settled, AfterSeq: in.AfterSeq,
	})
	if err != nil {
		return nil, updateOut{}, err
	}
	g, err := t.store.Get(ctx, in.GrillID)
	if err != nil {
		return nil, updateOut{}, err
	}
	out := updateOut{Questions: len(g.Questions)}
	for _, q := range g.Questions {
		if q.Status != "answered" {
			out.Open++
		}
	}
	return nil, out, nil
}

type waitIn struct {
	GrillID        string `json:"grill_id"`
	AfterSeq       int64  `json:"after_seq" jsonschema:"last_seq from the previous call, once you handled its sends"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty" jsonschema:"how long to wait for a send, 1-300 (default 50)"`
}

type waitOut struct {
	Sends   []Send `json:"sends" jsonschema:"each send's actions: answer, note, defer, explore, visualize, visual_feedback, continue, finish"`
	LastSeq int64  `json:"last_seq"`
	Status  string `json:"status"`
}

func (t tools) wait(ctx context.Context, _ *mcp.CallToolRequest, in waitIn) (*mcp.CallToolResult, waitOut, error) {
	timeout := time.Duration(min(max(in.TimeoutSeconds, 0), 300)) * time.Second
	if timeout == 0 {
		timeout = 50 * time.Second
	}
	sends, err := t.store.Wait(ctx, in.GrillID, in.AfterSeq, timeout)
	if err != nil {
		return nil, waitOut{}, err
	}
	g, err := t.store.Get(ctx, in.GrillID)
	if err != nil {
		return nil, waitOut{}, err
	}
	out := waitOut{Sends: sends, LastSeq: in.AfterSeq, Status: g.Status}
	for _, s := range sends {
		out.LastSeq = s.Seq
	}
	return nil, out, nil
}

type setVisualIn struct {
	GrillID  string `json:"grill_id"`
	Kind     string `json:"kind,omitempty" jsonschema:"prototype (a user interface) or diagram; required with the first version"`
	HTML     string `json:"html,omitempty" jsonschema:"the whole self-contained HTML page"`
	HTMLPath string `json:"html_path,omitempty" jsonschema:"absolute path of an HTML file to read instead of html, e.g. one a subagent wrote"`
	Note     string `json:"note,omitempty" jsonschema:"with a new version: one line on what changed. Without: why a draw failed"`
	Drawing  bool   `json:"drawing,omitempty" jsonschema:"without html: true when a draw starts, false when it ended without a new version"`
}

type setVisualOut struct {
	Version int `json:"version"`
}

func (t tools) setVisual(ctx context.Context, _ *mcp.CallToolRequest, in setVisualIn) (*mcp.CallToolResult, setVisualOut, error) {
	html := in.HTML
	if in.HTMLPath != "" {
		if html != "" {
			return nil, setVisualOut{}, errors.New("validation: give html or html_path, not both")
		}
		var err error
		if html, err = readHTML(in.HTMLPath); err != nil {
			return nil, setVisualOut{}, err
		}
	}
	var err error
	if html != "" {
		err = t.store.SetVisual(ctx, in.GrillID, in.Kind, html, in.Note)
	} else {
		err = t.store.SetDrawing(ctx, in.GrillID, in.Drawing, in.Note)
	}
	if err != nil {
		return nil, setVisualOut{}, err
	}
	g, err := t.store.Get(ctx, in.GrillID)
	return nil, setVisualOut{Version: g.Visual.Version}, err
}

func readHTML(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("validation: html_path %q must be absolute", path)
	}
	// #nosec G304 -- the agent runs as this user and could read the file anyway; the size is capped.
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("notfound: %w", err)
	}
	if err != nil {
		return "", fmt.Errorf("io: %w", err)
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxVisual+1))
	if err != nil {
		return "", fmt.Errorf("io: %w", err)
	}
	return string(b), nil
}

type finishIn struct {
	GrillID string `json:"grill_id"`
	Doc     string `json:"doc,omitempty" jsonschema:"where you wrote the doc, if not the path the grill started with"`
}

type finishOut struct {
	Doc string `json:"doc"`
}

func (t tools) finish(ctx context.Context, _ *mcp.CallToolRequest, in finishIn) (*mcp.CallToolResult, finishOut, error) {
	if err := t.store.Finish(ctx, in.GrillID, in.Doc); err != nil {
		return nil, finishOut{}, err
	}
	path, err := t.store.DocPath(ctx, in.GrillID)
	return nil, finishOut{Doc: path}, err
}

type grillIDIn struct {
	GrillID string `json:"grill_id"`
}

func (t tools) get(ctx context.Context, _ *mcp.CallToolRequest, in grillIDIn) (*mcp.CallToolResult, model.GrillSession, error) {
	g, err := t.store.Get(ctx, in.GrillID)
	// The HTML runs to hundreds of lines the agent never needs back.
	g.Visual.HTML = ""
	return nil, g, err
}

type listOut struct {
	Grills []model.GrillSummary `json:"grills"`
}

func (t tools) list(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, listOut, error) {
	gs, err := t.store.List(ctx)
	return nil, listOut{Grills: gs}, err
}
