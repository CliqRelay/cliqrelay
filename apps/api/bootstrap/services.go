package bootstrap

import (
	"time"

	"github.com/CliqRelay/cliqrelay/ai"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/services/export"
	exportcleanupservice "github.com/CliqRelay/cliqrelay/services/export_cleanup"
	guidesservice "github.com/CliqRelay/cliqrelay/services/guides"
	mediaassetsservice "github.com/CliqRelay/cliqrelay/services/media_assets"
	orphaneduploadsservice "github.com/CliqRelay/cliqrelay/services/orphaned_uploads"
	"github.com/CliqRelay/cliqrelay/services/presign"
	"github.com/CliqRelay/cliqrelay/services/purge"
	redactionsservice "github.com/CliqRelay/cliqrelay/services/redactions"
	starredguidesservice "github.com/CliqRelay/cliqrelay/services/starred_guides"
	stepsservice "github.com/CliqRelay/cliqrelay/services/steps"
	"github.com/CliqRelay/cliqrelay/services/storage"
	teamsservice "github.com/CliqRelay/cliqrelay/services/teams"
	uploadsservice "github.com/CliqRelay/cliqrelay/services/uploads"
)

type builtServices struct {
	Storage  interfaces.StorageService
	Presign  interfaces.PresignService
	Domain   *interfaces.DomainServices
	AIEngine *ai.Engine
}

func buildServices(o *options, repos *interfaces.Repositories) *builtServices {
	storageService := storage.NewS3StorageService(o.infraCfg.S3Client)
	presignService := presign.NewAWSPresignService(o.infraCfg.S3Client, 24*time.Hour)

	aiEngine, stepSummarizer := buildAIEngine(o.envConfig, o.infraCfg.Logger)

	guidesService := guidesservice.NewGuidesService(repos.Guides, repos.StarredGuides, repos.Steps, o.infraCfg.RedisClient, o.guideHooks)
	starredService := starredguidesservice.NewStarredGuidesService(repos.StarredGuides, repos.Guides)
	stepsService := stepsservice.NewStepsService(o.infraCfg.RedisClient, repos.Steps, repos.Guides, presignService, storageService, repos.MediaAssets, o.infraCfg.S3Bucket, o.infraCfg.Logger, o.stepHooks, o.mediaHooks, stepSummarizer)
	mediaAssetsService := mediaassetsservice.NewMediaAssetsService(repos.MediaAssets, repos.Steps, repos.Guides, o.infraCfg.RedisClient, o.infraCfg.Logger, o.mediaHooks)
	redactionsService := redactionsservice.NewRedactionsService(repos.MediaAssets, repos.Steps, repos.Guides, storageService, presignService, o.infraCfg.S3Bucket, o.infraCfg.Logger, o.mediaHooks)
	exportService := resolveExportService(o, repos, storageService, presignService)
	uploadsService := uploadsservice.NewUploadsService(repos.Guides, repos.Steps, repos.MediaAssets, presignService, o.infraCfg.RedisClient, o.infraCfg.Logger, o.infraCfg.S3Bucket, o.mediaHooks)
	teamsService := teamsservice.NewTeamsService(repos.Teams)
	purgeService := purge.NewPurgeService(repos.Guides, storageService, o.infraCfg.S3Bucket)
	orphanedUploadsService := orphaneduploadsservice.NewOrphanedUploadsService(repos.MediaAssets, storageService, o.infraCfg.S3Bucket)
	exportCleanupService := exportcleanupservice.NewExportCleanupService(storageService, repos.GuideExports, o.infraCfg.S3Bucket)

	return &builtServices{
		Storage:  storageService,
		Presign:  presignService,
		AIEngine: aiEngine,
		Domain: &interfaces.DomainServices{
			GuidesService:          guidesService,
			StepsService:           stepsService,
			StarredGuidesService:   starredService,
			MediaAssetsService:     mediaAssetsService,
			RedactionsService:      redactionsService,
			ExportService:          exportService,
			UploadsService:         uploadsService,
			PurgeService:           purgeService,
			OrphanedUploadsService: orphanedUploadsService,
			ExportCleanupService:   exportCleanupService,
			TeamsService:           teamsService,
		},
	}
}

func resolveExportService(
	o *options,
	repos *interfaces.Repositories,
	storage interfaces.StorageService,
	presign interfaces.PresignService,
) interfaces.ExportService {
	if o.exportService != nil {
		return o.exportService
	}
	return export.NewExportService(
		repos.GuideExports, repos.Guides, repos.Steps,
		storage, presign, o.infraCfg.RedisClient, o.infraCfg.S3Bucket, o.guideExportHooks,
	)
}
