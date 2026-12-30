package qless

import (
	"testing"

	"github.com/gomodule/redigo/redis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRecurringJob_IsPutAndPopped(t *testing.T) {
	c := newClientFlush()
	defer c.Close()
	q := c.Queue("test_queue")

	jid, err := q.Recur("class", "data", 60, WithJID("recur-1"), WithPriority(3), WithRetries(2), WithTags("a"))
	require.NoError(t, err)
	assert.Equal(t, "recur-1", jid)

	r, err := c.GetRecurringJob(jid)
	require.NoError(t, err)
	assert.Equal(t, "recur-1", r.Jid)
	assert.Equal(t, "class", r.Klass)
	assert.Equal(t, "test_queue", r.Queue)
	assert.Equal(t, `"data"`, r.Data)
	assert.Equal(t, 60, r.Interval)
	assert.Equal(t, 3, r.Priority)
	assert.Equal(t, 2, r.Retries)
	assert.Equal(t, StringSlice{"a"}, r.Tags)

	j, err := q.PopOne()
	require.NoError(t, err)
	require.NotNil(t, j)
	assert.Equal(t, "class", j.Class())
}

func TestRecurringJob_DelayPostponesTheFirstJob(t *testing.T) {
	c := newClientFlush()
	defer c.Close()
	q := c.Queue("test_queue")
	_, err := q.Recur("class", "data", 60, WithDelay(600))
	require.NoError(t, err)

	j, err := q.PopOne()
	require.NoError(t, err)
	assert.Nil(t, j)
}

func TestRecurringJob_Update(t *testing.T) {
	c, r := newRecurringJob(t)
	require.NoError(t, r.Update(map[string]any{"priority": 7, "interval": 30, "data": "new"}))

	r, err := c.GetRecurringJob(r.Jid)
	require.NoError(t, err)
	assert.Equal(t, 7, r.Priority)
	assert.Equal(t, 30, r.Interval)
	assert.Equal(t, `"new"`, r.Data)
}

func TestRecurringJob_TagAndUntag(t *testing.T) {
	c, r := newRecurringJob(t)
	require.NoError(t, r.Tag("a", "b"))
	require.NoError(t, r.Untag("a"))

	r, err := c.GetRecurringJob(r.Jid)
	require.NoError(t, err)
	assert.Equal(t, StringSlice{"b"}, r.Tags)
}

func TestRecurringJob_Cancel(t *testing.T) {
	c, r := newRecurringJob(t)
	require.NoError(t, r.Cancel())

	_, err := c.GetRecurringJob(r.Jid)
	require.ErrorIs(t, err, redis.ErrNil)
	require.Error(t, r.Tag("a"))
	err = r.Update(map[string]any{"priority": 1})
	require.Error(t, err)
	assert.True(t, IsJobNotFound(err), err.Error())
}

func newRecurringJob(t *testing.T) (*Client, *RecurringJob) {
	t.Helper()
	c := newClientFlush()
	t.Cleanup(c.Close)
	jid, err := c.Queue("test_queue").Recur("class", "data", 60)
	require.NoError(t, err)
	r, err := c.GetRecurringJob(jid)
	require.NoError(t, err)
	return c, r
}
