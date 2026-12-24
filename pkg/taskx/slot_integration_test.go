//go:build integration

package taskx

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

func TestSlotLeaseAcrossReplicas(t *testing.T) {
	if os.Getenv("REDIS_PORT") == "" {
		t.Skip("run make test-rbac")
	}
	db := "test" + strconv.FormatInt(time.Now().UnixNano(), 10)
	replica := func() *SlotLocker {
		cache, err := redis.NewRedis(redis.RedisConf{
			Host: os.Getenv("REDIS_HOST") + ":" + os.Getenv("REDIS_PORT"),
			Type: redis.NodeType, Pass: os.Getenv("REDIS_PASSWORD"),
		})
		if err != nil {
			t.Fatal(err)
		}
		return NewSlotLocker(cache, "shop", "test", db)
	}
	a, b := replica(), replica()
	slot := time.Now().Truncate(time.Minute)
	const id = 2
	owner := a.lock("system", id, slot)
	owner.SetExpire(1)
	if ok, err := owner.Acquire(); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := b.WithSlot(context.Background(), "system", id, slot, func(context.Context) error {
		t.Fatal("second replica entered a locked slot")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	independent := NewSlotLocker(a.cache, "other-shop", "test", db).lock("system", id, slot)
	if ok, err := independent.Acquire(); err != nil || !ok {
		t.Fatal("another project blocked by the same schedule ID", err)
	}
	_, _ = independent.Release()
	var entered bool
	if err := b.WithSlot(context.Background(), "member", id, slot, func(context.Context) error {
		entered = true
		return nil
	}); err != nil || !entered {
		t.Fatal("another domain blocked by the same schedule ID", err)
	}
	next := slot.Add(time.Minute)
	other := b.lock("system", id, next)
	if ok, err := other.Acquire(); err != nil || !ok {
		t.Fatal("unrelated slot blocked", err)
	}
	_, _ = other.Release()
	replacement := b.lock("system", id, slot)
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
	if ok, err := a.lock("system", id, slot).Acquire(); err != nil || ok {
		t.Fatal("replacement lost its lock", err)
	}
}
