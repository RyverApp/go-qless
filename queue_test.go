package qless

import (
	"fmt"
	"testing"

	"github.com/gomodule/redigo/redis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQueue_PushAndPop(t *testing.T) {
	c := newClientFlush()
	q := c.Queue("test_queue")
	j, err := q.Put("class", "data")
	assert.NotEmpty(t, j)
	require.NoError(t, err)
	j1, err := q.PopOne()
	require.NoError(t, err)
	assert.Equal(t, j, j1.JID())
}

func TestQueue_PopNoJobs(t *testing.T) {
	c := newClientFlush()
	q := c.Queue("test_queue")
	job, err := q.PopOne()
	require.NoError(t, err)
	assert.Nil(t, job)
}

func TestQueue_PopMultiple(t *testing.T) {
	c := newClientFlush()
	q := c.Queue("test_queue")
	for range 10 {
		_, err := q.Put("class", "data")
		require.NoError(t, err)
	}
	jobs, err := q.Pop(10)
	require.NoError(t, err)
	assert.Len(t, jobs, 10)
}

func TestQueue_Length(t *testing.T) {
	c := newClientFlush()
	q := c.Queue("test_queue")
	for range 10 {
		_, err := q.Put("class", "data")
		require.NoError(t, err)
	}
	l, err := q.Len()
	require.NoError(t, err)
	assert.EqualValues(t, 10, l)
}

func TestQueue_JobWithIntervalIsThrottled(t *testing.T) {
	c := newClientFlush()
	q := c.Queue("test_queue")
	_, err := q.Put("class", "data", WithJID("jid-1"), WithInterval(60))
	require.NoError(t, err)
	j1, err := q.PopOne()
	require.NoError(t, err)
	assert.Equal(t, "jid-1", j1.JID())
	_, err = j1.Complete()
	require.NoError(t, err)

	_, err = q.Put("class", "data", WithJID("jid-1"), WithInterval(60))
	require.NoError(t, err)
	j1, err = q.PopOne()
	require.NoError(t, err)
	assert.Nil(t, j1)
}

func TestQueue_JobIsNotReplaced(t *testing.T) {
	c := newClientFlush()
	q := c.Queue("test_queue")
	tl, err := q.PutOrReplace("class", "jid-1", "data")
	require.NoError(t, err)
	assert.EqualValues(t, -1, tl)

	j1, err := q.PopOne()
	require.NoError(t, err)
	assert.Equal(t, "jid-1", j1.JID())

	tl, err = q.PutOrReplace("class", "jid-1", "data")
	require.NoError(t, err)
	assert.Positive(t, tl)
}

func TestQueue_UnencodableDataIsRejected(t *testing.T) {
	c := newClientFlush()
	defer c.Close()
	q := c.Queue("test_queue")

	_, err := q.Put("class", make(chan int), WithJID("jid-1"))
	require.Error(t, err)
	_, err = q.PutOrReplace("class", "jid-1", make(chan int))
	require.Error(t, err)

	_, err = c.GetJob("jid-1")
	require.ErrorIs(t, err, redis.ErrNil)
}

func TestQueue_PauseAndResume(t *testing.T) {
	c := newClientFlush()
	defer c.Close()
	q := c.Queue("test_queue")
	putJobs(t, q, 1)

	require.NoError(t, q.Pause())
	info, err := q.Info()
	require.NoError(t, err)
	assert.True(t, info.Paused)
	assert.Equal(t, 1, info.Waiting)

	require.NoError(t, q.Resume())
	info, err = q.Info()
	require.NoError(t, err)
	assert.False(t, info.Paused)
}

func putJobs(t *testing.T, q Queue, count int) {
	t.Helper()
	for i := range count {
		_, err := q.Put("class", "data", WithJID(fmt.Sprintf("jid-%d", i)))
		require.NoError(t, err)
	}
}
