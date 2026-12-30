go-qless
========

[![CI](https://github.com/RyverApp/go-qless/actions/workflows/ci.yml/badge.svg)](https://github.com/RyverApp/go-qless/actions/workflows/ci.yml)

go-qless is a Go client for Qless, a Redis-based job queue. It is based on [goqless], and bundles the Lua scripts of [qless-core].

Installation
------------

Requires Go 1.26 or later.

```sh
go get github.com/ryverapp/go-qless
```

The package is named `qless`:

```go
import "github.com/ryverapp/go-qless"
```

Queueing jobs
-------------

```go
client, err := qless.Dial("localhost", "6379")
if err != nil {
	return err
}
defer client.Close()

queue := client.Queue("emails")
jid, err := queue.Put("EmailJob", map[string]any{"userId": 42})
```

`Put` returns the generated job identifier. Use options to choose your own, or to control when and how the job runs:

```go
_, err = queue.Put("EmailJob", map[string]any{"userId": 42},
	qless.WithJID("welcome-42"),
	qless.WithPriority(10), // higher priorities run first
	qless.WithDelay(60),    // seconds
	qless.WithRetries(3),
	qless.WithTags("welcome"),
	qless.WithDepends(jid), // wait for this job to complete
)
```

Processing jobs
---------------

There is no built-in worker, so pop jobs in a loop of your own:

```go
func work(queue qless.Queue) error {
	for {
		job, err := queue.PopOne()
		if err != nil {
			return err
		}
		if job == nil {
			time.Sleep(5 * time.Second)
			continue
		}

		if jobErr := sendEmail(job); jobErr != nil {
			_, err = job.Fail("email-error", jobErr.Error())
		} else {
			_, err = job.Complete()
		}
		if qless.IsJobLost(err) {
			log.Printf("another worker has job %s", job.JID())
		} else if err != nil {
			return err
		}
	}
}

func sendEmail(job qless.Job) error {
	var data struct {
		UserID int `json:"userId"`
	}
	if err := job.UnmarshalData(&data); err != nil {
		return err
	}
	// ...
	return nil
}
```

A popped job is locked for 60 seconds by default. Call `job.Heartbeat()` regularly during longer jobs, otherwise the lock expires and the job is given to
another worker. `IsJobLost` reports whether a command failed for that reason.

Development
-----------

Run `make` to list the available commands. `make check` needs [golangci-lint](https://golangci-lint.run/) and [typos](https://github.com/crate-ci/typos).

The tests need Docker, because they start their own Redis container. Set `REDIS_VERSION` to choose its image tag, for example
`make test REDIS_VERSION=8-alpine`. To use another server instead, set `REDIS_HOST`, `REDIS_PORT` or `REDIS_DB`. The tests flush the database they use.

[goqless]: https://github.com/ngaut/goqless
[qless-core]: https://github.com/RyverApp/qless-core
