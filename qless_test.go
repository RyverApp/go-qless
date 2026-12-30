package qless

import (
	"cmp"
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/redis"
)

var (
	redisHost, redisPort string
	redisDB              int
)

func TestMain(m *testing.M) {
	host, port, db := os.Getenv("REDIS_HOST"), os.Getenv("REDIS_PORT"), os.Getenv("REDIS_DB")
	if host != "" || port != "" || db != "" {
		redisHost, redisPort = cmp.Or(host, "localhost"), cmp.Or(port, "6379")
		var err error
		if redisDB, err = strconv.Atoi(cmp.Or(db, "0")); err != nil {
			panic(err)
		}
		m.Run()
		return
	}

	ctx := context.Background()
	ctr, err := redis.Run(ctx, "redis:"+cmp.Or(os.Getenv("REDIS_VERSION"), "7-alpine"))
	defer func() { _ = testcontainers.TerminateContainer(ctr) }()
	if err != nil {
		panic(err)
	}
	if redisHost, err = ctr.Host(ctx); err != nil {
		panic(err)
	}
	mappedPort, err := ctr.MappedPort(ctx, "6379/tcp")
	if err != nil {
		panic(err)
	}
	redisPort = mappedPort.Port()

	m.Run()
}

func newClientFlush() *Client {
	c, err := Dial(redisHost, redisPort, DialDatabase(redisDB))
	if err != nil {
		panic(err.Error())
	}
	cn := c.pool.Get()
	defer func() { _ = cn.Close() }()

	if _, err := cn.Do("FLUSHDB"); err != nil {
		panic(err.Error())
	}

	return c
}
