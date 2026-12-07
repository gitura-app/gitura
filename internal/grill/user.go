package grill

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"gitura/internal/db"
	"gitura/internal/model"
)

// Action types. Answers, notes, defers and visual feedback are staged and sent together; the others are
// sent the moment the user asks.
const (
	ActionAnswer         = "answer"
	ActionNote           = "note"
	ActionDefer          = "defer"
	ActionVisualFeedback = "visual_feedback"
	ActionExplore        = "explore"
	ActionVisualize      = "visualize"
	ActionFinish         = "finish"
)

const maxStaged = 200

var stageable = []string{ActionAnswer, ActionNote, ActionDefer, ActionVisualFeedback}

// checkAction validates a user's action against the grill's questions, returning it with its text trimmed.
func checkAction(specs map[string]model.GrillQuestionSpec, a model.GrillAction) (model.GrillAction, error) {
	a.Text = strings.TrimSpace(a.Text)
	spec, err := actionTarget(specs, a)
	if err != nil {
		return a, err
	}
	switch a.Type {
	case ActionAnswer:
		return a, checkAnswer(spec, a.Answer)
	case ActionNote, ActionVisualFeedback:
		if a.Text == "" {
			return a, errors.New("validation: the message is empty")
		}
		return a, checkLen("text", a.Text, maxText)
	case ActionExplore:
		if len(spec.Options) == 0 {
			return a, errors.New("validation: a question without options has nothing to compare")
		}
	}
	if a.Answer != nil || a.Text != "" {
		return a, fmt.Errorf("validation: a %s action takes no answer or text", a.Type)
	}
	return a, nil
}

// actionTarget returns the question a is about; a zero spec for an action about the whole grill.
func actionTarget(specs map[string]model.GrillQuestionSpec, a model.GrillAction) (model.GrillQuestionSpec, error) {
	spec, asks := specs[a.QuestionID]
	switch a.Type {
	case ActionAnswer, ActionNote, ActionDefer, ActionExplore:
		if !asks {
			return spec, fmt.Errorf("%w: question %q", ErrNotFound, a.QuestionID)
		}
	case ActionVisualFeedback, ActionVisualize, ActionFinish:
		if a.QuestionID != "" {
			return spec, fmt.Errorf("validation: a %s action is about no question", a.Type)
		}
	default:
		return spec, fmt.Errorf("validation: action type %q is unknown", a.Type)
	}
	return spec, nil
}

// Stage adds an action to what waits to be sent. A question's answer or defer replaces the one staged
// before it.
func (s *Store) Stage(ctx context.Context, id string, a model.GrillAction) error {
	if !slices.Contains(stageable, a.Type) {
		return fmt.Errorf("validation: a %s action is sent at once, not staged", a.Type)
	}
	return s.editStaged(ctx, id, func(specs map[string]model.GrillQuestionSpec, staged []model.GrillAction) ([]model.GrillAction, error) {
		a, err := checkAction(specs, a)
		if err != nil {
			return nil, err
		}
		if a.Type == ActionAnswer || a.Type == ActionDefer {
			staged = slices.DeleteFunc(staged, func(o model.GrillAction) bool {
				return o.QuestionID == a.QuestionID && (o.Type == ActionAnswer || o.Type == ActionDefer)
			})
		}
		if len(staged) >= maxStaged {
			return nil, fmt.Errorf("validation: at most %d changes can wait to be sent", maxStaged)
		}
		a.ID = uuid.NewString()
		return append(staged, a), nil
	})
}

// Unstage drops one staged action; one already gone is no error, since another window may have sent it.
func (s *Store) Unstage(ctx context.Context, id, actionID string) error {
	return s.editStaged(ctx, id, func(_ map[string]model.GrillQuestionSpec, staged []model.GrillAction) ([]model.GrillAction, error) {
		return slices.DeleteFunc(staged, func(a model.GrillAction) bool { return a.ID == actionID }), nil
	})
}

// Discard drops every staged action on a question.
func (s *Store) Discard(ctx context.Context, id, questionID string) error {
	return s.editStaged(ctx, id, func(_ map[string]model.GrillQuestionSpec, staged []model.GrillAction) ([]model.GrillAction, error) {
		return slices.DeleteFunc(staged, func(a model.GrillAction) bool { return a.QuestionID == questionID }), nil
	})
}

func (s *Store) editStaged(ctx context.Context, id string, edit func(map[string]model.GrillQuestionSpec, []model.GrillAction) ([]model.GrillAction, error)) error {
	return s.openTx(ctx, id, func(q *db.Queries, r db.GrillSession) error {
		specs, err := questionSpecs(ctx, q, id)
		if err != nil {
			return err
		}
		var staged []model.GrillAction
		if err := json.Unmarshal([]byte(r.Staged), &staged); err != nil {
			return err
		}
		if staged, err = edit(specs, staged); err != nil {
			return err
		}
		return saveStaged(ctx, q, id, staged)
	})
}

