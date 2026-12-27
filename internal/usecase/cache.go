package usecase

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// ttlCache menyimpan hasil load selama ttl. Bila memuat ulang gagal dan masih ada
// nilai lama, nilai lama dipakai (data referensi jarang berubah, lebih baik basi
// sebentar daripada semua request gagal).
type ttlCache[T any] struct {
	mu   sync.Mutex
	ttl  time.Duration
	now  func() time.Time
	load func(ctx context.Context) (T, error)
	val  T
	at   time.Time
	ok   bool
}

func newTTLCache[T any](ttl time.Duration, load func(ctx context.Context) (T, error)) *ttlCache[T] {
	return &ttlCache[T]{ttl: ttl, now: time.Now, load: load}
}

func (c *ttlCache[T]) get(ctx context.Context) (T, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ok && c.now().Sub(c.at) < c.ttl {
		return c.val, nil
	}
	v, err := c.load(ctx)
	if err != nil {
		if c.ok {
			slog.WarnContext(ctx, "reload failed, using stale reference data", "error", err)
			return c.val, nil
		}
		var zero T
		return zero, err
	}
	c.val, c.at, c.ok = v, c.now(), true
	return v, nil
}
