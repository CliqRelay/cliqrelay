package types

import (
	"github.com/CliqRelay/cliqrelay/models"
)

const (
	StepSummarizeStatusSucceeded = "succeeded"
	StepSummarizeStatusFailed    = "failed"
)

type StepSummaryOutput struct {
	Title   string `json:"title" jsonschema_description:"Action-oriented imperative title for the step, at most 120 characters." required:"true"`
	Summary string `json:"summary" jsonschema_description:"One or two sentence summary of the step, at most 500 characters." required:"true"`
}

type StepSummaryInput struct {
	Type          models.StepType
	Action        *models.StepAction
	ActionText    *string
	URL           *string
	Notes         *string
	TargetElement map[string]any
	CanvasContent *models.StepCanvasContent
	GuideTitle    string
	PreviousLine  string
	NextLine      string
	ImageData     []byte
	ImageMimeType string
}

type StepSummaryResult struct {
	Output     StepSummaryOutput
	VisionUsed bool
}

type SummarizeStepResult struct {
	Step       *models.Step
	VisionUsed bool
	Output     StepSummaryOutput
}

type SummarizeStepResponse struct {
	Step       *models.Step      `json:"step" required:"true" nullable:"false"`
	VisionUsed bool              `json:"vision_used" required:"true"`
	Output     StepSummaryOutput `json:"output" required:"true"`
}

type StepSummarizeResult struct {
	StepID     string             `json:"step_id" required:"true"`
	Status     string             `json:"status" required:"true"`
	Step       *models.Step       `json:"step,omitempty" nullable:"true"`
	VisionUsed bool               `json:"vision_used" required:"true"`
	Output     *StepSummaryOutput `json:"output,omitempty" nullable:"true"`
	Error      string             `json:"error,omitempty" nullable:"true"`
}

type SummarizeAllStepsResult struct {
	GuideID        string
	Results        []*StepSummarizeResult
	SucceededCount int
	FailedCount    int
}

type SummarizeAllStepsResponse struct {
	GuideID        string                 `json:"guide_id" required:"true"`
	Results        []*StepSummarizeResult `json:"results" required:"true" nullable:"false"`
	SucceededCount int                    `json:"succeeded_count" required:"true"`
	FailedCount    int                    `json:"failed_count" required:"true"`
}
