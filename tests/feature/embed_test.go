package feature_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"app/internal/app"
	"app/internal/live"
	"app/services"
)

func TestEmbedded_Services_StreamTheOneWorkspace(t *testing.T) {
	a, hub := app.New(""), live.NewHub()

	s := services.Embedded(a, hub)(nil, nil)

	assert.Same(t, a, s.Workspaces.For(nil))
	assert.Same(t, hub, s.Live)
}
