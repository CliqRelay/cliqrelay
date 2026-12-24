package lifecycle_test

import (
	"context"
	"testing"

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
