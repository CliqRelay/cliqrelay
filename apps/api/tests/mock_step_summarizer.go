package tests

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/CliqRelay/cliqrelay/types"
)

type MockStepSummarizer struct {
	mock.Mock
}

func (m *MockStepSummarizer) Enabled() bool {
	args := m.Called()
	return args.Bool(0)
}

func (m *MockStepSummarizer) SupportsVision() bool {
	args := m.Called()
	return args.Bool(0)
}

func (m *MockStepSummarizer) Summarize(ctx context.Context, input types.StepSummaryInput) (types.StepSummaryResult, error) {
	args := m.Called(ctx, input)
	return args.Get(0).(types.StepSummaryResult), args.Error(1)
}
