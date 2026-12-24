//go:build integration

package authlimit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"os"
	"testing"
	"time"

	"github.com/kar1hsu/go-seed/pkg/clientip"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Two processes must see a new quota on the same 60-second counters. All keys
// have a unique test prefix and expire without scanning or flushing Redis.
func TestLiveIPQuotasShareCounters(t *testing.T) {
	cache, err := redis.NewRedis(redis.RedisConf{
		Host: net.JoinHostPort(os.Getenv("REDIS_HOST"), os.Getenv("REDIS_PORT")),
		Type: redis.NodeType, Pass: os.Getenv("REDIS_PASSWORD"), PingTimeout: 3 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		t.Fatal(err)
	}
	prefix := "test:member-rates:" + hex.EncodeToString(id[:]) + ":"
	login, register, calls := 2, 4, 0
	read := func(context.Context) (int, int, error) {
		calls++
		return login, register, nil
	}
	a, b := NewDynamic(cache, prefix, read), NewDynamic(cache, prefix, read)
	ctx := clientip.With(context.Background(), "192.0.2.31")
	check := func(l *Limiter, key string, want codes.Code) {
		t.Helper()
		if err := l.Allow(ctx, key); status.Code(err) != want {
			t.Fatalf("%s: %v, want %s", key, err, want)
		}
	}
	check(a, "user1", codes.OK)
	check(b, "register:user1", codes.OK)
	login, register = 1, 1
	check(b, "user2", codes.ResourceExhausted)
	check(a, "register:user2", codes.ResourceExhausted)
	login = 3
	check(a, "user3", codes.OK)
	check(b, "register:user3", codes.ResourceExhausted)
	register = 4
	check(b, "register:user4", codes.OK)
	check(b, "user4", codes.ResourceExhausted)
	check(a, "password:42", codes.OK)
	if calls != 8 {
		t.Fatalf("wanted one lookup per anonymous request, got %d", calls)
	}
}
