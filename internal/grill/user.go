package grill

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/db"

	"app/internal/agentstore"
	"app/internal/model"
	"app/models"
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
	ActionContinue       = "continue"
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
		return a, agentstore.CheckLen("text", a.Text, maxText)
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
	case ActionVisualFeedback, ActionVisualize, ActionFinish, ActionContinue:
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

// inputTx is openTx for the user's input, which a pending finish also closes: the agent ends the grill once it
// writes the doc, so anything sent after would go unread.
func (s *Store) inputTx(ctx context.Context, id string, fn func(context.Context, models.GrillSession) error) error {
	return s.openTx(ctx, id, func(ctx context.Context, r models.GrillSession) error {
		sends, err := s.Sends(ctx, id, r.HandledSeq)
		if err != nil {
			return err
		}
		for _, send := range sends {
			if slices.ContainsFunc(send.Actions, func(a model.GrillAction) bool { return a.Type == ActionFinish }) {
				return errors.New("validation: the grill is finishing")
			}
		}
		return fn(ctx, r)
	})
}

func (s *Store) editStaged(ctx context.Context, id string, edit func(map[string]model.GrillQuestionSpec, []model.GrillAction) ([]model.GrillAction, error)) error {
	return s.inputTx(ctx, id, func(ctx context.Context, r models.GrillSession) error {
		specs, err := s.questionSpecs(ctx, id)
		if err != nil {
			return err
		}
		staged, err := edit(specs, r.Staged.V)
		if err != nil {
			return err
		}
		return s.saveStaged(ctx, id, staged)
	})
}

func (s *Store) saveStaged(ctx context.Context, id string, staged []model.GrillAction) error {
	if staged == nil {
		staged = []model.GrillAction{}
	}
	return s.setSession(ctx, id, db.Values{"staged": db.JSON[[]model.GrillAction]{V: staged}})
}

// Send sends every staged action to the agent, followed by a request to write the design doc and end the
// grill when finish is set.
func (s *Store) Send(ctx context.Context, id string, finish bool) error {
	return s.inputTx(ctx, id, func(ctx context.Context, r models.GrillSession) error {
		actions := r.Staged.V
		if finish {
			actions = append(actions, model.GrillAction{Type: ActionFinish})
		}
		if len(actions) == 0 {
			actions = []model.GrillAction{{Type: ActionContinue}}
		}
		if err := s.send(ctx, r, actions); err != nil {
			return err
		}
		return s.saveStaged(ctx, id, nil)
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
	return s.inputTx(ctx, id, func(ctx context.Context, r models.GrillSession) error {
		return s.send(ctx, r, []model.GrillAction{a})
	})
}

// send logs actions as one send and applies them: answers, defers and draw requests take effect at once,
// and notes join their discussion, so the user sees them before the agent replies.
func (s *Store) send(ctx context.Context, r models.GrillSession, actions []model.GrillAction) error {
	specs, err := s.questionSpecs(ctx, r.ID)
	if err != nil {
		return err
	}
	visual := r.Visual.V
	now := agentstore.Stamp(s.now())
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
		if err := s.apply(ctx, r.ID, a, &visual, now); err != nil {
			return err
		}
	}
	if err := s.setSession(ctx, r.ID, db.Values{"visual": db.JSON[models.GrillVisualMeta]{V: visual}}); err != nil {
		return err
	}
	return s.appendEvent(ctx, r.ID, "", KindSend, models.GrillDetail{Actions: actions, Subagent: r.UseSubagent}, now)
}

func (s *Store) apply(ctx context.Context, id string, a model.GrillAction, visual *models.GrillVisualMeta, now time.Time) error {
	switch a.Type {
	case ActionAnswer:
		visual.OutOfDate = visual.Version > 0
		return s.setAnswer(ctx, id, a.QuestionID, "answered", a.Answer)
	case ActionDefer:
		return s.setAnswer(ctx, id, a.QuestionID, "deferred", nil)
	case ActionNote:
		return s.appendEvent(ctx, id, a.QuestionID, KindMessage, models.GrillDetail{Author: "user", Body: a.Text}, now)
	case ActionVisualFeedback:
		visual.Drawing = true
		return s.appendEvent(ctx, id, "", KindMessage, models.GrillDetail{Author: "user", Body: a.Text}, now)
	case ActionExplore:
		_, err := s.question(id, a.QuestionID).Update(ctx, db.Values{"exploring": true})
		return err
	case ActionVisualize:
		visual.Drawing = true
	}
	return nil
}

// SetUseSubagent records whether the agent should draw and research in a subagent.
func (s *Store) SetUseSubagent(ctx context.Context, id string, on bool) error {
	return s.edit(ctx, id, func(ctx context.Context) error {
		return s.setSession(ctx, id, db.Values{"use_subagent": on})
	})
}
