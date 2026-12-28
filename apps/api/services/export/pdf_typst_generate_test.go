package export

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
)

// requireTypst skips the test when typst is unavailable locally, unless
// TYPST_REQUIRE=1 (CI), in which case the missing binary is a hard failure so
// the PDF pipeline can never silently lose coverage.
func requireTypst(t *testing.T) {
	t.Helper()

	if _, err := exec.LookPath("typst"); err != nil {
		if os.Getenv("TYPST_REQUIRE") == "1" {
			t.Fatalf("typst is required but was not found: %v", err)
		}
		t.Skip("typst not installed; skipping PDF generation test")
	}
}

var pdfPagePattern = regexp.MustCompile(`/Type\s*/Page[^s]`)

func pdfTextByPage(t *testing.T, pdf []byte) []string {
	t.Helper()

	pdftotext, err := exec.LookPath("pdftotext")
	if err != nil {
		if os.Getenv("TYPST_REQUIRE") == "1" {
			t.Fatalf("pdftotext is required for per-page assertions but was not found: %v", err)
		}
		t.Skip("pdftotext not installed; skipping per-page assertions")
	}

	pdfPath := filepath.Join(t.TempDir(), "output.pdf")
	require.NoError(t, os.WriteFile(pdfPath, pdf, 0o600))

	out, err := exec.Command(pdftotext, "-layout", pdfPath, "-").Output()
	require.NoError(t, err)

	pages := strings.Split(string(out), "\f")
	for len(pages) > 0 && strings.TrimSpace(pages[len(pages)-1]) == "" {
		pages = pages[:len(pages)-1]
	}
	return pages
}

func TestGeneratePDFWithTypst(t *testing.T) {
	t.Parallel()

	pngData := validPNG(t)
	jpegData := validJPEG(t)
	bucket := "test-bucket"
	ctx := context.Background()

	mediaStep := func() *models.Step {
		return &models.Step{
			ID:         uuid.New(),
			Type:       models.StepTypeInteraction,
			SortOrder:  "a",
			Action:     new(models.StepActionClick),
			ActionText: new("Click the button"),
			MediaAssets: []*models.MediaAsset{
				{StoragePath: "uploads/shot.png", MimeType: new("image/png")},
			},
		}
	}

	codeStep := func() *models.Step {
		lines := make([]string, 0, 61)
		lines = append(lines, strings.Repeat("const value = ", 14)+"42;")
		for range 60 {
			lines = append(lines, `fmt.Println("a deliberately long-ish line of code")`)
		}

		return &models.Step{
			ID:        uuid.New(),
			Type:      models.StepTypeCanvas,
			SortOrder: "a",
			CanvasContent: &models.StepCanvasContent{
				Type:     models.StepCanvasTypeCode,
				Language: new("go"),
				Code:     new(strings.Join(lines, "\n")),
				Caption:  new("main.go"),
			},
		}
	}

	cases := []struct {
		name       string
		steps      []*models.Step
		opts       *PDFRenderOptions
		setup      func(*tests.MockStorageService)
		expectCall bool
	}{
		{
			name:  "default unbranded output",
			steps: testSteps(),
		},
		{
			name:  "accent colour and hidden watermark",
			steps: testSteps(),
			opts:  &PDFRenderOptions{AccentColor: "#00bcff", HideWatermark: true},
		},
		{
			name:  "custom png logo",
			steps: testSteps(),
			opts:  &PDFRenderOptions{Logo: pngData},
		},
		{
			name:  "custom jpeg logo",
			steps: testSteps(),
			opts:  &PDFRenderOptions{Logo: jpegData},
		},
		{
			name: "mixed interaction and canvas steps",
			steps: []*models.Step{
				{
					ID:        uuid.New(),
					Type:      models.StepTypeCanvas,
					SortOrder: "a",
					CanvasContent: &models.StepCanvasContent{
						Type:        models.StepCanvasTypeHeader,
						HeadingText: new("Section"),
					},
				},
				{
					ID:        uuid.New(),
					Type:      models.StepTypeCanvas,
					SortOrder: "b",
					CanvasContent: &models.StepCanvasContent{
						Type:        models.StepCanvasTypeCallout,
						HeadingText: new("Note"),
						BodyText:    new("Remember this"),
					},
				},
				{
					ID:            uuid.New(),
					Type:          models.StepTypeInteraction,
					SortOrder:     "c",
					Action:        new(models.StepActionClick),
					ActionText:    new("Click here"),
					Notes:         new("Explained in the tooltip"),
					TargetElement: map[string]any{"click_x": 10, "click_y": 20, "viewport_width": 800, "viewport_height": 600},
					MediaAssets: []*models.MediaAsset{
						{StoragePath: "uploads/shot.png", MimeType: new("image/png")},
					},
				},
			},
			setup: func(m *tests.MockStorageService) {
				m.On("GetObject", mock.Anything, bucket, "uploads/shot.png").
					Return(io.NopCloser(bytes.NewReader(pngData)), nil).
					Once()
			},
			expectCall: true,
		},
		{
			name:  "code block with long lines and many lines",
			steps: []*models.Step{codeStep()},
		},
		{
			name:  "step with media downloads the image",
			steps: []*models.Step{mediaStep()},
			setup: func(m *tests.MockStorageService) {
				m.On("GetObject", mock.Anything, bucket, "uploads/shot.png").
					Return(io.NopCloser(bytes.NewReader(pngData)), nil).
					Once()
			},
			expectCall: true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			requireTypst(t)
			t.Parallel()

			// Arrange
			mockStorage := new(tests.MockStorageService)
			if tt.setup != nil {
				tt.setup(mockStorage)
			}

			// Act
			pdf, err := GeneratePDFWithTypst(ctx, testGuide(), tt.steps, mockStorage, bucket, tt.opts)

			// Assert
			require.NoError(t, err)
			require.NotEmpty(t, pdf)
			assert.True(t, bytes.HasPrefix(pdf, []byte("%PDF-")), "output should be a PDF document")

			if tt.expectCall {
				mockStorage.AssertExpectations(t)
			}
		})
	}
}

