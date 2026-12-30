package qless

import (
	"time"

	"github.com/gomodule/redigo/redis"
)

type Queue interface {
	Name() string
	Info() (QueueInfo, error)
	Jobs(state string, start, count int) ([]string, error)
	CancelAll()
	Pause() error
	Resume() error
	Put(class string, data any, opt ...putOptionFn) (string, error)
	PutOrReplace(class, jid string, data any, opt ...putOptionFn) (int64, error)
	PopOne() (j Job, err error)
	Pop(count int) ([]Job, error)
	Recur(class string, data any, interval int, opt ...putOptionFn) (string, error)
	Len() (int64, error)
	Stats(d time.Time) (*QueueStatistics, error)
}

type queue struct {
	name string
	info QueueInfo
	c    *Client
}

func (q *queue) Name() string {
	return q.name
}

// Info returns the latest information about this queue, or the last known if there is an error.
func (q *queue) Info() (QueueInfo, error) {
	err := q.c.queueInfo(q.name, &q.info)
	return q.info, err
}

func (q *queue) Jobs(state string, _, _ int) ([]string, error) {
	reply, err := redis.Values(q.c.Do("jobs", timestamp(), state, q.name))
	if err != nil {
		return nil, err
	}

	ret := []string{}
	for _, val := range reply {
		s, _ := redis.String(val, err)
		ret = append(ret, s)
	}
	return ret, err
}

// CancelAll cancels all jobs in this queue
func (q *queue) CancelAll() {
	for _, state := range jobStates {
		var jids []string
		for {
			jids, _ = q.Jobs(state, 0, 100)
			for _, jid := range jids {
				j, err := q.c.GetRecurringJob(jid)
				if j != nil && err == nil {
					_ = j.Cancel()
				}
			}

			if len(jids) < 100 {
				break
			}
		}
	}
}

func (q *queue) Pause() error {
	_, err := q.c.Do("pause", timestamp(), q.name)
	return err
}

func (q *queue) Resume() error {
	_, err := q.c.Do("unpause", timestamp(), q.name)
	return err
}

type putData struct {
	jid   string
	delay int
	args  []any
}

func newPutData() putData {
	return putData{}
}

func (p *putData) setOptions(opt []putOptionFn) (err error) {
	for _, fn := range opt {
		fn(p)
	}

	if p.jid == "" {
		p.jid, err = generateUUID()
	}
	return err
}

func (p *putData) addJSON(key string, v []string) {
	data, _ := marshal(v) // Strings can always be encoded
	p.args = append(p.args, key, data)
}

type putOptionFn func(d *putData)

func putOptionNoOp(*putData) {}

func WithJID(v string) putOptionFn {
	return func(p *putData) {
		p.jid = v
	}
}

func WithDelay(v int) putOptionFn {
	return func(p *putData) {
		p.delay = v
	}
}

func WithPriority(v int) putOptionFn {
	return func(p *putData) {
		p.args = append(p.args, "priority", v)
	}
}

func WithRetries(v int) putOptionFn {
	return func(p *putData) {
		p.args = append(p.args, "retries", v)
	}
}

func WithTags(v ...string) putOptionFn {
	if v == nil {
		return putOptionNoOp
	}
	return func(p *putData) {
		p.addJSON("tags", v)
	}
}

func WithDepends(v ...string) putOptionFn {
	if v == nil {
		return putOptionNoOp
	}
	return func(p *putData) {
		p.addJSON("depends", v)
	}
}

func WithResources(v ...string) putOptionFn {
	if v == nil {
		return putOptionNoOp
	}
	return func(p *putData) {
		p.addJSON("resources", v)
	}
}

func WithInterval(v float32) putOptionFn {
	return func(p *putData) {
		p.args = append(p.args, "interval", v)
	}
}

// Put enqueues a job to the named queue
func (q *queue) Put(class string, data any, opt ...putOptionFn) (string, error) {
	pd := newPutData()
	if err := pd.setOptions(opt); err != nil {
		return "", err
	}
	payload, err := marshal(data)
	if err != nil {
		return "", err
	}
	args := append([]any{"put", timestamp(), "", q.name, pd.jid, class, payload, pd.delay}, pd.args...)

	return redis.String(q.c.Do(args...))
}

// PutOrReplace enqueues a job to the named queue, replacing any existing job with the same jid unless a worker is running it.
// It returns -1 if the job was enqueued, or otherwise the whole number of seconds until the running job's lock expires.
func (q *queue) PutOrReplace(class, jid string, data any, opt ...putOptionFn) (int64, error) {
	pd := newPutData()
	if err := pd.setOptions(opt); err != nil {
		return -1, err
	}
	payload, err := marshal(data)
	if err != nil {
		return -1, err
	}
	args := append([]any{"put", timestamp(), "", q.name, jid, class, payload, pd.delay}, pd.args...)
	args = append(args, "replace", 0)

	r, err := q.c.Do(args...)
	if err != nil {
		return -1, err
	}

	if r, ok := r.(int64); ok {
		return r, nil
	}

	return -1, nil
}

func (q *queue) Recur(class string, data any, interval int, opt ...putOptionFn) (string, error) {
	pd := newPutData()
	if err := pd.setOptions(opt); err != nil {
		return "", err
	}

	payload, err := marshal(data)
	if err != nil {
		return "", err
	}
	args := append([]any{"recur", timestamp(), "on", q.name, pd.jid, class, payload, "interval", interval, pd.delay}, pd.args...)

	return redis.String(q.c.Do(args...))
}

// Pops a job off the queue.
func (q *queue) PopOne() (j Job, err error) {
	var jobs []Job
	if jobs, err = q.Pop(1); err == nil && len(jobs) == 1 {
		j = jobs[0]
	}
	return j, err
}

// Put a recurring job in this queue
func (q *queue) Pop(count int) ([]Job, error) {
	if count == 0 {
		count = 1
	}

	data, err := redis.Bytes(q.c.Do("pop", timestamp(), q.name, workerNameStr, count))
	if err != nil {
		return nil, err
	}

	if len(data) == 2 {
		return nil, nil
	}

	var jobsData jobDataArray
	err = unmarshal(data, &jobsData)
	if err != nil {
		return nil, err
	}

	jobs := make([]Job, len(jobsData))
	for i, v := range jobsData {
		jobs[i] = &job{d: &v, c: q.c}
	}

	return jobs, nil
}

func (q *queue) Len() (int64, error) {
	reply, err := redis.Int64(q.c.Do("length", timestamp(), q.name))
	if err != nil {
		return -1, err
	}
	return reply, nil
}

func (q *queue) Stats(d time.Time) (*QueueStatistics, error) {
	data, err := redis.Bytes(q.c.Do("stats", timestamp(), q.name, d.Unix()))
	if err != nil {
		return nil, err
	}

	var qs QueueStatistics
	err = unmarshal(data, &qs)
	return &qs, err
}
