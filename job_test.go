package qless

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJob_LostLockIsReportedByEveryCommand(t *testing.T) {
	origWorkerName := workerNameStr
	defer func() { workerNameStr = origWorkerName }()

	for name, act := range map[string]func(Job) error{
		"heartbeat": func(j Job) error { _, err := j.Heartbeat(); return err },
		"complete":  func(j Job) error { _, err := j.Complete(); return err },
		"fail":      func(j Job) error { _, err := j.Fail("group", "message"); return err },
		"retry":     func(j Job) error { _, err := j.Retry(0); return err },
	} {
		t.Run(name, func(t *testing.T) {
			c := newClientFlush()
			defer c.Close()
			require.NoError(t, c.SetConfig("heartbeat", -10))
			require.NoError(t, c.SetConfig("grace-period", 0))
			q := c.Queue("test_queue")
			_, err := q.Put("class", "data")
			require.NoError(t, err)

			workerNameStr = "worker-1"
			j1, err := q.PopOne()
			require.NoError(t, err)
			require.NotNil(t, j1)
			workerNameStr = "worker-2"
			j2, err := q.PopOne()
			require.NoError(t, err)
			require.NotNil(t, j2)

			err = act(j1)
			require.Error(t, err)
			assert.True(t, IsJobLost(err), err.Error())
		})
	}
}

func TestJob_TTL(t *testing.T) {
	c := newClientFlush()
	q := c.Queue("test_queue")
	_, err := q.Put("class", "data", WithJID("jobTestDEF"))
	require.NoError(t, err)

	workerNameStr = "worker-1"
	j1, err := q.PopOne()
	require.NoError(t, err)
	assert.InDelta(t, time.Minute, j1.TTL(), float64(5*time.Second))
	assert.WithinDuration(t, time.Now().Add(time.Minute), j1.Expires(), 5*time.Second)

	_, err = j1.Complete()
	require.NoError(t, err)
	j1, err = c.GetJob("jobTestDEF")
	require.NoError(t, err)
	assert.Zero(t, j1.TTL())
	assert.Zero(t, j1.Expires())
}

func TestJob_Complete(t *testing.T) {
	c := newClientFlush()
	q := c.Queue("test_queue")
	_, err := q.Put("class", "data", WithJID("jobTestDEF"))
	require.NoError(t, err)

	workerNameStr = "worker-1"
	j1, err := q.PopOne()
	require.NoError(t, err)
	res, err := j1.Complete()
	require.NoError(t, err)
	assert.Equal(t, "complete", res)
}

func TestJob_Fail(t *testing.T) {
	c := newClientFlush()
	q := c.Queue("test_queue")
	_, err := q.Put("class", "data", WithJID("jobTestDEF"))
	require.NoError(t, err)

	workerNameStr = "worker-1"
	j1, err := q.PopOne()
	require.NoError(t, err)
	res, err := j1.Fail("type", "message")
	require.NoError(t, err)
	assert.True(t, res)
	j1, err = c.GetJob("jobTestDEF")
	require.NoError(t, err)
	assert.NotNil(t, j1)
	failure := j1.Failure()
	failure.When = 0
	assert.Equal(t, &Failure{Group: "type", Message: "message", Worker: workerNameStr}, failure)
}

func TestJob_Retry(t *testing.T) {
	c := newClientFlush()
	q := c.Queue("test_queue")
	_, err := q.Put("class", "data", WithJID("jobTestDEF"))
	require.NoError(t, err)

	workerNameStr = "worker-1"
	j1, err := q.PopOne()
	require.NoError(t, err)
	remain, err := j1.Retry(0)
	require.NoError(t, err)
	assert.Equal(t, 4, remain)
}

func TestJob_RetryRespectsPutArgument(t *testing.T) {
	c := newClientFlush()
	q := c.Queue("test_queue")
	_, err := q.Put("class", "data", WithJID("jobTestDEF"), WithRetries(1))
	require.NoError(t, err)

	workerNameStr = "worker-1"
	j1, err := q.PopOne()
	require.NoError(t, err)
	remain, err := j1.Retry(0)
	require.NoError(t, err)
	assert.Equal(t, 0, remain)
}

func TestJob_RetryReturnsNegativeOneWhenNoMoreAvailable(t *testing.T) {
	c := newClientFlush()
	q := c.Queue("test_queue")
	_, err := q.Put("class", "data", WithJID("jobTestDEF"), WithRetries(0))
	require.NoError(t, err)

	workerNameStr = "worker-1"
	j1, err := q.PopOne()
	require.NoError(t, err)
	remain, err := j1.Retry(0)
	require.NoError(t, err)
	assert.Equal(t, -1, remain)
}

func TestJob_Cancel(t *testing.T) {
	c := newClientFlush()
	q := c.Queue("test_queue")
	_, err := q.Put("class", "data", WithJID("jobTestDEF"))
	require.NoError(t, err)

	workerNameStr = "worker-1"
	j1, err := q.PopOne()
	require.NoError(t, err)
	require.NoError(t, j1.Cancel())
	require.NoError(t, j1.Cancel())
	j1, err = q.PopOne()
	require.NoError(t, err)
	assert.Nil(t, j1)
}

func TestJob_UnmarshalDataOfStruct(t *testing.T) {
	type testData struct {
		String      string
		Int         int
		StringArray []string
	}

	inData := testData{String: "a string", Int: 0xbadf00d, StringArray: []string{"the", "fox"}}
	c := newClientFlush()
	q := c.Queue("test_queue")
	_, err := q.Put("class", inData, WithJID("jobTestDEF"))
	require.NoError(t, err)
	workerNameStr = "worker-1"
	j1, err := q.PopOne()
	require.NoError(t, err)

	var outData testData
	err = j1.UnmarshalData(&outData)
	require.NoError(t, err)
	assert.Equal(t, inData, outData)
}

func TestJob_UnmarshalDataOfString(t *testing.T) {
	inData := "foo bar"
	c := newClientFlush()
	q := c.Queue("test_queue")
	_, err := q.Put("class", inData, WithJID("jobTestDEF"))
	require.NoError(t, err)
	workerNameStr = "worker-1"
	j1, err := q.PopOne()
	require.NoError(t, err)

	var outData string
	err = j1.UnmarshalData(&outData)
	require.NoError(t, err)
	assert.Equal(t, inData, outData)
}