func TestGeneratePDFWithTypst_LongCodeBlockSpansPages(t *testing.T) {
	requireTypst(t)

	lines := make([]string, 0, 150)
	for i := range 150 {
		lines = append(lines, fmt.Sprintf(`fmt.Println("line %d")`, i))
	}

	step := &models.Step{
		ID:   uuid.New(),
		Type: models.StepTypeCanvas,
		CanvasContent: &models.StepCanvasContent{
			Type:     models.StepCanvasTypeCode,
			Language: new("go"),
			Code:     new(strings.Join(lines, "\n")),
			Caption:  new("main.go"),
		},
	}

	pdf, err := GeneratePDFWithTypst(context.Background(), testGuide(), []*models.Step{step}, new(tests.MockStorageService), "bucket", nil)

	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(pdfPagePattern.FindAll(pdf, -1)), 3, "long code block should continue across pages")
}

func TestGeneratePDFWithTypst_Pagination(t *testing.T) {
	requireTypst(t)

	bucket := "test-bucket"
	png16x9 := validPNGSize(t, 1600, 900)
	png4x3 := validPNGSize(t, 1200, 900)
	pngPortrait := validPNGSize(t, 900, 1600)

	interactionStep := func(sortOrder, path string, width, height int, withDims bool) *models.Step {
		media := &models.MediaAsset{StoragePath: path, MimeType: new("image/png")}
		if withDims {
			media.Width = new(width)
			media.Height = new(height)
		}
		return &models.Step{
			ID:            uuid.New(),
			Type:          models.StepTypeInteraction,
			SortOrder:     sortOrder,
			Action:        new(models.StepActionClick),
			ActionText:    new("Click the button"),
			TargetElement: map[string]any{"click_x": width / 2, "click_y": height / 2, "viewport_width": width, "viewport_height": height},
			MediaAssets:   []*models.MediaAsset{media},
		}
	}

	canvasStep := func(sortOrder string, canvasType models.StepCanvasType, heading, body string) *models.Step {
		return &models.Step{
			ID:        uuid.New(),
			Type:      models.StepTypeCanvas,
			SortOrder: sortOrder,
			CanvasContent: &models.StepCanvasContent{
				Type:        canvasType,
				HeadingText: new(heading),
				BodyText:    new(body),
			},
		}
	}

	fourSteps := func(width, height int) []*models.Step {
		steps := []*models.Step{
			interactionStep("a", "uploads/shot-0.png", width, height, true),
			interactionStep("b", "uploads/shot-1.png", width, height, true),
			interactionStep("c", "uploads/shot-2.png", width, height, true),
			interactionStep("d", "uploads/shot-3.png", width, height, true),
		}
		for i, marker := range []string{"Alpha step", "Bravo step", "Charlie step", "Delta step"} {
			steps[i].ActionText = new(marker)
		}
		return steps
	}

	longNotesStep := func() *models.Step {
		step := interactionStep("a", "uploads/shot-0.png", 1600, 900, true)
		step.Notes = new(strings.Repeat("This note explains the step in detail. ", 120))
		return step
	}

	longAlertStep := func() *models.Step {
		return canvasStep("a", models.StepCanvasTypeAlert, "Heads up", strings.Repeat("This warning needs attention. ", 160))
	}

	cases := []struct {
		name               string
		steps              func() []*models.Step
		media              map[string][]byte
		wantExact          int
		wantMin            int
		wantMarkersPerPage [][]string
	}{
		{
			name: "ticket scenario fits on one content page",
			steps: func() []*models.Step {
				return []*models.Step{
					canvasStep("a", models.StepCanvasTypeCallout, "Note", "Remember this."),
					interactionStep("b", "uploads/shot-0.png", 1600, 900, true),
					canvasStep("c", models.StepCanvasTypeTip, "Tip", "Use the shortcut."),
				}
			},
			media:     map[string][]byte{"uploads/shot-0.png": png16x9},
			wantExact: 2,
		},
		{
			name:               "two 16:9 screenshot steps per page",
			steps:              func() []*models.Step { return fourSteps(1600, 900) },
			media:              map[string][]byte{"uploads/shot-0.png": png16x9, "uploads/shot-1.png": png16x9, "uploads/shot-2.png": png16x9, "uploads/shot-3.png": png16x9},
			wantExact:          3,
			wantMarkersPerPage: [][]string{{"Alpha step", "Bravo step"}, {"Charlie step", "Delta step"}},
		},
		{
			name:               "two 4:3 screenshot steps per page at the cap",
			steps:              func() []*models.Step { return fourSteps(1200, 900) },
			media:              map[string][]byte{"uploads/shot-0.png": png4x3, "uploads/shot-1.png": png4x3, "uploads/shot-2.png": png4x3, "uploads/shot-3.png": png4x3},
			wantExact:          3,
			wantMarkersPerPage: [][]string{{"Alpha step", "Bravo step"}, {"Charlie step", "Delta step"}},
		},
		{
			name: "portrait screenshot fits one content page",
			steps: func() []*models.Step {
				return []*models.Step{interactionStep("a", "uploads/shot-0.png", 900, 1600, true)}
			},
			media:     map[string][]byte{"uploads/shot-0.png": pngPortrait},
			wantExact: 2,
		},
		{
			name: "missing media dimensions with a click target still compiles",
			steps: func() []*models.Step {
				return []*models.Step{interactionStep("a", "uploads/shot-0.png", 1600, 900, false)}
			},
			media:     map[string][]byte{"uploads/shot-0.png": png16x9},
			wantExact: 2,
		},
		{
			name: "two undimensioned portrait steps with click targets stay capped",
			steps: func() []*models.Step {
				steps := []*models.Step{
					interactionStep("a", "uploads/shot-0.png", 900, 1600, false),
					interactionStep("b", "uploads/shot-1.png", 900, 1600, false),
				}
				steps[0].ActionText = new("Alpha step")
				steps[1].ActionText = new("Bravo step")
				return steps
			},
			media:              map[string][]byte{"uploads/shot-0.png": pngPortrait, "uploads/shot-1.png": pngPortrait},
			wantExact:          2,
			wantMarkersPerPage: [][]string{{"Alpha step", "Bravo step"}},
		},
		{
			name: "stale landscape dimensions on a portrait file stay capped",
			steps: func() []*models.Step {
				steps := []*models.Step{
					interactionStep("a", "uploads/shot-0.png", 1600, 900, true),
					interactionStep("b", "uploads/shot-1.png", 1600, 900, true),
				}
				steps[0].ActionText = new("Alpha step")
				steps[1].ActionText = new("Bravo step")
				return steps
			},
			media:              map[string][]byte{"uploads/shot-0.png": pngPortrait, "uploads/shot-1.png": pngPortrait},
			wantExact:          2,
			wantMarkersPerPage: [][]string{{"Alpha step", "Bravo step"}},
		},
		{
			name: "eleven title-only navigation steps fit on one content page",
			steps: func() []*models.Step {
				markers := []string{"NavAlpha", "NavBravo", "NavCharlie", "NavDelta", "NavEcho", "NavFoxtrot", "NavGolf", "NavHotel", "NavIndia", "NavJuliett", "NavKilo"}
				steps := make([]*models.Step, 0, len(markers))
				for i, marker := range markers {
					steps = append(steps, &models.Step{
						ID:         uuid.New(),
						Type:       models.StepTypeInteraction,
						SortOrder:  fmt.Sprintf("%c", 'a'+i),
						Action:     new(models.StepActionNavigation),
						ActionText: new(marker),
					})
				}
				return steps
			},
			wantExact:          2,
			wantMarkersPerPage: [][]string{{"NavAlpha", "NavBravo", "NavCharlie", "NavDelta", "NavEcho", "NavFoxtrot", "NavGolf", "NavHotel", "NavIndia", "NavJuliett", "NavKilo"}},
		},
		{
			name:    "long notes span pages",
			steps:   func() []*models.Step { return []*models.Step{longNotesStep()} },
			media:   map[string][]byte{"uploads/shot-0.png": png16x9},
			wantMin: 3,
		},
		{
			name:    "long alert body spans pages",
			steps:   func() []*models.Step { return []*models.Step{longAlertStep()} },
			media:   map[string][]byte{},
			wantMin: 3,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockStorage := new(tests.MockStorageService)
			for path, data := range tt.media {
				mockStorage.On("GetObject", mock.Anything, bucket, path).
					Return(io.NopCloser(bytes.NewReader(data)), nil).
					Once()
			}

			pdf, err := GeneratePDFWithTypst(context.Background(), testGuide(), tt.steps(), mockStorage, bucket, nil)

			require.NoError(t, err)
			require.True(t, bytes.HasPrefix(pdf, []byte("%PDF-")), "output should be a PDF document")
			mockStorage.AssertExpectations(t)

			pages := len(pdfPagePattern.FindAll(pdf, -1))
			if tt.wantExact > 0 {
				assert.Equal(t, tt.wantExact, pages)
			} else {
				assert.GreaterOrEqual(t, pages, tt.wantMin)
			}

			if tt.wantMarkersPerPage != nil {
				textsByPage := pdfTextByPage(t, pdf)
				require.Len(t, textsByPage, len(tt.wantMarkersPerPage)+1, "title page plus one page per expected step group")

				for pageIdx, markers := range tt.wantMarkersPerPage {
					for _, marker := range markers {
						assert.Contains(t, textsByPage[pageIdx+1], marker)
					}
					for otherIdx, otherMarkers := range tt.wantMarkersPerPage {
						if otherIdx == pageIdx {
							continue
						}
						for _, other := range otherMarkers {
							assert.NotContains(t, textsByPage[pageIdx+1], other)
						}
					}
				}
			}
		})
	}
}

