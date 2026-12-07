// Package grill stores design grills: an agent interviews the user about a design through questions with
// recommended answers, the user answers them in gitura, and the agent writes the settled design to a doc.
package grill

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gitura/internal/model"
)

const (
	maxTitle     = 300
	maxText      = 4000
	maxMarkdown  = 64 << 10
	maxQuestions = 300
	maxOptions   = 6
	maxList      = 50
	// maxVisual caps the visual's HTML: a whole prototype page, inlined.
	maxVisual = 4 << 20
)

// Levels of attention a question deserves, from most to least.
var levels = []string{"careful", "yours", "check", "skim"}

var ratings = []string{"good", "mixed", "poor", "na"}

// DefaultAxes are what options are rated on unless the agent picks others when it starts the grill.
var DefaultAxes = []model.GrillAxis{
	{Key: "ux", Name: "UX"},
	{Key: "correct", Name: "Correctness"},
	{Key: "risk", Name: "Risk"},
	{Key: "cost", Name: "Cost"},
}

var (
	idPattern     = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	optionPattern = regexp.MustCompile(`^[A-Z]$`)
)

func checkLen(name, v string, limit int) error {
	if !utf8.ValidString(v) {
		return fmt.Errorf("validation: %s is not valid UTF-8", name)
	}
	if len(v) > limit {
		return fmt.Errorf("validation: %s is longer than %d bytes", name, limit)
	}
	return nil
}

func checkList(name string, items []string, limit int) error {
	if len(items) > maxList {
		return fmt.Errorf("validation: %s has more than %d entries", name, maxList)
	}
	for i, s := range items {
		if err := checkLen(fmt.Sprintf("%s[%d]", name, i), s, limit); err != nil {
			return err
		}
	}
	return nil
}

// normalizeAxes validates axes, or returns DefaultAxes when there are none.
func normalizeAxes(axes []model.GrillAxis) ([]model.GrillAxis, error) {
	if len(axes) == 0 {
		return DefaultAxes, nil
	}
	if len(axes) > 8 {
		return nil, errors.New("validation: a grill has at most 8 axes")
	}
	seen := map[string]bool{}
	for i, a := range axes {
		if !idPattern.MatchString(a.Key) || seen[a.Key] {
			return nil, fmt.Errorf("validation: axes[%d].key %q must be unique and 1-64 letters, digits, '.', '_' or '-'", i, a.Key)
		}
		seen[a.Key] = true
		if strings.TrimSpace(a.Name) == "" {
			return nil, fmt.Errorf("validation: axes[%d].name is required", i)
		}
		if err := checkLen(fmt.Sprintf("axes[%d].name", i), a.Name, maxTitle); err != nil {
			return nil, err
		}
	}
	return axes, nil
}

// normalizeQuestion validates a question the agent wrote; known holds the grill's other question IDs, for deps.
func normalizeQuestion(q model.GrillQuestionSpec, axes []model.GrillAxis, known func(string) bool) (model.GrillQuestionSpec, error) {
	if !idPattern.MatchString(q.ID) {
		return q, fmt.Errorf("validation: question id %q must be 1-64 letters, digits, '.', '_' or '-'", q.ID)
	}
	wrap := func(err error) error { return fmt.Errorf("validation: question %s: %w", q.ID, err) }
	q.Title, q.Body = strings.TrimSpace(q.Title), strings.TrimSpace(q.Body)
	if err := checkFields(q); err != nil {
		return q, wrap(err)
	}
	for _, d := range q.Deps {
		if d == q.ID || !known(d) {
			return q, wrap(fmt.Errorf("deps names %q, which is no other question", d))
		}
	}
	if err := checkOptions(q, axes); err != nil {
		return q, wrap(err)
	}
	if err := checkRec(q); err != nil {
		return q, wrap(err)
	}
	return q, nil
}

func checkFields(q model.GrillQuestionSpec) error {
	switch {
	case q.Title == "":
		return errors.New("title is required")
	case q.Round < 1:
		return errors.New("round must be 1 or more")
	case !slices.Contains(levels, q.Level):
		return fmt.Errorf("level %q must be skim, check, careful or yours", q.Level)
	case strings.TrimSpace(q.LevelReason) == "":
		return errors.New("level_reason is required")
	case len(q.Deps) > maxList:
		return fmt.Errorf("deps has more than %d entries", maxList)
	}
	for _, f := range []struct{ name, v string }{{"title", q.Title}, {"level_reason", q.LevelReason}} {
		if err := checkLen(f.name, f.v, maxTitle); err != nil {
			return err
		}
	}
	for _, f := range []struct{ name, v string }{{"body", q.Body}, {"rec.why", q.Rec.Why}, {"rec.text", q.Rec.Text}} {
		if err := checkLen(f.name, f.v, maxText); err != nil {
			return err
		}
	}
	return nil
}

func checkOptions(q model.GrillQuestionSpec, axes []model.GrillAxis) error {
	if len(q.Options) == 1 || len(q.Options) > maxOptions {
		return fmt.Errorf("give 2-%d options, or none", maxOptions)
	}
	seen := map[string]bool{}
	for i, o := range q.Options {
		if !optionPattern.MatchString(o.Key) || seen[o.Key] {
			return fmt.Errorf("options[%d].key %q must be a unique capital letter", i, o.Key)
		}
		seen[o.Key] = true
		if strings.TrimSpace(o.Text) == "" {
			return fmt.Errorf("options[%d].text is required", i)
		}
		if err := checkLen(fmt.Sprintf("options[%d].text", i), o.Text, maxTitle); err != nil {
			return err
		}
		if err := checkLen(fmt.Sprintf("options[%d].detail", i), o.Detail, maxText); err != nil {
			return err
		}
		if err := checkRatings(q.Level, o.Ratings, axes); err != nil {
			return fmt.Errorf("options[%d]: %w", i, err)
		}
	}
	return nil
}

