package source

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/testutil"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func newClock() *fakeClock { return &fakeClock{t: time.Unix(1000, 0)} }

func TestSharedDedupConcurrent(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	s := NewShared(DefaultReuse, newClock().Now, func(ctx context.Context, key string) (int, error) {
		calls.Add(1)
		started <- struct{}{}
		<-release
		return 42, nil
	})

	const n = 10
	var wg sync.WaitGroup
	results := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			v, err := s.Get(context.Background(), "a")
			testutil.Require(t, err == nil, err)
			results[i] = v
		}(i)
	}
	<-started
	// Give the other callers time to join the in-flight fetch.
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()

	testutil.Eq(t, calls.Load(), int32(1))
	for _, v := range results {
		testutil.Eq(t, v, 42)
	}
}

func TestSharedReuseWindow(t *testing.T) {
	clock := newClock()
	var calls atomic.Int32
	s := NewShared(2*time.Second, clock.Now, func(ctx context.Context, key string) (int, error) {
		return int(calls.Add(1)), nil
	})
	ctx := context.Background()

	v, _ := s.Get(ctx, "a")
	testutil.Eq(t, v, 1)
	clock.Advance(time.Second)
	v, _ = s.Get(ctx, "a")
	testutil.Eq(t, v, 1)
	clock.Advance(2 * time.Second)
	v, _ = s.Get(ctx, "a")
	testutil.Eq(t, v, 2)
	testutil.Eq(t, calls.Load(), int32(2))
}

func TestSharedErrorReused(t *testing.T) {
	clock := newClock()
	var calls atomic.Int32
	boom := errors.New("boom")
	s := NewShared(2*time.Second, clock.Now, func(ctx context.Context, key string) (int, error) {
		calls.Add(1)
		return 0, boom
	})
	ctx := context.Background()

	_, err := s.Get(ctx, "a")
	testutil.Require(t, errors.Is(err, boom), err)
	clock.Advance(time.Second)
	_, err = s.Get(ctx, "a")
	testutil.Require(t, errors.Is(err, boom), err)
	testutil.Eq(t, calls.Load(), int32(1))
	clock.Advance(2 * time.Second)
	_, _ = s.Get(ctx, "a")
	testutil.Eq(t, calls.Load(), int32(2))
}

func TestSharedCallerCancel(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	s := NewShared(DefaultReuse, newClock().Now, func(ctx context.Context, key string) (int, error) {
		calls.Add(1)
		started <- struct{}{}
		<-release
		// The fetch context must survive cancellation of the first caller.
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 7, nil
	})

	ctx1, cancel1 := context.WithCancel(context.Background())
	err1 := make(chan error, 1)
	go func() {
		_, err := s.Get(ctx1, "a")
		err1 <- err
	}()
	<-started

	type res struct {
		v   int
		err error
	}
	second := make(chan res, 1)
	go func() {
		v, err := s.Get(context.Background(), "a")
		second <- res{v, err}
	}()
	time.Sleep(50 * time.Millisecond)

	cancel1()
	testutil.Require(t, errors.Is(<-err1, context.Canceled), "first caller should see context.Canceled")

	close(release)
	r := <-second
	testutil.Require(t, r.err == nil, r.err)
	testutil.Eq(t, r.v, 7)
	testutil.Eq(t, calls.Load(), int32(1))
}

func TestSharedKeysIndependent(t *testing.T) {
	var calls atomic.Int32
	s := NewShared(DefaultReuse, newClock().Now, func(ctx context.Context, key string) (string, error) {
		calls.Add(1)
		return "v-" + key, nil
	})
	ctx := context.Background()

	a, _ := s.Get(ctx, "a")
	b, _ := s.Get(ctx, "b")
	testutil.Eq(t, a, "v-a")
	testutil.Eq(t, b, "v-b")
	testutil.Eq(t, calls.Load(), int32(2))
}

func TestSharedMaxKeys(t *testing.T) {
	var calls atomic.Int32
	s := NewShared(time.Hour, newClock().Now, func(ctx context.Context, key string) (int, error) {
		return int(calls.Add(1)), nil
	})
	ctx := context.Background()
	for i := 0; i < maxSharedKeys+1; i++ {
		_, _ = s.Get(ctx, string(rune('A'+i)))
	}
	testutil.Eq(t, len(s.entries), maxSharedKeys)
	before := calls.Load()
	_, _ = s.Get(ctx, "A") // oldest was evicted, so this fetches again
	testutil.Eq(t, calls.Load(), before+1)
}

func TestSharedPanicReachesAllWaiters(t *testing.T) {
	release := make(chan struct{})
	s := NewShared(DefaultReuse, newClock().Now, func(ctx context.Context, key string) (int, error) {
		<-release
		panic("boom secret")
	})
	const n = 5
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.Get(context.Background(), "a")
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	for _, err := range errs {
		testutil.Require(t, err != nil, "error expected")
		testutil.Eq(t, err.Error(), "internal error in source")
	}
}
