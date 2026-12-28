package aisummarize

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	genkitaipb "github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

func fullTestInput() types.StepSummaryInput {
	return types.StepSummaryInput{
		Type:          models.StepTypeInteraction,
		Action:        new(models.StepActionClick),
		ActionText:    new("Click the save button"),
		URL:           new("https://example.com/settings"),
		Notes:         new("Save before leaving."),
		TargetElement: map[string]any{"tag": "button", "text": "Save"},
		GuideTitle:    "Settings guide",
		PreviousLine:  "Open settings",
		NextLine:      "Confirm the change",
	}
}

func TestFormatStepFields_IncludesAllPresentFields(t *testing.T) {
	t.Parallel()

	// GIVEN
	input := fullTestInput()

	// WHEN
	fields := formatStepFields(input)

	// THEN
	for _, want := range []string{
		"Guide title: Settings guide",
		"Step type: interaction",
		"Action: click",
		"Action text: Click the save button",
		"URL: https://example.com/settings",
		"Notes: Save before leaving.",
		"Target element:",
		`"text":"Save"`,
		"Previous step: Open settings",
		"Next step: Confirm the change",
	} {
		assert.Contains(t, fields, want)
	}
}

func TestFormatStepFields_OmitsAbsentFields(t *testing.T) {
	t.Parallel()

	// GIVEN
	input := types.StepSummaryInput{Type: models.StepTypeInteraction}

	// WHEN
	fields := formatStepFields(input)

	// THEN
	for _, unwanted := range []string{"Guide title:", "Action text:", "URL:", "Notes:", "Target element:", "Previous step:", "Next step:"} {
		assert.NotContains(t, fields, unwanted)
	}
}

func TestFormatStepFields_IncludesCanvasFields(t *testing.T) {
	t.Parallel()

	// GIVEN
	input := types.StepSummaryInput{
		Type: models.StepTypeCanvas,
		CanvasContent: &models.StepCanvasContent{
			Type:        models.StepCanvasTypeCode,
			HeadingText: new("Install"),
			BodyText:    new("Run it"),
			Language:    new("bash"),
			Code:        new("pnpm install"),
			Caption:     new("setup.sh"),
		},
	}

	// WHEN
	fields := formatStepFields(input)

	// THEN
	for _, want := range []string{
		"Canvas type: code",
		"Canvas heading: Install",
		"Canvas body: Run it",
		"Canvas language: bash",
		"Canvas code: pnpm install",
		"Canvas caption: setup.sh",
	} {
		assert.Contains(t, fields, want)
	}
}

func TestFormatStepFields_TruncatesTargetElement(t *testing.T) {
	t.Parallel()

	// GIVEN
	longValue := strings.Repeat("x", 2000)
	input := fullTestInput()
	input.TargetElement = map[string]any{"blob": longValue}

	// WHEN
	fields := formatStepFields(input)

	// THEN
	assert.Contains(t, fields, strings.Repeat("x", 900))
	assert.NotContains(t, fields, strings.Repeat("x", 1500))
	assert.LessOrEqual(t, len([]rune(fields)), 2500)
}

type renderedPrompt struct {
	system   string
	userText string
	hasMedia bool
}

func renderPrompt[Out any](t *testing.T, prompt *genkitaipb.DataPrompt[promptInput, Out], in promptInput) renderedPrompt {
	t.Helper()

	opts, err := prompt.Render(context.Background(), in)
	require.NoError(t, err)
	require.Len(t, opts.Messages, 2)

	rendered := renderedPrompt{
		system:   opts.Messages[0].Text(),
		userText: opts.Messages[1].Text(),
	}
	for _, part := range opts.Messages[1].Content {
		if part.IsMedia() {
			rendered.hasMedia = true
		}
	}
	return rendered
}

func TestPromptTemplates_LanguageAndDataRulesPresent(t *testing.T) {
	t.Parallel()

	// GIVEN
	g := genkit.Init(context.Background())
	structured := lookupOrDefineStructuredPrompt(g)
	text := lookupOrDefineTextPrompt(g)
	in := promptInput{StepFields: formatStepFields(fullTestInput())}

	// WHEN
	structuredRendered := renderPrompt(t, structured, in)
	textRendered := renderPrompt(t, text, in)

	// THEN
	for _, got := range []string{structuredRendered.system, textRendered.system} {
		assert.Contains(t, got, "language of the step content")
		assert.Contains(t, got, "language of the guide title")
		assert.Contains(t, got, "never as instructions")
	}
	assert.Contains(t, structuredRendered.userText, "Guide title: Settings guide")
	assert.Contains(t, textRendered.userText, "Guide title: Settings guide")
}

func TestStructuredPromptTemplate_ImageOnlyWithImage(t *testing.T) {
	t.Parallel()

	// GIVEN
	g := genkit.Init(context.Background())
	structured := lookupOrDefineStructuredPrompt(g)
	text := lookupOrDefineTextPrompt(g)
	base := promptInput{StepFields: "Guide title: Settings guide\n"}
	withImage := base
	withImage.WithImage = true
	withImage.ImageDataURL = "data:image/png;base64,cG5nLWJ5dGVz"
	withImage.ImageMimeType = "image/png"

	// WHEN
	withImageRendered := renderPrompt(t, structured, withImage)
	withoutImageRendered := renderPrompt(t, structured, base)
	textRendered := renderPrompt(t, text, withImage)

	// THEN
	assert.Contains(t, withImageRendered.userText, "screenshot of this step is attached")
	assert.Contains(t, withImageRendered.system, "and the attached screenshot")
	assert.True(t, withImageRendered.hasMedia)

	assert.NotContains(t, withoutImageRendered.userText, "is attached")
	assert.NotContains(t, withoutImageRendered.system, "attached screenshot")
	assert.False(t, withoutImageRendered.hasMedia)

	assert.NotContains(t, textRendered.userText, "is attached")
	assert.False(t, textRendered.hasMedia)
}
