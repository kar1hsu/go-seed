package taskx

import (
	"strings"
	"testing"

	"github.com/zeromicro/go-zero/core/conf"
)

func TestProjectQueueName(t *testing.T) {
	cfg := Config{Addr: "localhost:6379", DB: 1}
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
	t.Setenv("SCHEDULER_PORT", "9202")
	t.Setenv("QUEUE_HOST", "localhost")
	t.Setenv("QUEUE_PORT", "6379")
	t.Setenv("QUEUE_DB", "1")
	for _, service := range []string{"worker", "scheduler"} {
		path := "../../services/" + service + "/etc/" + service + ".yaml"
		for _, name := range []string{"on", "off", "true", "null", "shop_dev_tasks"} {
			t.Setenv("QUEUE_NAME", name)
			var c struct{ Queue Config }
			if err := conf.Load(path, &c, conf.UseEnv()); err != nil {
				t.Errorf("%s queue %q: %v", service, name, err)
				continue
			}
			if c.Queue.Name != name || c.Queue.Validate() != nil {
				t.Errorf("%s: expected valid queue %q, got %q", service, name, c.Queue.Name)
			}
		}
	}
}
