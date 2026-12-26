package lifecycle_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/CliqRelay/cliqrelay/services/lifecycle"
)

func TestDispatch(t *testing.T) {
	t.Parallel()

	// GIVEN
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var calls []int
	var contextErrs []error
	observer := func(id int, err error) func(context.Context) error {
		return func(ctx context.Context) error {
			calls = append(calls, id)
			contextErrs = append(contextErrs, ctx.Err())
			return err
		}
	}
	hooks := []func(context.Context) error{observer(1, assert.AnError), observer(2, nil)}

	// WHEN
	lifecycle.Dispatch(ctx, nil, "test.event", hooks, func(ctx context.Context, hook func(context.Context) error) error {
		return hook(ctx)
	})

	// THEN
	assert.Equal(t, []int{1, 2}, calls)
	assert.Equal(t, []error{nil, nil}, contextErrs)
}

func TestDispatchWithin(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name          string
		limit         time.Duration
		cancelAfter   time.Duration
		stallsPrepare bool
		wantErr       error
	}{
		{name: "stops waiting for a hook when the limit passes", limit: 20 * time.Millisecond, cancelAfter: time.Hour, wantErr: context.DeadlineExceeded},
		{name: "stops waiting for a hook when the caller is cancelled", limit: time.Hour, cancelAfter: 20 * time.Millisecond, wantErr: context.Canceled},
		{name: "stops waiting for the preparation when the limit passes", limit: 20 * time.Millisecond, cancelAfter: time.Hour, stallsPrepare: true, wantErr: context.DeadlineExceeded},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			timer := time.AfterFunc(tc.cancelAfter, cancel)
			t.Cleanup(func() { timer.Stop() })
			release := make(chan struct{})
			t.Cleanup(func() { close(release) })
			seen := make(chan error, 1)
			stall := func(ctx context.Context) {
				<-ctx.Done()
				seen <- ctx.Err()
				<-release
			}
			hooks := []func(context.Context){stall}
			prepare := func(ctx context.Context) (func(context.Context, func(context.Context)) error, bool) {
				if tc.stallsPrepare {
					stall(ctx)
					return nil, false
				}
				return func(ctx context.Context, hook func(context.Context)) error {
					hook(ctx)
					return nil
				}, true
			}
			started := time.Now()

			// WHEN
			lifecycle.DispatchWithin(ctx, tc.limit, nil, "test.event", hooks, prepare)

			// THEN
			assert.Less(t, time.Since(started), 2*time.Second)
			select {
			case err := <-seen:
				assert.ErrorIs(t, err, tc.wantErr)
			case <-time.After(2 * time.Second):
				t.Fatal("stalled work was not told to stop")
			}
		})
	}
}
