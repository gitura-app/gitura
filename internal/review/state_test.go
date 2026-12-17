package review

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/model"

	"app/internal/testdb"
	"app/models"
)

func TestSaveSubViewed_TwoUsersOnOnePR_EachListsOnlyTheirOwn(t *testing.T) {
	ctx, alice := testdb.Context(t)
	id := int64(2)
	other := models.User{GitHubID: &id, Login: "bob"}
	require.NoError(t, model.Create(ctx, &other))
	a := &Session{ctx: ctx, user: alice, prOwner: "o", prRepo: "r", prNumber: 1}
	b := &Session{ctx: ctx, user: other.ID, prOwner: "o", prRepo: "r", prNumber: 1}

	require.NoError(t, a.saveSubViewed(fileID{"lib", "lib/a.txt", false}, "fp"))
	require.NoError(t, a.saveSubViewed(fileID{"lib", "lib/a.txt", false}, "fp2"))
	require.NoError(t, b.deleteSubViewed(fileID{"lib", "lib/a.txt", false}))

	marks, err := a.listSubViewed()
	require.NoError(t, err)
	require.Len(t, marks, 1, "bob's delete leaves alice's mark")
	assert.Equal(t, "fp2", marks[0].Fingerprint)
	marks, err = b.listSubViewed()
	require.NoError(t, err)
	assert.Empty(t, marks)
}
