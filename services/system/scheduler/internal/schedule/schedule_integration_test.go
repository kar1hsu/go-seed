//go:build integration

package schedule

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

func TestSlotLeaseAcrossReplicas(t *testing.T) {
	if os.Getenv("REDIS_PORT") == "" {
		t.Skip("run make test-rbac")
	}
	db := "test" + strconv.FormatInt(time.Now().UnixNano(), 10)
	replica := func() *Runner {
		cache, err := redis.NewRedis(redis.RedisConf{Host: os.Getenv("REDIS_HOST") + ":" + os.Getenv("REDIS_PORT"), Type: "node"})
		if err != nil {
			t.Fatal(err)
		}
		return New(nil, cache, "shop", "test", db, time.UTC)
	}
	a, b := replica(), replica()
	slot := time.Now().Truncate(time.Minute)
	row := model.Schedule{ID: 2, NextRunAt: &slot}
	owner := a.lock(row)
	owner.SetExpire(1)
	if ok, err := owner.Acquire(); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := b.register(context.Background(), row); err != nil {
		t.Fatal(err)
	}
	independent := New(nil, a.cache, "other-shop", "test", db, time.UTC).lock(row)
	if ok, err := independent.Acquire(); err != nil || !ok {
		t.Fatal("another project blocked by the same schedule ID", err)
	}
	_, _ = independent.Release()
	next := slot.Add(time.Minute)
	other := b.lock(model.Schedule{ID: row.ID, NextRunAt: &next})
	if ok, err := other.Acquire(); err != nil || !ok {
		t.Fatal("unrelated slot blocked", err)
	}
	_, _ = other.Release()
	replacement := b.lock(row)
	replacement.SetExpire(10)
	deadline := time.Now().Add(4 * time.Second)
	for {
		ok, err := replacement.Acquire()
		if err != nil || time.Now().After(deadline) {
			t.Fatal("expired lease not recovered", err)
		}
		if ok {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	defer replacement.Release()
	if ok, err := owner.Release(); err != nil || ok {
		t.Fatal("stale owner released replacement", err)
	}
	if ok, err := a.lock(row).Acquire(); err != nil || ok {
		t.Fatal("replacement lost its lock", err)
	}
}
