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

func TestQueue_JobsAddedWithinASecondArePoppedInOrder(t *testing.T) {
	c := newClientFlush()
	defer c.Close()
	q := c.Queue("test_queue")
	// The jids must be ascending, because Redis happens to return ties in descending order
	putJobs(t, q, 9)

	jobs, err := q.Pop(9)
	require.NoError(t, err)
	require.Len(t, jobs, 9)
	for i, j := range jobs {
		assert.Equal(t, fmt.Sprintf("jid-%d", i), j.JID())
	}
}

func TestQueue_UnencodableDataIsRejected(t *testing.T) {
	c := newClientFlush()
	defer c.Close()
	q := c.Queue("test_queue")

	_, err := q.Put("class", make(chan int), WithJID("jid-1"))
	require.Error(t, err)
	_, err = q.PutOrReplace("class", "jid-1", make(chan int))
	require.Error(t, err)
	_, err = q.Recur("class", make(chan int), 60, WithJID("recur-1"))
	require.Error(t, err)

	_, err = c.GetJob("jid-1")
	require.ErrorIs(t, err, redis.ErrNil)
	_, err = c.GetRecurringJob("recur-1")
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

func TestQueue_JobsIsPaged(t *testing.T) {
	c := newClientFlush()
	defer c.Close()
	q := c.Queue("test_queue")
	putJobs(t, q, 30)

	all, err := q.Jobs("waiting", 0, 100)
	require.NoError(t, err)
	require.Len(t, all, 30)

	page, err := q.Jobs("waiting", 5, 3)
	require.NoError(t, err)
	assert.Equal(t, all[5:8], page)
}

func TestQueue_CancelAllCancelsEveryState(t *testing.T) {
	c := newClientFlush()
	defer c.Close()
	q := c.Queue("test_queue")

	put := func(jid string, opt ...putOptionFn) {
		_, err := q.Put("class", "data", append(opt, WithJID(jid))...)
		require.NoError(t, err)
	}
	require.NoError(t, c.SetConfig("heartbeat", -10))
	put("stalled")
	j, err := q.PopOne()
	require.NoError(t, err)
	require.NotNil(t, j)
	require.Equal(t, "stalled", j.JID())
	require.NoError(t, c.SetConfig("heartbeat", 60))
	require.NoError(t, c.SetConfig("grace-period", 600))
	put("running", WithPriority(1))
	_, err = c.Do("pop", timestamp(), "test_queue", "worker", 1)
	require.NoError(t, err)
	put("waiting")
	put("scheduled", WithDelay(600))
	put("depends", WithDepends("waiting"))
	_, err = q.Recur("class", "data", 60, WithJID("recurring"), WithDelay(600))
	require.NoError(t, err)

	other := c.Queue("other_queue")
	_, err = other.Put("class", "data", WithJID("other"))
	require.NoError(t, err)

	require.NoError(t, q.CancelAll())

	for _, jid := range []string{"stalled", "running", "waiting", "scheduled", "depends"} {
		_, err := c.GetJob(jid)
		require.ErrorIs(t, err, redis.ErrNil, jid)
	}
	_, err = c.GetRecurringJob("recurring")
	require.ErrorIs(t, err, redis.ErrNil)
	_, err = c.GetJob("other")
	require.NoError(t, err)
}

func TestQueue_CancelAllCancelsMoreThanOnePage(t *testing.T) {
	c := newClientFlush()
	defer c.Close()
	q := c.Queue("test_queue")
	// Each job depends on the previous one, so that dependencies span the pages
	putJobs(t, q, 1)
	for i := 1; i <= jobsPageSize; i++ {
		_, err := q.Put("class", "data", WithJID(fmt.Sprintf("jid-%d", i)), WithDepends(fmt.Sprintf("jid-%d", i-1)))
		require.NoError(t, err)
	}
	for range jobsPageSize + 1 {
		_, err := q.Recur("class", "data", 60)
		require.NoError(t, err)
	}

	require.NoError(t, q.CancelAll())

	for _, state := range append([]string{"recurring"}, jobStates...) {
		jids, err := q.Jobs(state, 0, 1000)
		require.NoError(t, err)
		assert.Empty(t, jids, state)
	}
}

func TestQueue_CancelAllReportsDependentsInOtherQueues(t *testing.T) {
	c := newClientFlush()
	defer c.Close()
	q := c.Queue("test_queue")
	putJobs(t, q, 3)
	_, err := c.Queue("other_queue").Put("class", "data", WithJID("dependent"), WithDepends("jid-1"))
	require.NoError(t, err)

	err = q.CancelAll()
	require.ErrorContains(t, err, "jid-1 is a dependency of dependent")

	jids, err := q.Jobs("waiting", 0, 100)
	require.NoError(t, err)
	assert.Equal(t, []string{"jid-1"}, jids)
	_, err = c.GetJob("dependent")
	require.NoError(t, err)
}

func putJobs(t *testing.T, q Queue, count int) {
	t.Helper()
	for i := range count {
		_, err := q.Put("class", "data", WithJID(fmt.Sprintf("jid-%d", i)))
		require.NoError(t, err)
	}
}
