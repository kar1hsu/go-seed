//go:build integration

// Package taskxtest creates uniquely named queues for integration tests.
package taskxtest

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/kar1hsu/go-seed/pkg/taskx"
)

func Queue(t *testing.T) taskx.Config {
	t.Helper()
	if os.Getenv("RABBITMQ_PORT") == "" {
		t.Skip("run make test-rbac with RabbitMQ")
	}
	c := taskx.Config{
		Addr: os.Getenv("RABBITMQ_HOST") + ":" + os.Getenv("RABBITMQ_PORT"), User: os.Getenv("RABBITMQ_USER"), Password: os.Getenv("RABBITMQ_PASSWORD"), Vhost: os.Getenv("RABBITMQ_VHOST"), TLS: os.Getenv("RABBITMQ_TLS") == "true",
		Name: fmt.Sprintf("goseed_test_%d_%d_system", os.Getpid(), time.Now().UnixNano()),
	}
	conn, err := c.Dial()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer conn.Close()
		for _, name := range []string{c.Name, c.Name + ".dead"} {
			ch, err := conn.Channel()
			if err != nil {
				t.Error(err)
				return
			}
			if _, err = ch.QueueDelete(name, false, false, false); err != nil {
				t.Error(err)
			}
			_ = ch.Close()
		}
	})
	return c
}
