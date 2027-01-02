package interfaces

import (
	"context"

	"github.com/CliqRelay/cliqrelay/types"
)

type StepSummarizer interface {
	Enabled() bool
	SupportsVision() bool
	Summarize(ctx context.Context, input types.StepSummaryInput) (types.SummarizeStepResult, error)
}
