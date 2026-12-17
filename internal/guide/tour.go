// Package guide stores guided reviews: ordered stops an agent or a shared tour.json walks the reviewer
// through, with the reviewer's verdicts and the conversation with the agent.
package guide

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"app/internal/model"
)

// TourVersion is the tour.json format version this build reads and writes.
const TourVersion = 1

// MaxTourBytes caps a tour.json file; tours come from agents and other people, so they are untrusted.
const MaxTourBytes = 1 << 20

const (
	maxTitle     = 300
	maxMarkdown  = 64 << 10
	maxStops     = 200
	maxQuestions = 50
	maxFocus     = 50
	maxShort     = 2000
)

// Verdicts a reviewer can give a stop; "" means undecided.
var verdicts = []string{"", "approve", "comment", "request_changes", "skip"}

var stopIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

var prURLPattern = regexp.MustCompile(`^https?://github\.com/([^/\s]+)/([^/\s]+)/pull/(\d+)(?:[/?#].*)?$`)

// ParseTour decodes and validates a tour.json file. Unknown fields are rejected so a typo in a
// hand-written tour fails loudly instead of being dropped.
func ParseTour(data []byte) (model.GuideTour, error) {
	if len(data) > MaxTourBytes {
		return model.GuideTour{}, fmt.Errorf("validation: tour is larger than %d bytes", MaxTourBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var t model.GuideTour
	if err := dec.Decode(&t); err != nil {
		return model.GuideTour{}, fmt.Errorf("validation: tour.json: %w", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return model.GuideTour{}, errors.New("validation: tour.json has content after the tour")
	}
	if t.Version != TourVersion {
		return model.GuideTour{}, fmt.Errorf("validation: tour version %d is not supported (want %d)", t.Version, TourVersion)
	}
	return NormalizeTour(t)
}

// MarshalTour encodes t as an indented tour.json file.
func MarshalTour(t model.GuideTour) ([]byte, error) {
	t.Version = TourVersion
	b, err := json.MarshalIndent(t, "", "  ")
	if err == nil && len(b) > MaxTourBytes {
		return nil, fmt.Errorf("validation: the tour is larger than the %d bytes a tour.json can hold", MaxTourBytes)
	}
	return b, err
}

// NormalizeTour validates t and returns it with defaults filled in and PR references in canonical
// "owner/repo#N" form.
func NormalizeTour(t model.GuideTour) (model.GuideTour, error) {
	t.Version = TourVersion
	t.Title = strings.TrimSpace(t.Title)
	if t.Title == "" {
		return t, errors.New("validation: title is required")
	}
	if err := checkLens(field{"title", t.Title, maxTitle}, field{"intro_md", t.IntroMD, maxMarkdown}, field{"outro_md", t.OutroMD, maxMarkdown}); err != nil {
		return t, err
	}
	if len(t.Stops) == 0 {
		return t, errors.New("validation: a tour needs at least one stop")
	}
	stops, err := NormalizeStops(t.Stops, nil)
	if err != nil {
		return t, err
	}
	t.Stops = stops
	return t, checkMessages(t.Messages, t.Stops)
}

func checkMessages(messages []model.GuideMessage, stops []model.GuideStop) error {
	for i, m := range messages {
		if m.Author != "user" && m.Author != "agent" {
			return fmt.Errorf("validation: messages[%d].author must be user or agent", i)
		}
		if m.StopID != "" && !slices.ContainsFunc(stops, func(s model.GuideStop) bool { return s.ID == m.StopID }) {
			return fmt.Errorf("validation: messages[%d].stop_id %q names no stop", i, m.StopID)
		}
		if err := CheckLen(fmt.Sprintf("messages[%d].body", i), m.Body, maxMarkdown); err != nil {
			return err
		}
	}
	return nil
}

// NormalizeStops validates stops, whose IDs must be unique among themselves and not in taken.
func NormalizeStops(stops []model.GuideStop, taken map[string]bool) ([]model.GuideStop, error) {
	if len(stops)+len(taken) > maxStops {
		return nil, fmt.Errorf("validation: a tour can have at most %d stops", maxStops)
	}
	seen := make(map[string]bool, len(stops))
	out := make([]model.GuideStop, len(stops))
	for i, s := range stops {
		n, err := normalizeStop(s)
		if err != nil {
			return nil, fmt.Errorf("validation: stops[%d]: %w", i, err)
		}
		if seen[n.ID] || taken[n.ID] {
			return nil, fmt.Errorf("validation: stops[%d]: id %q is used twice", i, n.ID)
		}
		seen[n.ID] = true
		out[i] = n
	}
	return out, nil
}

func normalizeStop(s model.GuideStop) (model.GuideStop, error) {
	if !stopIDPattern.MatchString(s.ID) {
		return s, fmt.Errorf("id %q must be 1-64 letters, digits, '.', '_' or '-'", s.ID)
	}
	s.Title = strings.TrimSpace(s.Title)
	if s.Title == "" {
		return s, errors.New("title is required")
	}
	fields := []field{{"title", s.Title, maxTitle}, {"group", s.Group, maxTitle}, {"notes_md", s.NotesMD, maxMarkdown}, {"comment", s.Comment, maxMarkdown}}
	if len(s.Questions) > maxQuestions {
		return s, fmt.Errorf("at most %d questions", maxQuestions)
	}
	for i, q := range s.Questions {
		fields = append(fields, field{fmt.Sprintf("questions[%d]", i), q, maxShort})
	}
	if err := checkLens(fields...); err != nil {
		return s, err
	}
	if !slices.Contains([]string{"", "low", "medium", "high"}, s.Risk) {
		return s, fmt.Errorf("risk %q must be low, medium or high", s.Risk)
	}
	if err := ValidVerdict(s.Verdict); err != nil {
		return s, err
	}
	if err := normalizeTarget(&s); err != nil {
		return s, err
	}
	return s, normalizeFocus(s.Focus)
}

func normalizeTarget(s *model.GuideStop) error {
	if (s.PR == "") == (s.Local == nil) {
		return errors.New("exactly one of pr and local is required")
	}
	if s.Local != nil {
		l, err := normalizeLocal(*s.Local)
		s.Local = &l
		return err
	}
	owner, repo, number, err := ParsePRRef(s.PR)
	if err != nil {
		return err
	}
	s.PR = FormatPRRef(owner, repo, number)
	return nil
}

func normalizeLocal(l model.GuideLocalTarget) (model.GuideLocalTarget, error) {
	if l.Repo == "" && l.Path == "" {
		return l, errors.New("local needs repo or path")
	}
	if l.Repo != "" && !isOwnerRepo(l.Repo) {
		return l, fmt.Errorf("local.repo %q must be owner/repo", l.Repo)
	}
	if l.Base == "" {
		l.Base = "merge-base"
	}
	if l.Base != "merge-base" && l.Base != "HEAD" {
		return l, fmt.Errorf("local.base %q must be merge-base or HEAD", l.Base)
	}
	return l, CheckLen("local.path", l.Path, maxShort)
}

func normalizeFocus(focus []model.GuideFocus) error {
	if len(focus) > maxFocus {
		return fmt.Errorf("at most %d focus entries", maxFocus)
	}
	for i := range focus {
		if err := normalizeFocusEntry(&focus[i]); err != nil {
			return fmt.Errorf("focus[%d]: %w", i, err)
		}
	}
	return nil
}

func normalizeFocusEntry(f *model.GuideFocus) error {
	if strings.TrimSpace(f.Path) == "" {
		return errors.New("path is required")
	}
	if f.Side == "" {
		f.Side = "RIGHT"
	}
	if f.Side != "LEFT" && f.Side != "RIGHT" {
		return fmt.Errorf("side %q must be LEFT or RIGHT", f.Side)
	}
	return normalizeRange(f)
}

func normalizeRange(f *model.GuideFocus) error {
	if f.StartLine < 0 || f.EndLine < 0 || (f.StartLine == 0 && f.EndLine != 0) {
		return errors.New("end_line needs a start_line and lines must be positive")
	}
	if f.EndLine == 0 {
		f.EndLine = f.StartLine
	}
	if f.EndLine < f.StartLine {
		return errors.New("end_line is before start_line")
	}
	return CheckLen("path", f.Path, maxShort)
}

func isOwnerRepo(s string) bool {
	owner, repo, ok := strings.Cut(s, "/")
	return ok && validName(owner) && validName(repo)
}

// namePattern is what GitHub allows in an owner or repository name; anything else would land
// unescaped in API paths.
var namePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func validName(s string) bool {
	return namePattern.MatchString(s) && s != "." && s != ".."
}

// ValidVerdict reports whether v is a verdict a stop can have.
func ValidVerdict(v string) error {
	for _, ok := range verdicts {
		if v == ok {
			return nil
		}
	}
	return fmt.Errorf("validation: verdict %q must be approve, comment, request_changes or skip", v)
}

// ParsePRRef reads "owner/repo#123" or a GitHub pull request URL.
func ParsePRRef(ref string) (owner, repo string, number int, err error) {
	ref = strings.TrimSpace(ref)
	if m := prURLPattern.FindStringSubmatch(ref); m != nil {
		ref = m[1] + "/" + m[2] + "#" + m[3]
	}
	full, num, ok := strings.Cut(ref, "#")
	owner, repo, ok2 := strings.Cut(full, "/")
	number, convErr := strconv.Atoi(num)
	if !ok || !ok2 || !validName(owner) || !validName(repo) || convErr != nil || number <= 0 {
		return "", "", 0, fmt.Errorf("validation: pr %q must be owner/repo#number or a GitHub pull request URL", ref)
	}
	return owner, repo, number, nil
}

// FormatPRRef is the canonical "owner/repo#N" form of a PR reference.
func FormatPRRef(owner, repo string, number int) string {
	return fmt.Sprintf("%s/%s#%d", owner, repo, number)
}

type field struct {
	name, value string
	limit       int
}

func checkLens(fields ...field) error {
	for _, f := range fields {
		if err := CheckLen(f.name, f.value, f.limit); err != nil {
			return err
		}
	}
	return nil
}

// CheckLen rejects v, named name in the error, when it is not valid UTF-8 or longer than limit bytes.
func CheckLen(name, v string, limit int) error {
	if !utf8.ValidString(v) {
		return fmt.Errorf("validation: %s is not valid UTF-8", name)
	}
	if len(v) > limit {
		return fmt.Errorf("validation: %s is longer than %d bytes", name, limit)
	}
	return nil
}

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9]+`)

// FileName is the default file name a tour titled title is saved as.
func FileName(title string) string {
	slug := strings.Trim(unsafeFileChars.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if len(slug) > 60 {
		slug = strings.TrimRight(slug[:60], "-")
	}
	if slug == "" {
		slug = "review"
	}
	return slug + ".tour.json"
}
