package taskx

import (
	"context"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

// SlotLocker coordinates short registration transactions, never job execution.
type SlotLocker struct {
	cache                     *redis.Redis
	namespace, mode, database string
}

func NewSlotLocker(cache *redis.Redis, namespace, mode, database string) *SlotLocker {
	return &SlotLocker{cache: cache, namespace: namespace, mode: mode, database: database}
}

func (l *SlotLocker) lock(domain string, id uint64, slot time.Time) *redis.RedisLock {
	key := fmt.Sprintf("%s:%s:%s:schedule:%s:%d:%d", l.namespace, l.mode, domain, l.database, id, slot.Unix())
	return redis.NewRedisLock(l.cache, key)
}

func (l *SlotLocker) WithSlot(ctx context.Context, domain string, id uint64, slot time.Time, register func(context.Context) error) error {
	lock := l.lock(domain, id, slot)
	lock.SetExpire(10)
	acquired, err := lock.AcquireCtx(ctx)
	if err != nil || !acquired {
		return err
	}
	// A stale owner cannot release a replacement's lease. The domain still
	// checks the cursor and unique key in the transaction in case of expiry.
	defer func() {
		release, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_, _ = lock.ReleaseCtx(release)
	}()
	return register(ctx)
}
