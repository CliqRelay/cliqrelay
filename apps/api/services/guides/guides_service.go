package guides

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/services/lifecycle"
	"github.com/CliqRelay/cliqrelay/types"
)

type GuidesService struct {
	guidesRepo        interfaces.GuidesRepository
	starredGuidesRepo interfaces.StarredGuidesRepository
	stepsRepo         interfaces.StepsRepository
	redisClient       *redis.Client
	hooks             *interfaces.GuideHooks
	stepEvents        *lifecycle.StepEvents
}

func NewGuidesService(
	guidesRepo interfaces.GuidesRepository,
	starredGuidesRepo interfaces.StarredGuidesRepository,
	stepsRepo interfaces.StepsRepository,
	redisClient *redis.Client,
	hooks *interfaces.GuideHooks,
	stepHooks *interfaces.StepHooks,
) *GuidesService {
	if hooks == nil {
		hooks = &interfaces.GuideHooks{}
	}
	return &GuidesService{
		guidesRepo:        guidesRepo,
		starredGuidesRepo: starredGuidesRepo,
		stepsRepo:         stepsRepo,
		redisClient:       redisClient,
		hooks:             hooks,
		stepEvents:        lifecycle.NewStepEvents(stepHooks, guidesRepo, nil),
	}
}

func runGuideHooks(hooks []interfaces.GuideHook, ctx context.Context, actor *authulamodels.Actor, guide *models.Guide) error {
	for _, hook := range hooks {
		if err := hook(ctx, actor, guide); err != nil {
			return err
		}
	}
	return nil
}

func runCreateGuideHooks(hooks []interfaces.CreateGuideHook, ctx context.Context, actor *authulamodels.Actor, teamID string, req *types.CreateGuideRequest) error {
	for _, hook := range hooks {
		if err := hook(ctx, actor, teamID, req); err != nil {
			return err
		}
	}
	return nil
}

func runDeleteGuideHooks(hooks []interfaces.DeleteGuideHook, ctx context.Context, actor *authulamodels.Actor, guideID string) error {
	for _, hook := range hooks {
		if err := hook(ctx, actor, guideID); err != nil {
			return err
		}
	}
	return nil
}

func runBulkRestoreGuideHooks(hooks []interfaces.BulkRestoreGuideHook, ctx context.Context, actor *authulamodels.Actor, teamID string, guideIDs []string) error {
	for _, hook := range hooks {
		if err := hook(ctx, actor, teamID, guideIDs); err != nil {
			return err
		}
	}
	return nil
}

func emitGuideChanged(ctx context.Context, event events.HookEvent, hooks []interfaces.GuideChangedHook, actor *authulamodels.Actor, guide *models.Guide) {
	change := lifecycle.NewChangeContext(actor, guide.TeamID)
	snapshot := lifecycle.GuideSnapshot(guide)
	lifecycle.Dispatch(ctx, nil, event, hooks, func(ctx context.Context, hook interfaces.GuideChangedHook) error {
		return hook(ctx, change, snapshot)
	})
}

func emitGuideDeleted(ctx context.Context, event events.HookEvent, hooks []interfaces.GuideDeletedHook, actor *authulamodels.Actor, guide *models.Guide) {
	change := lifecycle.NewChangeContext(actor, guide.TeamID)
	deleted := types.GuideDeletedEvent{GuideID: guide.ID, TeamID: guide.TeamID}
	lifecycle.Dispatch(ctx, nil, event, hooks, func(ctx context.Context, hook interfaces.GuideDeletedHook) error {
		return hook(ctx, change, deleted)
	})
}

func emitGuidesDeleted(ctx context.Context, event events.HookEvent, hooks []interfaces.GuidesDeletedHook, change types.ChangeContext, guideIDs []uuid.UUID) {
	if len(guideIDs) == 0 {
		return
	}

	deleted := make([]types.GuideDeletedEvent, len(guideIDs))
	for index, guideID := range guideIDs {
		deleted[index] = types.GuideDeletedEvent{GuideID: guideID, TeamID: change.TeamID}
	}
	lifecycle.Dispatch(ctx, nil, event, hooks, func(ctx context.Context, hook interfaces.GuidesDeletedHook) error {
		return hook(ctx, change, deleted)
	})
}

