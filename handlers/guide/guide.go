// Package guide answers the frontend's guided review calls.
package guide

import (
	"go.laravel.com/web"

	"app/handlers/ui"
	"app/internal/model"
)

// TakeOpen returns the guided review an agent or a launch asked to show, once; "" when none.
func TakeOpen(r *web.Request) *web.Response {
	return web.JSON(ui.Workspace(r).TakeGuideOpen())
}

// Index lists the guided reviews, most recently changed first.
func Index(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).ListGuides())
}

// Show returns a guided review with its stops, verdicts and conversation.
func Show(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).GetGuide(r.PathValue("guide")))
}

// Destroy removes a guided review.
func Destroy(r *web.Request) *web.Response {
	return ui.Done(ui.Workspace(r).DeleteGuide(r.PathValue("guide")))
}

// Verdict is the reviewer's verdict and comment on a stop, with the PR head they saw ("" when unknown).
type Verdict struct {
	StopID  string `json:"stop_id"`
	Verdict string `json:"verdict"`
	Comment string `json:"comment"`
	HeadSHA string `json:"head_sha"`
}

// SetVerdict records the reviewer's verdict and comment on a stop.
func SetVerdict(r *web.Request) *web.Response {
	in, err := r.JSON[Verdict]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).SetGuideVerdict(r.PathValue("guide"), in.StopID, in.Verdict, in.Comment, in.HeadSHA))
}

// Comment is the reviewer's comment on a stop.
type Comment struct {
	StopID  string `json:"stop_id"`
	Comment string `json:"comment"`
}

// SetComment records the reviewer's comment on a stop, keeping its stored verdict.
func SetComment(r *web.Request) *web.Response {
	in, err := r.JSON[Comment]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).SetGuideComment(r.PathValue("guide"), in.StopID, in.Comment))
}

// Message is the reviewer's message to the agent, about a stop or, when StopID is "", the whole review.
type Message struct {
	StopID string `json:"stop_id"`
	Body   string `json:"body"`
}

// PostMessage sends the reviewer's message to the agent and returns it as stored.
func PostMessage(r *web.Request) *web.Response {
	in, err := r.JSON[Message]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).PostGuideMessage(r.PathValue("guide"), in.StopID, in.Body))
}

// InlineComments are diff comments the reviewer left at a stop.
type InlineComments struct {
	StopID   string                     `json:"stop_id"`
	Comments []model.GuideInlineComment `json:"comments"`
}

// ReportInlineComments tells the agent about diff comments the reviewer left at a stop.
func ReportInlineComments(r *web.Request) *web.Response {
	in, err := r.JSON[InlineComments]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).ReportGuideInlineComments(r.PathValue("guide"), in.StopID, in.Comments))
}

// Finish marks a guided review finished, handing the reviewer's verdicts to the agent, and returns it.
func Finish(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).FinishGuide(r.PathValue("guide")))
}

// Import is the content of a tour.json file.
type Import struct {
	Content string `json:"content"`
}

// Store starts a guided review from a tour.json file's content and returns its ID.
func Store(r *web.Request) *web.Response {
	in, err := r.JSON[Import]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).ImportGuide(in.Content))
}

// ExportQuery says whether an export keeps the reviewer's verdicts, comments and conversation.
type ExportQuery struct {
	WithResults bool `json:"with_results"`
}

// Export returns a guided review as a tour.json file to download.
func Export(r *web.Request) *web.Response {
	q, err := r.Query[ExportQuery]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).ExportGuide(r.PathValue("guide"), q.WithResults))
}

// Publish posts one PR's verdict from a guided review to GitHub as a review and returns its URL.
func Publish(r *web.Request) *web.Response {
	in, err := r.JSON[model.GuidePublishChoice]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).PublishGuideReview(r.PathValue("guide"), in))
}

// EffectiveQuery names a PR and the verdict to post on it.
type EffectiveQuery struct {
	PR      string `json:"pr"`
	Verdict string `json:"verdict"`
}

// EffectiveVerdict returns the review action GitHub would receive for a verdict on a PR.
func EffectiveVerdict(r *web.Request) *web.Response {
	q, err := r.Query[EffectiveQuery]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).GuideEffectiveVerdict(q.PR, q.Verdict))
}
