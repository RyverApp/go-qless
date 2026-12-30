package qless

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_TrackAndUntrack(t *testing.T) {
	c := newClientFlush()
	defer c.Close()
	_, err := c.Queue("test_queue").Put("class", "data", WithJID("jid-1"))
	require.NoError(t, err)

	ok, err := c.Track("jid-1")
	require.NoError(t, err)
	assert.True(t, ok)
	j, err := c.GetJob("jid-1")
	require.NoError(t, err)
	assert.True(t, j.Tracked())

	ok, err = c.Untrack("jid-1")
	require.NoError(t, err)
	assert.True(t, ok)
	j, err = c.GetJob("jid-1")
	require.NoError(t, err)
	assert.False(t, j.Tracked())
}

func TestClient_CompletedIsPaged(t *testing.T) {
	c := newClientFlush()
	defer c.Close()
	q := c.Queue("test_queue")
	for range 5 {
		_, err := q.Put("class", "data")
		require.NoError(t, err)
		j, err := q.PopOne()
		require.NoError(t, err)
		_, err = j.Complete()
		require.NoError(t, err)
	}

	all, err := c.Completed(0, 10)
	require.NoError(t, err)
	require.Len(t, all, 5)

	page, err := c.Completed(1, 2)
	require.NoError(t, err)
	assert.Equal(t, all[1:3], page)
}
