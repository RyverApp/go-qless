package qless

import (
	"errors"
	"regexp"
	"strconv"
)

var errRegEx = regexp.MustCompile(`^ERR.*user_script:(?P<line>\d+):\s*(?P<area>[\w.]+)\(\):\s*(?P<message>.*)`)

type CommandError struct {
	inner   error
	Line    int
	Area    string
	Message string
}

func (e *CommandError) Error() string {
	return e.inner.Error()
}

func (e *CommandError) Unwrap() error {
	return e.inner
}

func parseError(in error) error {
	if in == nil {
		return nil
	}

	m := errRegEx.FindStringSubmatch(in.Error())
	if len(m) == 4 {
		line, _ := strconv.Atoi(m[1])
		return &CommandError{
			inner:   in,
			Line:    line,
			Area:    m[2],
			Message: m[3],
		}
	}
	return in
}

var jobNotFoundRegEx = regexp.MustCompile(`^(?:Job (?:.+ )?does not exist|No recurring job )`)

// IsJobNotFound reports whether a command failed because the job or recurring job doesn't exist. Client.Get, Client.GetJob and
// Client.GetRecurringJob return redis.ErrNil instead.
func IsJobNotFound(err error) bool {
	c, ok := errors.AsType[*CommandError](err)
	return ok && jobNotFoundRegEx.MatchString(c.Message)
}

// Each qless-core command words this differently, e.g. "given out to", "handed out to" or "running with".
var jobLostRegEx = regexp.MustCompile(`(?:to|with) another worker: `)

// IsJobLost reports whether a command failed because another worker now holds the job.
func IsJobLost(err error) bool {
	c, ok := errors.AsType[*CommandError](err)
	return ok && jobLostRegEx.MatchString(c.Message)
}