func emitGuidesRestored(ctx context.Context, hooks []interfaces.GuidesRestoredHook, change types.ChangeContext, guides []*models.Guide) {
	if len(guides) == 0 {
		return
	}

	restored := make([]types.GuideSnapshot, len(guides))
	for index, guide := range guides {
		restored[index] = lifecycle.GuideSnapshot(guide)
	}
	lifecycle.Dispatch(ctx, nil, events.HookGuideBulkRestored, hooks, func(ctx context.Context, hook interfaces.GuidesRestoredHook) error {
		return hook(ctx, change, restored)
	})
}

func (s *GuidesService) Create(ctx context.Context, actor *authulamodels.Actor, teamID string, req *types.CreateGuideRequest) (*models.Guide, error) {
	parsedTeamID, err := uuid.Parse(teamID)
	if err != nil {
		return nil, constants.ErrTeamNotFound
	}

	if req.ClientGuideID != nil {
		existing, err := s.resolveClientGuide(ctx, actor, parsedTeamID, req)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return existing, nil
		}
	}

	var guideCreated *models.Guide
	err = s.guidesRepo.Tx(ctx, func(ctx context.Context, txRepo interfaces.GuidesRepository) error {
		if err := txRepo.LockOrganizationForUpdate(ctx, parsedTeamID); err != nil {
			return err
		}

		if err := runCreateGuideHooks(s.hooks.BeforeCreateHooks(), ctx, actor, teamID, req); err != nil {
			return err
		}

		guideCreated, err = txRepo.Create(ctx, &types.CreateGuideDTO{
			TeamID:        parsedTeamID,
			CreatorID:     new(actor.ID),
			Title:         req.Title,
			Description:   req.Description,
			ClientGuideID: req.ClientGuideID,
			Metadata:      req.Metadata,
		})
		return err
	})
	if err != nil {
		if req.ClientGuideID != nil && errors.Is(err, constants.ErrDuplicateClientID) {
			return s.resolveClientGuideAfterRace(ctx, actor, parsedTeamID, req)
		}
		return nil, err
	}

	emitGuideChanged(ctx, events.HookGuideCreated, s.hooks.AfterCreateHooks(), actor, guideCreated)

	return guideCreated, nil
}

func (s *GuidesService) resolveClientGuideAfterRace(ctx context.Context, actor *authulamodels.Actor, teamID uuid.UUID, req *types.CreateGuideRequest) (*models.Guide, error) {
	existing, err := s.resolveClientGuide(ctx, actor, teamID, req)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, fmt.Errorf("%w: guide was created concurrently but could not be read back", constants.ErrClientIDConflict)
	}

	return existing, nil
}

// resolveClientGuide returns the guide already created for the request's client id,
// or nil when the client id has not been used yet.
func (s *GuidesService) resolveClientGuide(ctx context.Context, actor *authulamodels.Actor, teamID uuid.UUID, req *types.CreateGuideRequest) (*models.Guide, error) {
	existing, err := s.guidesRepo.GetByClientID(ctx, *req.ClientGuideID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}
	if existing.DeletedAt != nil {
		return nil, fmt.Errorf("%w: %w", constants.ErrClientIDConflict, constants.ErrGuideDeleted)
	}
	if existing.CreatorID == nil || *existing.CreatorID != actor.ID {
		return nil, fmt.Errorf("%w: client guide id belongs to another user", constants.ErrClientIDConflict)
	}
	if !sameGuideCreatePayload(existing, teamID, req) {
		return nil, fmt.Errorf("%w: payload does not match the original create request", constants.ErrClientIDConflict)
	}

	return existing, nil
}

func sameGuideCreatePayload(guide *models.Guide, teamID uuid.UUID, req *types.CreateGuideRequest) bool {
	return guide.TeamID == teamID &&
		guide.Title == req.Title &&
		reflect.DeepEqual(guide.Description, req.Description) &&
		reflect.DeepEqual(guide.Metadata, req.Metadata)
}

