package qless

import (
	"reflect"
	"strings"
)

type RecurringJob struct {
	Tags     StringSlice
	Jid      string
	Retries  int
	Data     any
	Queue    string
	Interval int
	Count    int
	Klass    string
	Priority int

	c *Client
}

func (r *RecurringJob) Update(opts map[string]any) error {
	args := []any{"recur.update", timestamp(), r.Jid}

	vOf := reflect.ValueOf(r).Elem()
	for key, value := range opts {
		key = strings.ToLower(key)
		v := vOf.FieldByName(ucfirst(key))
		if v.IsValid() {
			if key == "data" {
				data, err := marshal(value)
				if err != nil {
					return err
				}
				value = string(data)
			}
			v.Set(reflect.ValueOf(value))
			args = append(args, key, value)
		}
	}

	_, err := r.c.Do(args...)
	return err
}

func (r *RecurringJob) Cancel() error {
	_, err := r.c.Do("unrecur", timestamp(), r.Jid)
	return err
}

func (r *RecurringJob) Tag(tags ...any) error {
	args := append([]any{"recur.tag", timestamp(), r.Jid}, tags...)
	_, err := r.c.Do(args...)
	return err
}

func (r *RecurringJob) Untag(tags ...any) error {
	args := append([]any{"recur.untag", timestamp(), r.Jid}, tags...)
	_, err := r.c.Do(args...)
	return err
}
