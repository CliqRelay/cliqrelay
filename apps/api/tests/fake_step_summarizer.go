package tests

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/types"
)

type FakeStepSummarizer struct {
	IsEnabled bool
	Vision    bool
	Delay     time.Duration
	Err       error
	FailFor   map[string]bool

	mu      sync.Mutex
	inputs  []types.StepSummaryInput
	current atomic.Int32
	maxSeen atomic.Int32
}

func NewFakeStepSummarizer() *FakeStepSummarizer {
	return &FakeStepSummarizer{IsEnabled: true}
}

func (f *FakeStepSummarizer) Enabled() bool { return f.IsEnabled }

func (f *FakeStepSummarizer) SupportsVision() bool { return f.Vision }

func (f *FakeStepSummarizer) Summarize(ctx context.Context, input types.StepSummaryInput) (types.StepSummaryResult, error) {
	now := f.current.Add(1)
	for {
		max := f.maxSeen.Load()
		if now <= max || f.maxSeen.CompareAndSwap(max, now) {
			break
		}
	}
	defer f.current.Add(-1)

	f.mu.Lock()
	f.inputs = append(f.inputs, input)
	f.mu.Unlock()

	if f.Delay > 0 {
		select {
		case <-time.After(f.Delay):
		case <-ctx.Done():
			return types.StepSummaryResult{}, ctx.Err()
		}
	}

	key := ""
	if input.ActionText != nil {
		key = *input.ActionText
	}
	if f.FailFor != nil && f.FailFor[key] {
		return types.StepSummaryResult{}, constants.ErrAISummarizationFailed
	}
	if f.Err != nil {
		return types.StepSummaryResult{}, f.Err
	}

	return types.StepSummaryResult{
		Output:     types.StepSummaryOutput{Title: "Click save", Summary: "Saves the form."},
		VisionUsed: len(input.ImageData) > 0,
	}, nil
}

func (f *FakeStepSummarizer) CapturedInputs() []types.StepSummaryInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]types.StepSummaryInput(nil), f.inputs...)
}

func (f *FakeStepSummarizer) MaxConcurrent() int32 {
	return f.maxSeen.Load()
}
