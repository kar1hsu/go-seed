package taskx

import (
	"strings"
	"testing"

	"github.com/zeromicro/go-zero/core/conf"
)

func TestProjectQueueName(t *testing.T) {
	cfg := Config{Addr: "localhost:5672", User: "shop", Password: "test", Vhost: "/"}
	for _, name := range []string{"shop_dev_tasks", "my-shop_stage_tasks", "app_system", "shop_member", "shop", strings.Repeat("x", 114)} {
		cfg.Name = name
		if err := cfg.Validate(); err != nil {
			t.Errorf("valid queue %q: %v", name, err)
		}
	}
	for _, name := range []string{"", "_system", "9shop", "amq.test_tasks", "shop prod_tasks", "Shop", "shop/dead", strings.Repeat("x", 115)} {
		cfg.Name = name
		if cfg.Validate() == nil {
			t.Errorf("accepted invalid queue %q", name)
		}
	}
}

// Valid queue names can also be YAML booleans or null after environment expansion.
func TestQueueNameFromServiceYAML(t *testing.T) {
	t.Setenv("TASK_HOST", "localhost")
	t.Setenv("WORKER_PORT", "9201")
	t.Setenv("RABBITMQ_HOST", "localhost")
	t.Setenv("RABBITMQ_PORT", "5672")
	t.Setenv("RABBITMQ_USER", "shop")
	t.Setenv("RABBITMQ_PASSWORD", "test")
	t.Setenv("RABBITMQ_VHOST", "/")
	t.Setenv("RABBITMQ_TLS", "false")
	const path = "../../services/worker/etc/worker.yaml"
	for _, name := range []string{"on", "off", "true", "null", "shop_dev_tasks"} {
		t.Setenv("QUEUE_NAME", name)
		var c struct{ Queue Config }
		if err := conf.Load(path, &c, conf.UseEnv()); err != nil {
			t.Errorf("worker queue %q: %v", name, err)
			continue
		}
		if c.Queue.Name != name || c.Queue.Validate() != nil {
			t.Errorf("expected valid queue %q, got %q", name, c.Queue.Name)
		}
	}
}
