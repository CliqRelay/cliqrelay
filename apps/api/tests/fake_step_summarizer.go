package tests

import (
	"context"
	"sync"

	"github.com/CliqRelay/cliqrelay/types"
)

type FakeStepSummarizer struct {
	IsEnabled bool
	Vision    bool
	Err       error

	mu     sync.Mutex
	inputs []types.StepSummaryInput
}

func NewFakeStepSummarizer() *FakeStepSummarizer {
	return &FakeStepSummarizer{IsEnabled: true}
}

func (f *FakeStepSummarizer) Enabled() bool { return f.IsEnabled }

func (f *FakeStepSummarizer) SupportsVision() bool { return f.Vision }

func (f *FakeStepSummarizer) Summarize(ctx context.Context, input types.StepSummaryInput) (types.SummarizeStepResult, error) {
	f.mu.Lock()
	f.inputs = append(f.inputs, input)
	f.mu.Unlock()

	if f.Err != nil {
		return types.SummarizeStepResult{}, f.Err
	}

	return types.SummarizeStepResult{
		Output:     types.StepSummaryOutput{Title: "Click save", Summary: "Saves the form."},
		VisionUsed: len(input.ImageData) > 0,
	}, nil
}

func (f *FakeStepSummarizer) CapturedInputs() []types.StepSummaryInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]types.StepSummaryInput(nil), f.inputs...)
}
