package qless

import (
	"testing"
	"time"

	"github.com/gomodule/redigo/redis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The connection goes back to the pool when the events are closed, so it must no longer be in use by then.
func TestEvents_ConnectionIsReusableAfterClose(t *testing.T) {
	c := newClientFlush()
	defer c.Close()
	q := c.Queue("test_queue")

	for i := range 30 {
		ch := make(chan any, 100)
		require.NoError(t, c.Events().Subscribe(ch))
		waitForEvent(t, ch, func(v any) bool {
			s, ok := v.(redis.Subscription)
			return ok && s.Count == len(channels)
		})
		_, err := q.Put("class", "data")
		require.NoError(t, err)
		waitForEvent(t, ch, func(v any) bool {
			_, ok := v.(redis.Message)
			return ok
		})
		c.Events().Close()

		for range 5 {
			n, err := q.Len()
			require.NoError(t, err)
			require.EqualValues(t, i+1, n)
		}
	}
	assert.LessOrEqual(t, c.pool.ActiveCount(), 3)
}

func TestEvents_ReadTimeoutDoesNotApply(t *testing.T) {
	newClientFlush().Close()
	c, err := Dial(redisHost, redisPort, DialDatabase(redisDB), DialReadTimeout(200*time.Millisecond))
	require.NoError(t, err)
	defer c.Close()
	ch := make(chan any, 100)
	require.NoError(t, c.Events().Subscribe(ch))

	time.Sleep(500 * time.Millisecond)
	_, err = c.Queue("test_queue").Put("class", "data")
	require.NoError(t, err)
	waitForEvent(t, ch, func(v any) bool {
		_, ok := v.(redis.Message)
		return ok
	})
}

func waitForEvent(t *testing.T, ch <-chan any, match func(any) bool) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case v, ok := <-ch:
			require.True(t, ok, "channel closed")
			if match(v) {
				return
			}
		case <-timeout:
			require.Fail(t, "timed out waiting for event")
		}
	}
}
