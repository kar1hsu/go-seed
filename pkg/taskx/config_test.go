package taskx

import (
	"strings"
	"testing"
)

func TestProjectQueueName(t *testing.T) {
	cfg := Config{Addr: "localhost:5672", User: "shop", Password: "test", Vhost: "/"}
	for _, name := range []string{"shop_dev_system", "my-shop_stage_system", "app_system"} {
		cfg.Name = name
		if err := cfg.Validate(); err != nil {
			t.Errorf("valid queue %q: %v", name, err)
		}
	}
	for _, name := range []string{"", "_system", "shop", "amq.test_system", "shop prod_system", "shop_member", strings.Repeat("x", 108) + "_system"} {
		cfg.Name = name
		if cfg.Validate() == nil {
			t.Errorf("accepted invalid queue %q", name)
		}
	}
}
