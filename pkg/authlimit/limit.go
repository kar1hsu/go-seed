// Package authlimit separates anonymous source quotas from authenticated password attempts.
package authlimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/kar1hsu/go-seed/pkg/clientip"
	"github.com/kar1hsu/go-seed/pkg/xerr"
	"github.com/zeromicro/go-zero/core/limit"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"google.golang.org/grpc/codes"
)

type Take func(context.Context, string) error
type Limiter struct{ Login, Account, Register, Password Take }

func take(ctx context.Context, period *limit.PeriodLimit, key string) error {
	digest := sha256.Sum256([]byte(key))
	result, err := period.TakeCtx(ctx, hex.EncodeToString(digest[:]))
	if err != nil {
		return xerr.New(codes.Unavailable)
	}
	if result == limit.OverQuota {
		return xerr.New(codes.ResourceExhausted)
	}
	return nil
}

func fixedLimit(cache *redis.Redis, prefix string, n int) Take {
	period := limit.NewPeriodLimit(60, n, cache, prefix)
	return func(ctx context.Context, key string) error {
		return take(ctx, period, key)
	}
}

func New(cache *redis.Redis, prefix string, login, register int) *Limiter {
	return newLimiter(cache, prefix, func(keyPrefix string, registration bool) Take {
		if registration {
			return fixedLimit(cache, keyPrefix, register)
		}
		return fixedLimit(cache, keyPrefix, login)
	})
}

// NewDynamic resolves IP quotas on demand. Reusing the same Redis keys keeps
// counters and window expiration intact across edits and process replicas.
func NewDynamic(cache *redis.Redis, prefix string, rates func(context.Context) (login, register int, err error)) *Limiter {
	dynamic := func(keyPrefix string, registration bool) Take {
		return func(ctx context.Context, key string) error {
			login, register, err := rates(ctx)
			if err != nil || login < 1 || register < 1 {
				return xerr.New(codes.Unavailable)
			}
			n := login
			if registration {
				n = register
			}
			return take(ctx, limit.NewPeriodLimit(60, n, cache, keyPrefix), key)
		}
	}
	return newLimiter(cache, prefix, dynamic)
}

func newLimiter(cache *redis.Redis, prefix string, ipLimit func(string, bool) Take) *Limiter {
	return &Limiter{
		Login:    ipLimit(prefix+"login-ip:", false),
		Register: ipLimit(prefix+"register-ip:", true),
		Account:  fixedLimit(cache, prefix+"login-ip-account:", 10),
		Password: fixedLimit(cache, prefix+"password-account:", 5),
	}
}

func (l *Limiter) Allow(ctx context.Context, key string) error {
	// This key is produced only after validating the authenticated account, never from request body.
	if strings.HasPrefix(key, "password:") {
		return l.Password(ctx, key)
	}
	ip := clientip.From(ctx)
	if !clientip.Valid(ip) {
		return xerr.New(codes.Unauthenticated)
	}
	if strings.HasPrefix(key, "register:") {
		return l.Register(ctx, ip)
	}
	if err := l.Login(ctx, ip); err != nil {
		return err
	}
	return l.Account(ctx, ip+"/"+key)
}

// Gate bounds expensive password work without an unbounded waiting queue.
type Gate chan struct{}

func NewGate(n int) Gate { return make(Gate, n) }
func (g Gate) Acquire(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case g <- struct{}{}:
		return func() { <-g }, nil
	default:
		return nil, xerr.New(codes.ResourceExhausted)
	}
}