func saveStaged(ctx context.Context, q *db.Queries, id string, staged []model.GrillAction) error {
	if staged == nil {
		staged = []model.GrillAction{}
	}
	b, err := json.Marshal(staged)
	if err != nil {
		return err
	}
	return q.SetGrillStaged(ctx, db.SetGrillStagedParams{Staged: string(b), ID: id})
}

// Send sends every staged action to the agent, followed by a request to write the design doc and end the
// grill when finish is set.
func (s *Store) Send(ctx context.Context, id string, finish bool) error {
	return s.openTx(ctx, id, func(q *db.Queries, r db.GrillSession) error {
		var actions []model.GrillAction
		if err := json.Unmarshal([]byte(r.Staged), &actions); err != nil {
			return err
		}
		if finish {
			actions = append(actions, model.GrillAction{Type: ActionFinish})
		}
		if len(actions) == 0 {
			return errors.New("validation: there is nothing to send")
		}
		if err := s.send(ctx, q, r, actions); err != nil {
			return err
		}
		return saveStaged(ctx, q, id, nil)
	})
}

// Ask sends one note on a question to the agent at once, leaving what is staged alone.
func (s *Store) Ask(ctx context.Context, id, questionID, text string) error {
	return s.sendNow(ctx, id, model.GrillAction{Type: ActionNote, QuestionID: questionID, Text: text})
}

// Explore asks the agent to compare a question's options.
func (s *Store) Explore(ctx context.Context, id, questionID string) error {
	return s.sendNow(ctx, id, model.GrillAction{Type: ActionExplore, QuestionID: questionID})
}

// Visualize asks the agent to draw the visual, or redraw it with the latest decisions.
func (s *Store) Visualize(ctx context.Context, id string) error {
	return s.sendNow(ctx, id, model.GrillAction{Type: ActionVisualize})
}

func (s *Store) sendNow(ctx context.Context, id string, a model.GrillAction) error {
	return s.openTx(ctx, id, func(q *db.Queries, r db.GrillSession) error {
		return s.send(ctx, q, r, []model.GrillAction{a})
	})
}

// send logs actions as one send and applies them: answers, defers and draw requests take effect at once,
// and notes join their discussion, so the user sees them before the agent replies.
func (s *Store) send(ctx context.Context, q *db.Queries, r db.GrillSession, actions []model.GrillAction) error {
	specs, err := questionSpecs(ctx, q, r.ID)
	if err != nil {
		return err
	}
	visual, err := readVisual(r.Visual)
	if err != nil {
		return err
	}
	now := s.stamp()
	for i, a := range actions {
		staged := a.ID != ""
		if a, err = checkAction(specs, a); err != nil && staged && a.QuestionID != "" {
			// A staged answer can go stale when the agent rewrites its question's options.
			return fmt.Errorf("%w; question %q changed since you staged it, so pick again", err, a.QuestionID)
		}
		if err != nil {
			return err
		}
		a.ID = ""
		actions[i] = a
		if err := s.apply(ctx, q, r.ID, a, &visual, now); err != nil {
			return err
		}
	}
	if err := writeVisual(ctx, q, r.ID, visual, r.VisualHtml); err != nil {
		return err
	}
	_, err = appendEvent(ctx, q, r.ID, "", KindSend, sendData{Actions: actions, Subagent: r.UseSubagent}, now)
	return err
}

func (s *Store) apply(ctx context.Context, q *db.Queries, id string, a model.GrillAction, visual *visualMeta, now string) error {
	switch a.Type {
	case ActionAnswer:
		b, err := json.Marshal(a.Answer)
		if err != nil {
			return err
		}
		visual.OutOfDate = visual.Version > 0
		return q.SetGrillQuestionAnswer(ctx, db.SetGrillQuestionAnswerParams{Status: "answered", Answer: string(b), SessionID: id, ID: a.QuestionID})
	case ActionDefer:
		return q.SetGrillQuestionAnswer(ctx, db.SetGrillQuestionAnswerParams{Status: "deferred", Answer: "", SessionID: id, ID: a.QuestionID})
	case ActionNote:
		_, err := appendEvent(ctx, q, id, a.QuestionID, KindMessage, messageData{Author: "user", Body: a.Text}, now)
		return err
	case ActionVisualFeedback:
		visual.Drawing = true
		_, err := appendEvent(ctx, q, id, "", KindMessage, messageData{Author: "user", Body: a.Text}, now)
		return err
	case ActionExplore:
		return q.SetGrillQuestionExploring(ctx, db.SetGrillQuestionExploringParams{SessionID: id, ID: a.QuestionID})
	case ActionVisualize:
		visual.Drawing = true
	}
	return nil
}

// SetUseSubagent records whether the agent should draw and research in a subagent.
func (s *Store) SetUseSubagent(ctx context.Context, id string, on bool) error {
	return s.tx(ctx, id, false, func(q *db.Queries) error {
		return q.SetGrillUseSubagent(ctx, db.SetGrillUseSubagentParams{UseSubagent: on, ID: id})
	})
}
