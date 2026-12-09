package interfaces

type DomainUseCases struct {
	GuidesUseCase        GuidesUseCase
	StepsUseCase         StepsUseCase
	MediaAssetsUseCase   MediaAssetsUseCase
	RedactionsUseCase    RedactionsUseCase
	UploadsUseCase       UploadsUseCase
	OrganizationsUseCase OrganizationsUseCase
	TeamsUseCase         TeamsUseCase
}
