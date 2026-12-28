package steps

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	authulamodels "github.com/Authula/authula/models"
	"github.com/google/uuid"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

const summarizeAllConcurrency = 3

const maxStepImageBytes = 8 << 20

var allowedScreenshotMimeTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/webp": true,
	"image/gif":  true,
}

var screenshotMimeByExtension = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
	".gif":  "image/gif",
}

func (s *StepsService) SummarizeStep(ctx context.Context, actor *authulamodels.Actor, stepID string) (*types.SummarizeStepResult, error) {
	if !s.summarizerEnabled() {
		return nil, constants.ErrAISummarizationNotConfigured
	}
	if strings.TrimSpace(stepID) == "" {
		return nil, constants.ErrInvalidStepID
	}
	if _, err := uuid.Parse(stepID); err != nil {
		return nil, constants.ErrInvalidStepID
	}

	step, err := s.stepsRepo.GetByID(ctx, stepID)
	if err != nil {
		return nil, err
	}
	if step == nil {
		return nil, constants.ErrStepNotFound
	}

	guide, err := s.guidesRepo.GetByID(ctx, step.GuideID.String())
	if err != nil {
		return nil, err
	}
	if guide == nil {
		return nil, constants.ErrGuideNotFound
	}

	steps, err := s.stepsRepo.GetByGuideID(ctx, step.GuideID.String())
	if err != nil {
		return nil, err
	}

	return s.summarizeOne(ctx, actor, step, guide, steps)
}

func (s *StepsService) SummarizeAllSteps(ctx context.Context, actor *authulamodels.Actor, guideID string) (*types.SummarizeAllStepsResult, error) {
	if !s.summarizerEnabled() {
		return nil, constants.ErrAISummarizationNotConfigured
	}
	if strings.TrimSpace(guideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}
	if _, err := uuid.Parse(guideID); err != nil {
		return nil, constants.ErrInvalidGuideID
	}

	guide, err := s.guidesRepo.GetByID(ctx, guideID)
	if err != nil {
		return nil, err
	}
	if guide == nil {
		return nil, constants.ErrGuideNotFound
	}

	steps, err := s.stepsRepo.GetByGuideID(ctx, guideID)
	if err != nil {
		return nil, err
	}

	results := make([]*types.StepSummarizeResult, len(steps))
	semaphore := make(chan struct{}, summarizeAllConcurrency)

	var wg sync.WaitGroup
	for index, step := range steps {
		if ctx.Err() != nil {
			results[index] = cancelledResult(step)
			continue
		}

		select {
		case semaphore <- struct{}{}:
		case <-ctx.Done():
			results[index] = cancelledResult(step)
			continue
		}
		if ctx.Err() != nil {
			<-semaphore
			results[index] = cancelledResult(step)
			continue
		}

		wg.Add(1)
		go func(index int, step *models.Step) {
			defer wg.Done()
			defer func() { <-semaphore }()

			result, err := s.summarizeOne(ctx, actor, step, guide, steps)
			if err != nil {
				results[index] = failedResult(step, ctx)
				return
			}
			results[index] = &types.StepSummarizeResult{
				StepID:     step.ID.String(),
				Status:     types.StepSummarizeStatusSucceeded,
				Step:       result.Step,
				VisionUsed: result.VisionUsed,
				Output:     &result.Output,
			}
		}(index, step)
	}
	wg.Wait()

	for index, result := range results {
		if result == nil {
			results[index] = cancelledResult(steps[index])
		}
	}

	succeeded := 0
	for _, result := range results {
		if result.Status == types.StepSummarizeStatusSucceeded {
			succeeded++
		}
	}

	return &types.SummarizeAllStepsResult{
		GuideID:        guideID,
		Results:        results,
		SucceededCount: succeeded,
		FailedCount:    len(results) - succeeded,
	}, nil
}

func (s *StepsService) summarizerEnabled() bool {
	return s.summarizer != nil && s.summarizer.Enabled()
}

func (s *StepsService) summarizeOne(ctx context.Context, actor *authulamodels.Actor, step *models.Step, guide *models.Guide, allSteps []*models.Step) (*types.SummarizeStepResult, error) {
	input := buildSummaryInput(step, guide, allSteps)

	if imageData, mimeType := s.fetchStepImage(ctx, step); len(imageData) > 0 {
		input.ImageData = imageData
		input.ImageMimeType = mimeType
	}

	result, err := s.summarizer.Summarize(ctx, input)
	if err != nil {
		return nil, err
	}

	title := result.Output.Title
	summary := result.Output.Summary
	updated, err := s.stepsRepo.Update(ctx, &types.UpdateStepDTO{
		ID:      step.ID,
		Title:   &title,
		Summary: &summary,
	})
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, constants.ErrStepNotFound
	}

	s.enrichMediaAssets(ctx, updated)
	s.events.Updated(ctx, actor, updated)

	return &types.SummarizeStepResult{
		Step:       updated,
		VisionUsed: result.VisionUsed,
		Output:     result.Output,
	}, nil
}