func TestGeneratePDFWithTypst_CleansUpTempDir(t *testing.T) {
	requireTypst(t)

	// Arrange
	tmpDir := t.TempDir()
	t.Setenv("TMPDIR", tmpDir)

	// Act
	_, err := GeneratePDFWithTypst(context.Background(), testGuide(), testSteps(), new(tests.MockStorageService), "bucket", nil)

	// Assert
	require.NoError(t, err)

	entries, readErr := os.ReadDir(tmpDir)
	require.NoError(t, readErr)
	assert.Empty(t, entries, "temp dir should be removed after generation")
}

func TestGeneratePDFWithTypst_MediaFailures(t *testing.T) {
	t.Parallel()

	bucket := "test-bucket"
	ctx := context.Background()

	steps := func() []*models.Step {
		return []*models.Step{
			{
				ID:          uuid.New(),
				Type:        models.StepTypeInteraction,
				Action:      new(models.StepActionClick),
				MediaAssets: []*models.MediaAsset{{StoragePath: "uploads/shot.png"}},
			},
		}
	}

	cases := []struct {
		name    string
		setup   func(*tests.MockStorageService)
		wantErr string
	}{
		{
			name: "download error",
			setup: func(m *tests.MockStorageService) {
				m.On("GetObject", mock.Anything, bucket, "uploads/shot.png").
					Return(io.NopCloser(bytes.NewReader(nil)), assert.AnError).
					Once()
			},
			wantErr: "download media",
		},
		{
			name: "empty download",
			setup: func(m *tests.MockStorageService) {
				m.On("GetObject", mock.Anything, bucket, "uploads/shot.png").
					Return(io.NopCloser(bytes.NewReader(nil)), nil).
					Once()
			},
			wantErr: "is empty",
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			mockStorage := new(tests.MockStorageService)
			tt.setup(mockStorage)

			// Act
			_, err := GeneratePDFWithTypst(ctx, testGuide(), steps(), mockStorage, bucket, nil)

			// Assert
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
			mockStorage.AssertExpectations(t)
		})
	}
}

func TestGeneratePDFWithTypst_TypstUnavailable(t *testing.T) {
	// t.Setenv cannot be combined with t.Parallel.
	t.Setenv("PATH", "")

	// Act
	_, err := GeneratePDFWithTypst(context.Background(), testGuide(), testSteps(), new(tests.MockStorageService), "bucket", nil)

	// Assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), "typst compile failed")
}
