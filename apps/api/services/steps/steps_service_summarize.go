package steps

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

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

func (s *StepsService) SummarizeStep(ctx context.Context, step *models.Step, guideTitle string) (*types.SummarizeStepResult, error) {
	if !s.summarizerEnabled() {
		return nil, constants.ErrAISummarizationNotConfigured
	}
	if step == nil {
		return nil, constants.ErrStepNotFound
	}

	previous, next, err := s.stepsRepo.GetNeighbors(ctx, step.GuideID.String(), step.SortOrder)
	if err != nil {
		return nil, err
	}

	return s.summarizeOne(ctx, step, guideTitle, stepDisplayLine(previous), stepDisplayLine(next))
}

func (s *StepsService) summarizerEnabled() bool {
	return s.summarizer != nil && s.summarizer.Enabled()
}

func (s *StepsService) summarizeOne(ctx context.Context, step *models.Step, guideTitle string, previousLine string, nextLine string) (*types.SummarizeStepResult, error) {
	input := buildSummaryInput(step, guideTitle, previousLine, nextLine)

	if imageData, mimeType := s.fetchStepImage(ctx, step); len(imageData) > 0 {
		input.ImageData = imageData
		input.ImageMimeType = mimeType
	}

	result, err := s.summarizer.Summarize(ctx, input)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func buildSummaryInput(step *models.Step, guideTitle string, previousLine string, nextLine string) types.StepSummaryInput {
	return types.StepSummaryInput{
		Type:          step.Type,
		Action:        step.Action,
		ActionText:    step.ActionText,
		URL:           step.URL,
		Notes:         step.Notes,
		TargetElement: step.TargetElement,
		CanvasContent: step.CanvasContent,
		GuideTitle:    guideTitle,
		PreviousLine:  previousLine,
		NextLine:      nextLine,
	}
}

func stepDisplayLine(step *models.Step) string {
	if step == nil {
		return ""
	}
	return displayText(step.ActionText, step.CanvasContent)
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

type imageReadResult struct {
	data []byte
	err  error
}

func (s *StepsService) readStepImage(ctx context.Context, storagePath string) ([]byte, bool) {
	fetchCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	reader, err := s.storageService.GetObject(fetchCtx, s.bucket, storagePath)
	if err != nil {
		s.logger.Warn("step screenshot fetch failed, continuing text-only", slog.String("storage_path", storagePath), slog.String("err", err.Error()))
		return nil, false
	}

	var closeOnce sync.Once
	var closeErr error
	closeReader := func() {
		closeOnce.Do(func() { closeErr = reader.Close() })
	}
	defer func() {
		closeReader()
		if closeErr != nil {
			s.logger.Warn("step screenshot close failed", slog.String("storage_path", storagePath), slog.String("err", closeErr.Error()))
		}
	}()

	readDone := make(chan imageReadResult, 1)
	go func() {
		data, readErr := io.ReadAll(io.LimitReader(reader, maxStepImageBytes+1))
		readDone <- imageReadResult{data: data, err: readErr}
	}()

	var result imageReadResult
	select {
	case <-fetchCtx.Done():
		closeReader()
		s.logger.Warn("step screenshot read timed out, continuing text-only", slog.String("storage_path", storagePath), slog.String("err", fetchCtx.Err().Error()))
		return nil, false
	case result = <-readDone:
	}

	if result.err != nil {
		s.logger.Warn("step screenshot read failed, continuing text-only", slog.String("storage_path", storagePath), slog.String("err", result.err.Error()))
		return nil, false
	}
	if len(result.data) == 0 || len(result.data) > maxStepImageBytes {
		s.logger.Warn("step screenshot rejected, continuing text-only", slog.String("storage_path", storagePath), slog.Int("bytes", len(result.data)))
		return nil, false
	}
	return result.data, true
}

func screenshotMimeType(asset *models.MediaAsset) string {
	if asset.MimeType != nil && strings.TrimSpace(*asset.MimeType) != "" {
		if declared := strings.ToLower(strings.TrimSpace(*asset.MimeType)); allowedScreenshotMimeTypes[declared] {
			return declared
		}
	}
	return screenshotMimeByExtension[strings.ToLower(filepath.Ext(asset.StoragePath))]
}
