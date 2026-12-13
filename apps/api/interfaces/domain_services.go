package interfaces

type DomainServices struct {
	GuidesService          GuidesService
	StepsService           StepsService
	StarredGuidesService   StarredGuidesService
	MediaAssetsService     MediaAssetsService
	RedactionsService      RedactionsService
	ExportService          ExportService
	UploadsService         UploadsService
	PurgeService           PurgeService
	OrphanedUploadsService OrphanedUploadsService
	ExportCleanupService   ExportCleanupService
	TeamsService           TeamsService
}
