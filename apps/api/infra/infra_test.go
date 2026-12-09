package infra

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/stretchr/testify/assert"
)

func TestS3ClientOptions(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name           string
		endpoint       string
		wantEndpoint   *string
		wantPathStyle  bool
		wantChecksum   aws.RequestChecksumCalculation
		wantValidation aws.ResponseChecksumValidation
	}{
		{
			name:           "custom endpoint uses path style and disables default checksums",
			endpoint:       "https://storage.example.com",
			wantEndpoint:   aws.String("https://storage.example.com"),
			wantPathStyle:  true,
			wantChecksum:   aws.RequestChecksumCalculationWhenRequired,
			wantValidation: aws.ResponseChecksumValidationWhenRequired,
		},
		{
			name: "no endpoint keeps AWS defaults",
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			opts := s3.Options{}

			// Act
			s3ClientOptions(tt.endpoint)(&opts)

			// Assert
			assert.Equal(t, tt.wantEndpoint, opts.BaseEndpoint)
			assert.Equal(t, tt.wantPathStyle, opts.UsePathStyle)
			assert.Equal(t, tt.wantChecksum, opts.RequestChecksumCalculation)
			assert.Equal(t, tt.wantValidation, opts.ResponseChecksumValidation)
		})
	}
}
