package bootstrap

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/infra"
	"github.com/CliqRelay/cliqrelay/tests"
)

func TestNewWorker_ConsumesEveryStream(t *testing.T) {
	t.Parallel()

	// GIVEN
	redisClient := tests.NewTestRedisClient(t)
	sqlDB, err := sql.Open("postgres", "postgres://localhost/unused")
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	worker, err := NewWorker(
		WithInfra(&infra.Infrastructure{S3Client: s3.New(s3.Options{Region: "local"}), RedisClient: redisClient}),
		WithDB(bun.NewDB(sqlDB, pgdialect.New())),
		WithCron(false),
	)
	require.NoError(t, err)
	t.Cleanup(worker.Shutdown)

	// WHEN
	worker.Start(context.Background())

	// THEN
	for _, stream := range []string{events.TopicMediaAssets, events.TopicMediaCopies, events.TopicGuides, events.TopicGuideExports} {
		assert.Eventually(t, func() bool {
			groups, err := redisClient.XInfoGroups(context.Background(), stream).Result()
			return err == nil && len(groups) == 1
		}, 2*time.Second, 10*time.Millisecond, stream)
	}
}
