package review

import (
	"testing"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"

	"app/internal/ghapi"
)

func TestAPI_SignedOut_FailsWithErrSignedOutThroughEveryWrap(t *testing.T) {
	s := &Session{ghClient: func() *github.Client { return nil }}
	_, err := ghapi.FetchPR(t.Context(), s.api(), "o", "r", 1)
	assert.ErrorIs(t, err, ErrSignedOut)
}