func (s *GuidesService) CreateDemoGuide(ctx context.Context, actor *authulamodels.Actor, teamID string) (string, error) {
	parsedTeamID, err := uuid.Parse(teamID)
	if err != nil {
		return "", constants.ErrTeamNotFound
	}

	demoRequest := &types.CreateGuideRequest{
		TeamID:      parsedTeamID,
		Title:       "Getting Started with CliqRelay",
		Description: new("A sample guide to show you how CliqRelay works"),
	}

	var guide *models.Guide
	err = s.guidesRepo.Tx(ctx, func(ctx context.Context, txRepo interfaces.GuidesRepository) error {
		if err := txRepo.LockOrganizationForUpdate(ctx, parsedTeamID); err != nil {
			return err
		}

		if err := runCreateGuideHooks(s.hooks.BeforeCreateHooks(), ctx, actor, teamID, demoRequest); err != nil {
			return err
		}

		guide, err = txRepo.Create(ctx, &types.CreateGuideDTO{
			TeamID:      parsedTeamID,
			CreatorID:   new(actor.ID),
			Title:       demoRequest.Title,
			Description: demoRequest.Description,
		})
		return err
	})
	if err != nil {
		return "", err
	}

	emitGuideChanged(ctx, events.HookGuideCreated, s.hooks.AfterCreateHooks(), actor, guide)

	guideID := guide.ID.String()
	clickAction := models.StepActionClick

	demoSteps := []*types.CreateStepDTO{
		{
			GuideID:       guide.ID,
			Type:          models.StepTypeCanvas,
			CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeHeader, HeadingText: new("Overview of CliqRelay"), BodyText: new("You can use this step to provide an overview or introduction to your guide.")},
		},
		{
			GuideID:    guide.ID,
			Type:       models.StepTypeInteraction,
			Action:     &clickAction,
			ActionText: new("Click \"Some Button\""),
			Notes:      new("This step demonstrates a click step which will be accompanied by a screenshot of the action."),
		},
		{
			GuideID:       guide.ID,
			Type:          models.StepTypeCanvas,
			CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeTip, HeadingText: new("This is a note"), BodyText: new("You can use this step to provide additional information or tips related to the guide.")},
		},
		{
			GuideID:       guide.ID,
			Type:          models.StepTypeCanvas,
			CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeCallout, HeadingText: new("Callout"), BodyText: new("This is a callout step, which can be used to draw attention to important information or warnings.")},
		},
		{
			GuideID:       guide.ID,
			Type:          models.StepTypeCanvas,
			CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeAlert, HeadingText: new("Alert"), BodyText: new("This is an alert step, which can be used to highlight critical information or errors that users should be aware of.")},
		},
	}

	for _, stepDTO := range demoSteps {
		step, err := s.stepsRepo.Create(ctx, stepDTO)
		if err != nil {
			return "", err
		}
		s.stepEvents.Created(ctx, actor, guide.ID, step)
	}

	if err := s.recalculateDuration(ctx, guideID); err != nil {
		return "", err
	}

	return guideID, nil
}

func (s *GuidesService) GetAll(ctx context.Context, teamID string, status *string, viewerUserID *string, excludeArchived bool, page, limit int, sortBy, sortDir string) ([]*models.Guide, int, error) {
	filter := &types.GuideFilter{}

	parsedTeamID, err := uuid.Parse(teamID)
	if err != nil {
		return nil, 0, constants.ErrTeamNotFound
	}
	filter.TeamID = &parsedTeamID
	filter.ViewerUserID = viewerUserID
	if viewerUserID != nil {
		filter.AccessibleOnly = true
	}
	filter.ExcludeArchived = excludeArchived

	if status != nil {
		if !slices.Contains([]string{
			models.StatusDraft.ToString(),
			models.StatusPublished.ToString(),
			models.StatusArchived.ToString(),
			models.StatusDeleted.ToString(),
		}, *status) {
			return nil, 0, fmt.Errorf("invalid status: %s", *status)
		}
		statusVal := models.GuideStatus(*status)
		filter.Status = &statusVal

		if statusVal == models.StatusPublished {
			filter.PublishedOnly = true
		}

		if statusVal == models.StatusArchived {
			filter.ArchivedOnly = true
		}
	}

	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}
	filter.Offset = (page - 1) * limit
	filter.Limit = limit

	if sortBy != "" {
		switch sortBy {
		case string(types.GuideSortCreatedAt):
			filter.SortBy = types.GuideSortCreatedAt
		case string(types.GuideSortUpdatedAt):
			filter.SortBy = types.GuideSortUpdatedAt
		default:
			return nil, 0, fmt.Errorf("invalid sort_by: %s (must be created_at or updated_at)", sortBy)
		}
		filter.SortDesc = sortDir != "asc"
	}

	return s.guidesRepo.GetAll(ctx, filter)
}

