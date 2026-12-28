package ai

import "time"

type Config struct {
	BaseURL        string
	APIKey         string
	Model          string
	VisionOverride *bool
	RequestTimeout time.Duration
}
