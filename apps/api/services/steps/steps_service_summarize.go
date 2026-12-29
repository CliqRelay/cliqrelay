package steps

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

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

func (s *StepsService) SummarizeStep(ctx context.Context, actor *authulamodels.Actor, step *models.Step) (*types.SummarizeStepResult, error) {
	if !s.summarizerEnabled() {
		return nil, constants.ErrAISummarizationNotConfigured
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

	previous, next, err := s.stepsRepo.GetNeighbors(ctx, step.GuideID.String(), step.SortOrder)
	if err != nil {
		return nil, err
	}

	return s.summarizeOne(ctx, step, guide, stepDisplayLine(previous), stepDisplayLine(next))
}

func (s *StepsService) summarizerEnabled() bool {
	return s.summarizer != nil && s.summarizer.Enabled()
}

func (s *StepsService) summarizeOne(ctx context.Context, step *models.Step, guide *models.Guide, previousLine string, nextLine string) (*types.SummarizeStepResult, error) {
	input := buildSummaryInput(step, guide, previousLine, nextLine)

	if imageData, mimeType := s.fetchStepImage(ctx, step); len(imageData) > 0 {
		input.ImageData = imageData
		input.ImageMimeType = mimeType
	}

	result, err := s.summarizer.Summarize(ctx, input)
	if err != nil {
		return nil, err
	}

	return &types.SummarizeStepResult{
		VisionUsed: result.VisionUsed,
		Output:     result.Output,
	}, nil
}

func buildSummaryInput(step *models.Step, guide *models.Guide, previousLine string, nextLine string) types.StepSummaryInput {
	input := types.StepSummaryInput{
		Type:          step.Type,
		Action:        step.Action,
		ActionText:    step.ActionText,
		URL:           step.URL,
		Notes:         step.Notes,
		TargetElement: step.TargetElement,
		CanvasContent: step.CanvasContent,
		PreviousLine:  previousLine,
		NextLine:      nextLine,
	}
	if guide != nil {
		input.GuideTitle = guide.Title
	}

	return input
}

func stepDisplayLine(step *models.Step) string {
	if step == nil {
		return ""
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
		detected := http.DetectContentType(data)
		if !allowedScreenshotMimeTypes[detected] {
			continue
		}
		return data, detected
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
		if declared := strings.ToLower(strings.TrimSpace(*asset.MimeType)); allowedScreenshotMimeTypes[declared] {
			return declared
		}
	}
	return screenshotMimeByExtension[strings.ToLower(filepath.Ext(asset.StoragePath))]
}
