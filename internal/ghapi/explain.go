package ghapi

import (
	"cmp"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/go-github/v93/github"
)

// Explain is err's text for the user: without the API address and status GitHub's client puts around a refusal's
// reason, or around a request that got no answer.
func Explain(err error) string {
	text := err.Error()
	var refused *github.ErrorResponse
	if errors.As(err, &refused) {
		return strings.Replace(text, refused.Error(), reason(refused), 1)
	}
	var limited *github.RateLimitError
	if errors.As(err, &limited) {
		return strings.Replace(text, limited.Error(), limited.Message, 1)
	}
	var abuse *github.AbuseRateLimitError
	if errors.As(err, &abuse) {
		return strings.Replace(text, abuse.Error(), abuse.Message, 1)
	}
	var unanswered *url.Error
	if errors.As(err, &unanswered) {
		return strings.Replace(text, unanswered.Error(), unanswered.Err.Error(), 1)
	}
	return text
}

// reason is GitHub's message for a refusal, with those of the fields it names.
func reason(r *github.ErrorResponse) string {
	parts := make([]string, 0, len(r.Errors))
	for _, e := range r.Errors {
		if part := cmp.Or(e.Message, strings.TrimSpace(e.Field+" "+e.Code)); part != "" {
			parts = append(parts, part)
		}
	}
	head := r.Message
	if head == "" && r.Response != nil {
		head = http.StatusText(r.Response.StatusCode)
	}
	head = cmp.Or(head, "request refused")
	if len(parts) == 0 {
		return head
	}
	return head + ": " + strings.Join(parts, "; ")
}
