package bootstrap

import (
	"errors"

	"github.com/uptrace/bun"

	"github.com/CliqRelay/cliqrelay/interfaces"
	bunGuideExports "github.com/CliqRelay/cliqrelay/repositories/guide_exports"
	bunGuides "github.com/CliqRelay/cliqrelay/repositories/guides"
	bunMediaAssets "github.com/CliqRelay/cliqrelay/repositories/media_assets"
	bunStarredGuides "github.com/CliqRelay/cliqrelay/repositories/starred_guides"
	bunSteps "github.com/CliqRelay/cliqrelay/repositories/steps"
	bunTeams "github.com/CliqRelay/cliqrelay/repositories/teams"
)

func buildRepositories(o *options) (*interfaces.Repositories, error) {
	db, err := o.dbOrAuthulaDB()
	if err != nil {
		return nil, err
	}
	switch db.(type) {
	case bun.Tx, *bun.Tx:
		return nil, errors.New("bootstrap: the database cannot be an open transaction, because after hooks and cleanup events would run before it commits")
	}

	repos := &interfaces.Repositories{
		Guides:        o.guidesRepo,
		Steps:         o.stepsRepo,
		MediaAssets:   o.mediaAssetsRepo,
		StarredGuides: o.starredGuidesRepo,
		GuideExports:  o.guideExportsRepo,
		Teams:         o.teamsRepo,
	}

	if repos.Guides == nil {
		repos.Guides = bunGuides.NewBunGuidesRepository(db)
	}
	if repos.Steps == nil {
		repos.Steps = bunSteps.NewBunStepsRepository(db)
	}
	if repos.MediaAssets == nil {
		repos.MediaAssets = bunMediaAssets.NewBunMediaAssetsRepository(db)
	}
	if repos.StarredGuides == nil {
		repos.StarredGuides = bunStarredGuides.NewBunStarredGuidesRepository(db)
	}
	if repos.GuideExports == nil {
		repos.GuideExports = bunGuideExports.NewBunGuideExportsRepository(db)
	}
	if repos.Teams == nil {
		repos.Teams = bunTeams.NewBunTeamsRepository(db)
	}

	return repos, nil
}
