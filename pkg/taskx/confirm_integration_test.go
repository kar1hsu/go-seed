//go:build integration

package taskx

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestMandatoryReturnIsNotDelivery(t *testing.T) {
	if os.Getenv("RABBITMQ_PORT") == "" {
		t.Skip("run make test-rbac")
	}
	config := Config{Addr: os.Getenv("RABBITMQ_HOST") + ":" + os.Getenv("RABBITMQ_PORT"), User: os.Getenv("RABBITMQ_USER"), Password: os.Getenv("RABBITMQ_PASSWORD"), Vhost: os.Getenv("RABBITMQ_VHOST"), TLS: os.Getenv("RABBITMQ_TLS") == "true", Name: fmt.Sprintf("goseed_missing_%d_system", time.Now().UnixNano())}
	conn, ch, err := openChannel(config)
	if err != nil {
		t.Fatal(err)
	}
	defer closeConnection(conn)
	if err = ch.Confirm(false); err != nil {
		t.Fatal(err)
	}
	// The default exchange accepts the publish but has no queue to route it to.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = publisher(ch, config.Name)(ctx, "missing", "test", nil)
	if err == nil || err.Error() != "RabbitMQ message unroutable" {
		t.Fatal("unroutable message treated as a confirmed delivery", err)
	}
}