func (s *GuidesService) GetByID(ctx context.Context, guideID string) (*models.Guide, error) {
	if strings.TrimSpace(guideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	guide, err := s.guidesRepo.GetByID(ctx, guideID)
	if err != nil {
		return nil, err
	}

	if guide == nil || guide.Status == models.StatusDeleted {
		return nil, constants.ErrGuideNotFound
	}

	return guide, nil
}

func (s *GuidesService) GetByIDUnfiltered(ctx context.Context, guideID string) (*models.Guide, error) {
	if strings.TrimSpace(guideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	guide, err := s.guidesRepo.GetByID(ctx, guideID)
	if err != nil {
		return nil, err
	}

	if guide == nil {
		return nil, constants.ErrGuideNotFound
	}

	return guide, nil
}

func (s *GuidesService) Update(ctx context.Context, actor *authulamodels.Actor, guideID string, req *types.UpdateGuideRequest) (*models.Guide, error) {
	if strings.TrimSpace(guideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	parsedID, err := uuid.Parse(guideID)
	if err != nil {
		return nil, constants.ErrInvalidGuideID
	}

	existing, err := s.guidesRepo.GetByID(ctx, guideID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, constants.ErrGuideNotFound
	}

	if err := runGuideHooks(s.hooks.BeforeUpdateHooks(), ctx, actor, existing); err != nil {
		return nil, err
	}

	updated, err := s.guidesRepo.Update(ctx, &types.UpdateGuideDTO{
		ID:          parsedID,
		TeamID:      existing.TeamID,
		Title:       req.Title,
		Description: req.Description,
		Visibility:  req.Visibility,
		Metadata:    req.Metadata,
	})
	if err != nil {
		return nil, err
	}

	if updated != nil && req.HasChanges() {
		emitGuideChanged(ctx, events.HookGuideUpdated, s.hooks.AfterUpdateHooks(), actor, updated)
	}

	return updated, nil
}

func (s *GuidesService) Delete(ctx context.Context, actor *authulamodels.Actor, guideID string) (*models.Guide, error) {
	if strings.TrimSpace(guideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	existing, err := s.guidesRepo.GetByID(ctx, guideID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, constants.ErrGuideNotFound
	}

	if err := runDeleteGuideHooks(s.hooks.BeforeDeleteHooks(), ctx, actor, guideID); err != nil {
		return nil, err
	}

	deleted, err := s.guidesRepo.Delete(ctx, guideID)
	if err != nil {
		return nil, err
	}

	if deleted == nil {
		return nil, constants.ErrGuideNotFound
	}

	emitGuideDeleted(ctx, events.HookGuideDeleted, s.hooks.AfterDeleteHooks(), actor, deleted)

	return deleted, nil
}

func (s *GuidesService) recalculateDuration(ctx context.Context, guideID string) error {
	if s.stepsRepo != nil {
		steps, err := s.stepsRepo.GetByGuideID(ctx, guideID)
		if err != nil {
			return err
		}

		duration := models.CalculateSyntheticDuration(steps)
		_, err = s.guidesRepo.UpdateDuration(ctx, guideID, duration)
		return err
	}
	return nil
}

func (s *GuidesService) Publish(ctx context.Context, actor *authulamodels.Actor, guideID string) (*models.Guide, error) {
	if strings.TrimSpace(guideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	guide, err := s.guidesRepo.GetByID(ctx, guideID)
	if err != nil {
		return nil, err
	}
	if guide == nil {
		return nil, constants.ErrGuideNotFound
	}

	if guide.Status != models.StatusDraft {
		return nil, fmt.Errorf("only guides in draft status can be published")
	}

	if err := runGuideHooks(s.hooks.BeforePublishHooks(), ctx, actor, guide); err != nil {
		return nil, err
	}

	if err := s.recalculateDuration(ctx, guideID); err != nil {
		return nil, err
	}

	published, err := s.guidesRepo.Publish(ctx, guideID)
	if err != nil {
		return nil, err
	}

	if published == nil {
		return nil, constants.ErrGuideNotFound
	}

	emitGuideChanged(ctx, events.HookGuidePublished, s.hooks.AfterPublishHooks(), actor, published)

	return published, nil
}

func (s *GuidesService) Unpublish(ctx context.Context, actor *authulamodels.Actor, guideID string) (*models.Guide, error) {
	if strings.TrimSpace(guideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	guide, err := s.guidesRepo.GetByID(ctx, guideID)
	if err != nil {
		return nil, err
	}
	if guide == nil {
		return nil, constants.ErrGuideNotFound
	}

	if guide.Status != models.StatusPublished {
		return nil, fmt.Errorf("only guides in published status can be unpublished")
	}

	if err := runGuideHooks(s.hooks.BeforeUnpublishHooks(), ctx, actor, guide); err != nil {
		return nil, err
	}

	unpublished, err := s.guidesRepo.Unpublish(ctx, guideID)
	if err != nil {
		return nil, err
	}

	if unpublished == nil {
		return nil, constants.ErrGuideNotFound
	}

	emitGuideChanged(ctx, events.HookGuideUnpublished, s.hooks.AfterUnpublishHooks(), actor, unpublished)

	return unpublished, nil
}

func (s *GuidesService) Archive(ctx context.Context, actor *authulamodels.Actor, guideID string) (*models.Guide, error) {
	if strings.TrimSpace(guideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	guide, err := s.guidesRepo.GetByID(ctx, guideID)
	if err != nil {
		return nil, err
	}
	if guide == nil {
		return nil, constants.ErrGuideNotFound
	}

	if guide.Status != models.StatusDraft && guide.Status != models.StatusPublished {
		return nil, fmt.Errorf("only guides in draft or published status can be archived")
	}

	if err := runGuideHooks(s.hooks.BeforeArchiveHooks(), ctx, actor, guide); err != nil {
		return nil, err
	}

	archived, err := s.guidesRepo.Archive(ctx, guideID)
	if err != nil {
		return nil, err
	}

	if archived == nil {
		return nil, constants.ErrGuideNotFound
	}

	emitGuideChanged(ctx, events.HookGuideArchived, s.hooks.AfterArchiveHooks(), actor, archived)

	return archived, nil
}

func (s *GuidesService) Unarchive(ctx context.Context, actor *authulamodels.Actor, guideID string) (*models.Guide, error) {
	if strings.TrimSpace(guideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	guide, err := s.guidesRepo.GetByID(ctx, guideID)
	if err != nil {
		return nil, err
	}
	if guide == nil {
		return nil, constants.ErrGuideNotFound
	}

	if guide.Status != models.StatusArchived {
		return nil, fmt.Errorf("only guides in archived status can be unarchived")
	}

	if err := runGuideHooks(s.hooks.BeforeUnarchiveHooks(), ctx, actor, guide); err != nil {
		return nil, err
	}

	unarchived, err := s.guidesRepo.Unarchive(ctx, guideID)
	if err != nil {
		return nil, err
	}

	if unarchived == nil {
		return nil, constants.ErrGuideNotFound
	}

	emitGuideChanged(ctx, events.HookGuideUnarchived, s.hooks.AfterUnarchiveHooks(), actor, unarchived)

	return unarchived, nil
}

func (s *GuidesService) Restore(ctx context.Context, actor *authulamodels.Actor, guideID string) (*models.Guide, error) {
	if strings.TrimSpace(guideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	var restored *models.Guide
	err := s.guidesRepo.Tx(ctx, func(ctx context.Context, txRepo interfaces.GuidesRepository) error {
		existing, err := txRepo.GetByID(ctx, guideID)
		if err != nil {
			return err
		}
		if existing == nil {
			return constants.ErrGuideNotFound
		}

		if err := txRepo.LockOrganizationForUpdate(ctx, existing.TeamID); err != nil {
			return err
		}

		existing, err = txRepo.GetByID(ctx, guideID)
		if err != nil {
			return err
		}
		if existing == nil {
			return constants.ErrGuideNotFound
		}

		if err := runGuideHooks(s.hooks.BeforeRestoreHooks(), ctx, actor, existing); err != nil {
			return err
		}

		restored, err = txRepo.Restore(ctx, guideID)
		if err != nil {
			return err
		}
		if restored == nil {
			return constants.ErrGuideNotFound
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	emitGuideChanged(ctx, events.HookGuideRestored, s.hooks.AfterRestoreHooks(), actor, restored)

	return restored, nil
}

func (s *GuidesService) GetCount(ctx context.Context, teamID string, viewerUserID *string) (int, error) {
	filter := &types.GuideFilter{}

	parsedTeamID, err := uuid.Parse(teamID)
	if err != nil {
		return 0, constants.ErrTeamNotFound
	}
	filter.TeamID = &parsedTeamID
	filter.ViewerUserID = viewerUserID
	if viewerUserID != nil {
		filter.AccessibleOnly = true
	}

	count, err := s.guidesRepo.GetCount(ctx, filter)
	if err != nil {
		return 0, err
	}

	return count, nil
}

func (s *GuidesService) GetOrgCount(ctx context.Context, orgID string, viewerUserID *string) (int, error) {
	filter := &types.GuideFilter{}

	parsedOrgID, err := uuid.Parse(orgID)
	if err != nil {
		return 0, constants.ErrOrganizationNotFound
	}
	filter.OrganizationID = &parsedOrgID
	filter.ViewerUserID = viewerUserID
	if viewerUserID != nil {
		filter.AccessibleOnly = true
	}

	count, err := s.guidesRepo.GetCount(ctx, filter)
	if err != nil {
		return 0, err
	}

	return count, nil
}

func (s *GuidesService) PermanentlyDelete(ctx context.Context, actor *authulamodels.Actor, guideID string) (*models.Guide, error) {
	if strings.TrimSpace(guideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	existing, err := s.guidesRepo.GetByID(ctx, guideID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, constants.ErrGuideNotFound
	}

	deleted, newlyMarked, err := s.guidesRepo.PermanentlyDelete(ctx, guideID)
	if err != nil {
		return nil, err
	}

	if deleted == nil {
		return nil, constants.ErrGuideNotFound
	}

	if err := s.publishPurgeEvent(ctx, guideID); err != nil {
		slog.Error("failed to publish purge event", "guide_id", guideID, "err", err)
	}

	if newlyMarked {
		emitGuideDeleted(ctx, events.HookGuidePermanentlyDeleted, s.hooks.AfterPermanentDeleteHooks(), actor, deleted)
	}

	return deleted, nil
}

func (s *GuidesService) BulkDelete(ctx context.Context, guideIDs []string, teamID string, actorID string, isAdmin bool) (int64, error) {
	if len(guideIDs) == 0 {
		return 0, constants.ErrInvalidGuideID
	}

	if len(guideIDs) > 100 {
		return 0, fmt.Errorf("cannot delete more than 100 guides at once")
	}

	parsedTeamID, err := uuid.Parse(teamID)
	if err != nil {
		return 0, constants.ErrTeamNotFound
	}

	parsedIDs := make([]uuid.UUID, len(guideIDs))
	for i, id := range guideIDs {
		parsedIDs[i], err = uuid.Parse(id)
		if err != nil {
			return 0, constants.ErrInvalidGuideID
		}
	}

	deletedIDs, err := s.guidesRepo.BulkDelete(ctx, parsedIDs, parsedTeamID, actorID, isAdmin)
	if err != nil {
		return 0, err
	}

	change := types.ChangeContext{ActorID: actorID, TeamID: parsedTeamID}
	emitGuidesDeleted(ctx, events.HookGuideBulkDeleted, s.hooks.AfterBulkDeleteHooks(), change, deletedIDs)

	return int64(len(deletedIDs)), nil
}

func (s *GuidesService) BulkRestore(ctx context.Context, guideIDs []string, teamID string, actor *authulamodels.Actor, isAdmin bool) (int64, error) {
	if len(guideIDs) == 0 {
		return 0, constants.ErrInvalidGuideID
	}

	if len(guideIDs) > 100 {
		return 0, fmt.Errorf("cannot restore more than 100 guides at once")
	}

	parsedTeamID, err := uuid.Parse(teamID)
	if err != nil {
		return 0, constants.ErrTeamNotFound
	}

	parsedIDs := make([]uuid.UUID, len(guideIDs))
	for i, id := range guideIDs {
		parsedIDs[i], err = uuid.Parse(id)
		if err != nil {
			return 0, constants.ErrInvalidGuideID
		}
	}

	var restored []*models.Guide
	err = s.guidesRepo.Tx(ctx, func(ctx context.Context, txRepo interfaces.GuidesRepository) error {
		if err := txRepo.LockOrganizationForUpdate(ctx, parsedTeamID); err != nil {
			return err
		}

		if err := runBulkRestoreGuideHooks(s.hooks.BeforeBulkRestoreHooks(), ctx, actor, teamID, guideIDs); err != nil {
			return err
		}

		restored, err = txRepo.BulkRestore(ctx, parsedIDs, parsedTeamID, actor.ID, isAdmin)
		return err
	})
	if err != nil {
		return 0, err
	}

	emitGuidesRestored(ctx, s.hooks.AfterBulkRestoreHooks(), lifecycle.NewChangeContext(actor, parsedTeamID), restored)

	return int64(len(restored)), nil
}

func (s *GuidesService) BulkPermanentlyDelete(ctx context.Context, guideIDs []string, teamID string, actorID string, isAdmin bool) (int64, error) {
	if len(guideIDs) == 0 {
		return 0, constants.ErrInvalidGuideID
	}

	if len(guideIDs) > 100 {
		return 0, fmt.Errorf("cannot permanently delete more than 100 guides at once")
	}

	parsedTeamID, err := uuid.Parse(teamID)
	if err != nil {
		return 0, constants.ErrTeamNotFound
	}

	parsedIDs := make([]uuid.UUID, len(guideIDs))
	for i, id := range guideIDs {
		parsedIDs[i], err = uuid.Parse(id)
		if err != nil {
			return 0, constants.ErrInvalidGuideID
		}
	}

	purgedIDs, err := s.guidesRepo.BulkPermanentlyDelete(ctx, parsedIDs, parsedTeamID, actorID, isAdmin)
	if err != nil {
		return 0, err
	}

	// Read after marking, to also queue guides that a retry or an overlapping request finds already marked.
	queuedIDs, err := s.guidesRepo.GetMarkedForPurge(ctx, parsedIDs, parsedTeamID, actorID, isAdmin)
	if err != nil {
		slog.Error("failed to read guides marked for purge", "err", err)
		queuedIDs = purgedIDs
	}

	for _, queuedID := range queuedIDs {
		guideID := queuedID.String()
		if pubErr := s.publishPurgeEvent(ctx, guideID); pubErr != nil {
			slog.Error("failed to publish purge event", "guide_id", guideID, "err", pubErr)
		}
	}

	change := types.ChangeContext{ActorID: actorID, TeamID: parsedTeamID}
	emitGuidesDeleted(ctx, events.HookGuideBulkPermanentlyDeleted, s.hooks.AfterBulkPermanentDeleteHooks(), change, purgedIDs)

	return int64(len(purgedIDs)), nil
}

func (s *GuidesService) publishPurgeEvent(ctx context.Context, guideID string) error {
	return events.Publish(ctx, s.redisClient, events.TopicGuides, events.EventTypeGuidePurge, &events.GuidePurgePayload{
		GuideID: guideID,
	})
}

func (s *GuidesService) RecalculateDuration(ctx context.Context, guideID string) (*models.Guide, error) {
	if strings.TrimSpace(guideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	guide, err := s.guidesRepo.GetByID(ctx, guideID)
	if err != nil {
		return nil, err
	}
	if guide == nil {
		return nil, constants.ErrGuideNotFound
	}

	if err := s.recalculateDuration(ctx, guideID); err != nil {
		return nil, err
	}

	updated, err := s.guidesRepo.GetByID(ctx, guideID)
	if err != nil {
		return nil, err
	}

	return updated, nil
}