func buildSummaryInput(step *models.Step, guide *models.Guide, allSteps []*models.Step) types.StepSummaryInput {
	input := types.StepSummaryInput{
		Type:          step.Type,
		Action:        step.Action,
		ActionText:    step.ActionText,
		URL:           step.URL,
		Notes:         step.Notes,
		TargetElement: step.TargetElement,
		CanvasContent: step.CanvasContent,
	}
	if guide != nil {
		input.GuideTitle = guide.Title
	}

	index := slices.IndexFunc(allSteps, func(candidate *models.Step) bool {
		return candidate != nil && candidate.ID == step.ID
	})
	if index >= 0 {
		if index > 0 {
			input.PreviousLine = stepDisplayLine(allSteps[index-1])
		}
		if index+1 < len(allSteps) {
			input.NextLine = stepDisplayLine(allSteps[index+1])
		}
	}

	return input
}

func stepDisplayLine(step *models.Step) string {
	if step == nil {
		return ""
	}
	if step.Title != nil && strings.TrimSpace(*step.Title) != "" {
		return strings.TrimSpace(*step.Title)
	}
	if step.ActionText != nil && strings.TrimSpace(*step.ActionText) != "" {
		return strings.TrimSpace(*step.ActionText)
	}
	if step.CanvasContent != nil && step.CanvasContent.HeadingText != nil {
		return strings.TrimSpace(*step.CanvasContent.HeadingText)
	}
	return ""
}

func (s *StepsService) fetchStepImage(ctx context.Context, step *models.Step) ([]byte, string) {
	if !s.summarizer.SupportsVision() || !step.SupportsMedia() {
		return nil, ""
	}

	for _, asset := range step.MediaAssets {
		if asset == nil || asset.StoragePath == "" {
			continue
		}
		mimeType := screenshotMimeType(asset)
		if !allowedScreenshotMimeTypes[mimeType] {
			continue
		}

		data, ok := s.readStepImage(ctx, asset.StoragePath)
		if !ok {
			continue
		}
		if detected := http.DetectContentType(data); allowedScreenshotMimeTypes[detected] {
			mimeType = detected
		}
		return data, mimeType
	}

	return nil, ""
}

func (s *StepsService) readStepImage(ctx context.Context, storagePath string) ([]byte, bool) {
	fetchCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	reader, err := s.storageService.GetObject(fetchCtx, s.bucket, storagePath)
	if err != nil {
		s.logger.Warn("step screenshot fetch failed, continuing text-only", slog.String("storage_path", storagePath), slog.String("err", err.Error()))
		return nil, false
	}
	defer func() {
		if err := reader.Close(); err != nil {
			s.logger.Warn("step screenshot close failed", slog.String("storage_path", storagePath), slog.String("err", err.Error()))
		}
	}()

	data, err := io.ReadAll(io.LimitReader(reader, maxStepImageBytes+1))
	if err != nil {
		s.logger.Warn("step screenshot read failed, continuing text-only", slog.String("storage_path", storagePath), slog.String("err", err.Error()))
		return nil, false
	}
	if len(data) == 0 || len(data) > maxStepImageBytes {
		s.logger.Warn("step screenshot rejected, continuing text-only", slog.String("storage_path", storagePath), slog.Int("bytes", len(data)))
		return nil, false
	}
	return data, true
}

func screenshotMimeType(asset *models.MediaAsset) string {
	if asset.MimeType != nil && strings.TrimSpace(*asset.MimeType) != "" {
		return strings.ToLower(strings.TrimSpace(*asset.MimeType))
	}
	return screenshotMimeByExtension[strings.ToLower(filepath.Ext(asset.StoragePath))]
}

func cancelledResult(step *models.Step) *types.StepSummarizeResult {
	return &types.StepSummarizeResult{
		StepID: step.ID.String(),
		Status: types.StepSummarizeStatusFailed,
		Error:  "cancelled",
	}
}

func failedResult(step *models.Step, ctx context.Context) *types.StepSummarizeResult {
	message := "summarization failed"
	if errors.Is(ctx.Err(), context.Canceled) {
		message = "cancelled"
	}
	return &types.StepSummarizeResult{
		StepID: step.ID.String(),
		Status: types.StepSummarizeStatusFailed,
		Error:  message,
	}
}