func checkRatings(level string, r map[string]string, axes []model.GrillAxis) error {
	if level == "yours" && len(r) > 0 {
		return errors.New("a yours question has no ratings")
	}
	for axis, v := range r {
		if !slices.ContainsFunc(axes, func(a model.GrillAxis) bool { return a.Key == axis }) {
			return fmt.Errorf("ratings names axis %q, which the grill does not have", axis)
		}
		if !slices.Contains(ratings, v) {
			return fmt.Errorf("rating %q must be good, mixed, poor or na", v)
		}
	}
	return nil
}

func checkRec(q model.GrillQuestionSpec) error {
	if strings.TrimSpace(q.Rec.Why) == "" {
		return errors.New("rec.why is required")
	}
	if len(q.Options) == 0 {
		if strings.TrimSpace(q.Rec.Text) == "" {
			return errors.New("rec.text is required on a question without options")
		}
		return nil
	}
	if q.Multi {
		if len(q.Rec.Options) == 0 || q.Rec.Option != "" {
			return errors.New("a multi question recommends rec.options, a set of option keys")
		}
		return checkKeys(q, q.Rec.Options)
	}
	if q.Rec.Option == "" || len(q.Rec.Options) > 0 {
		return errors.New("rec.option is required: the recommended option's key")
	}
	return checkKeys(q, []string{q.Rec.Option})
}

func checkKeys(q model.GrillQuestionSpec, keys []string) error {
	seen := map[string]bool{}
	for _, k := range keys {
		if seen[k] || !slices.ContainsFunc(q.Options, func(o model.GrillOption) bool { return o.Key == k }) {
			return fmt.Errorf("%q is no option, or is given twice", k)
		}
		seen[k] = true
	}
	return nil
}

// checkAnswer validates the user's answer to q.
func checkAnswer(q model.GrillQuestionSpec, a *model.GrillAnswer) error {
	if a == nil {
		return errors.New("validation: an answer is required")
	}
	switch a.Kind {
	case "accept":
		return checkAccept(a)
	case "text":
		return checkTextAnswer(a)
	case "option":
		return checkOptionAnswer(q, a)
	}
	return fmt.Errorf("validation: answer kind %q must be accept, option or text", a.Kind)
}

func checkAccept(a *model.GrillAnswer) error {
	if a.Option != "" || len(a.Options) > 0 || a.Text != "" {
		return errors.New("validation: an accept answer takes nothing else")
	}
	return nil
}

func checkTextAnswer(a *model.GrillAnswer) error {
	if strings.TrimSpace(a.Text) == "" || a.Option != "" || len(a.Options) > 0 {
		return errors.New("validation: a text answer takes only its text")
	}
	return checkLen("answer", a.Text, maxText)
}

func checkOptionAnswer(q model.GrillQuestionSpec, a *model.GrillAnswer) error {
	keys := a.Options
	if q.Multi != (a.Option == "") || a.Text != "" {
		return errors.New("validation: answer a multi question with options and any other with option")
	}
	if !q.Multi {
		keys = []string{a.Option}
	}
	if len(keys) == 0 {
		return errors.New("validation: pick at least one option")
	}
	if err := checkKeys(q, keys); err != nil {
		return fmt.Errorf("validation: answer: %w", err)
	}
	return nil
}

// normalizeTerms validates terms and merges them into have, replacing terms with the same name.
func normalizeTerms(have, terms []model.GrillTerm) ([]model.GrillTerm, error) {
	out := slices.Clone(have)
	for i, t := range terms {
		t.Term, t.Def = strings.TrimSpace(t.Term), strings.TrimSpace(t.Def)
		if t.Term == "" || t.Def == "" {
			return nil, fmt.Errorf("validation: terms[%d] needs term and def", i)
		}
		if err := checkLen(fmt.Sprintf("terms[%d].term", i), t.Term, maxTitle); err != nil {
			return nil, err
		}
		if err := checkLen(fmt.Sprintf("terms[%d].def", i), t.Def, maxText); err != nil {
			return nil, err
		}
		if err := checkList(fmt.Sprintf("terms[%d].avoid", i), t.Avoid, maxTitle); err != nil {
			return nil, err
		}
		if j := slices.IndexFunc(out, func(o model.GrillTerm) bool { return strings.EqualFold(o.Term, t.Term) }); j >= 0 {
			out[j] = t
		} else {
			out = append(out, t)
		}
	}
	if len(out) > maxList*2 {
		return nil, fmt.Errorf("validation: a grill has at most %d terms", maxList*2)
	}
	return out, nil
}

// checkExplore validates the pros and cons for q's options: one row per option, in their order.
func checkExplore(q model.GrillQuestionSpec, rows []model.GrillExploreRow) error {
	if len(rows) != len(q.Options) || len(rows) == 0 {
		return fmt.Errorf("validation: question %s: explore needs one row per option, in order", q.ID)
	}
	for i, r := range rows {
		if r.Option != q.Options[i].Key {
			return fmt.Errorf("validation: question %s: explore row %d is for %q, want %q", q.ID, i, r.Option, q.Options[i].Key)
		}
		if len(r.Pros) == 0 || len(r.Cons) == 0 {
			return fmt.Errorf("validation: question %s: explore row %s needs pros and cons", q.ID, r.Option)
		}
		if err := checkList("pros", r.Pros, maxText); err != nil {
			return err
		}
		if err := checkList("cons", r.Cons, maxText); err != nil {
			return err
		}
	}
	return nil
}
