package qless

import (
	"net"
	"testing"
	"time"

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

func TestDial_ReusesConnectionsUnlessDisabled(t *testing.T) {
	for name, tc := range map[string]struct {
		opts []dialOptionFn
		idle int
	}{
		"default":  {nil, 1},
		"disabled": {[]dialOptionFn{DialMaxIdle(0)}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			c, err := Dial(redisHost, redisPort, tc.opts...)
			require.NoError(t, err)
			defer c.Close()
			for range 3 {
				_, err := c.Queue("test_queue").Len()
				require.NoError(t, err)
			}
			assert.Equal(t, tc.idle, c.pool.IdleCount())
		})
	}
}

func TestDial_ReadTimeout(t *testing.T) {
	// Accepts connections without ever replying
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	// Resets the connection, so that this fails rather than hangs if the timeout doesn't work
	time.AfterFunc(time.Second, func() { _ = l.Close() })
	host, port, err := net.SplitHostPort(l.Addr().String())
	require.NoError(t, err)
	c, err := Dial(host, port, DialReadTimeout(50*time.Millisecond))
	require.NoError(t, err)
	defer c.Close()

	_, err = c.Queue("test_queue").Len()
	var ne net.Error
	require.ErrorAs(t, err, &ne)
	assert.True(t, ne.Timeout(), err.Error())
}
