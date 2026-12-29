package types

import (
	"github.com/CliqRelay/cliqrelay/models"
)

type StepSummaryOutput struct {
	Title   string `json:"title" jsonschema:"description=Action-oriented imperative title for the step, at most 120 characters." required:"true"`
	Summary string `json:"summary" jsonschema:"description=One or two sentence summary of the step, at most 500 characters." required:"true"`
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
	VisionUsed bool
	Output     StepSummaryOutput
}

type SummarizeStepResponse struct {
	VisionUsed bool              `json:"vision_used" required:"true"`
	Output     StepSummaryOutput `json:"output" required:"true"`
}
