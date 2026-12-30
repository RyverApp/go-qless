package qless

import (
	"fmt"
	"testing"

	"github.com/gomodule/redigo/redis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseError_ReturnsCommandError(t *testing.T) {
	in := redis.Error("ERR Error running script (call to f_986f06a650a32caeb31e59be88090194251ac657): @user_script:883: user_script:883: Heartbeat(): Job given out to another worker: worker-2")
	err := parseError(in)
	var ce *CommandError
	require.ErrorAs(t, err, &ce)
	assert.Equal(t, "Heartbeat", ce.Area)
	assert.Equal(t, "Job given out to another worker: worker-2", ce.Message)
	require.ErrorIs(t, err, in)
}

func TestIsJobLost(t *testing.T) {
	in := redis.Error("ERR Error running script (call to f_986f06a650a32caeb31e59be88090194251ac657): @user_script:883: user_script:883: Heartbeat(): Job given out to another worker: worker-2")
	err := parseError(in)
	assert.True(t, IsJobLost(err))
	assert.True(t, IsJobLost(fmt.Errorf("wrapped: %w", err)))
}

func TestIsJobNotFound(t *testing.T) {
	c := newClientFlush()
	defer c.Close()

	for name, args := range map[string][]any{
		"heartbeat": {"heartbeat", timestamp(), "jid-1", "worker", "{}"},
		"complete":  {"complete", timestamp(), "jid-1", "worker", "queue", "{}"},
		"fail":      {"fail", timestamp(), "jid-1", "worker", "group", "message", "{}"},
		"retry":     {"retry", timestamp(), "jid-1", "queue", "worker", 0},
		"track":     {"track", timestamp(), "track", "jid-1"},
	} {
		_, err := c.Do(args...)
		require.Error(t, err, name)
		assert.True(t, IsJobNotFound(err), err.Error())
		assert.False(t, IsJobLost(err), err.Error())
	}

	missingResource := redis.Error("ERR user_script:2236: Acquire(): resource Job does not exist script: abc, on @user_script:2236.")
	assert.False(t, IsJobNotFound(parseError(missingResource)))
	assert.False(t, IsJobNotFound(redis.ErrNil))
}

func TestIsNotJobLost(t *testing.T) {
	in := redis.Error("ERR Error running script (call to f_986f06a650a32caeb31e59be88090194251ac657): @user_script:883: user_script:883: Heartbeat(): foo")
	err := parseError(in)
	assert.False(t, IsJobLost(err))
}
