package store

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPasswordSetAndMatches(t *testing.T) {
	var p password
	require.NoError(t, p.Set("correct horse"))
	assert.NotEqual(t, "correct horse", string(p.hash))

	ok, err := p.Matches("correct horse")
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = p.Matches("wrong")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestPasswordMatchesWithoutHash(t *testing.T) {
	var p password
	ok, err := p.Matches("anything")
	assert.Error(t, err)
	assert.False(t, ok)
}

func TestIsAnonymous(t *testing.T) {
	assert.True(t, AnonymousUser.IsAnonymous())
	assert.False(t, (&User{}).IsAnonymous())
}
