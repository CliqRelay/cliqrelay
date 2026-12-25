package tests

import (
	"context"

	authulamodels "github.com/Authula/authula/models"
	"github.com/stretchr/testify/mock"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type MockGuidesService struct {
	mock.Mock
}

func (m *MockGuidesService) Create(ctx context.Context, actor *authulamodels.Actor, teamID string, req *types.CreateGuideRequest) (*models.Guide, error) {
	args := m.Called(ctx, actor, teamID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Guide), args.Error(1)
}

func (m *MockGuidesService) CreateDemoGuide(ctx context.Context, actor *authulamodels.Actor, teamID string) (string, error) {
	args := m.Called(ctx, actor, teamID)
	return args.String(0), args.Error(1)
}

func (m *MockGuidesService) GetAll(ctx context.Context, teamID string, status *string, viewerUserID *string, excludeArchived bool, page, limit int, sortBy, sortDir string) ([]*models.Guide, int, error) {
	args := m.Called(ctx, teamID, status, viewerUserID, excludeArchived, page, limit, sortBy, sortDir)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*models.Guide), args.Int(1), args.Error(2)
}

func (m *MockGuidesService) GetByID(ctx context.Context, guideID string) (*models.Guide, error) {
	args := m.Called(ctx, guideID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Guide), args.Error(1)
}

func (m *MockGuidesService) GetByIDUnfiltered(ctx context.Context, guideID string) (*models.Guide, error) {
	args := m.Called(ctx, guideID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Guide), args.Error(1)
}

func (m *MockGuidesService) Update(ctx context.Context, actor *authulamodels.Actor, guideID string, req *types.UpdateGuideRequest) (*models.Guide, error) {
	args := m.Called(ctx, actor, guideID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Guide), args.Error(1)
}

func (m *MockGuidesService) Delete(ctx context.Context, actor *authulamodels.Actor, guideID string) (*models.Guide, error) {
	args := m.Called(ctx, actor, guideID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Guide), args.Error(1)
}

func (m *MockGuidesService) Publish(ctx context.Context, actor *authulamodels.Actor, guideID string) (*models.Guide, error) {
	args := m.Called(ctx, actor, guideID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Guide), args.Error(1)
}

func (m *MockGuidesService) Unpublish(ctx context.Context, actor *authulamodels.Actor, guideID string) (*models.Guide, error) {
	args := m.Called(ctx, actor, guideID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Guide), args.Error(1)
}

func (m *MockGuidesService) Archive(ctx context.Context, actor *authulamodels.Actor, guideID string) (*models.Guide, error) {
	args := m.Called(ctx, actor, guideID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Guide), args.Error(1)
}

func (m *MockGuidesService) Unarchive(ctx context.Context, actor *authulamodels.Actor, guideID string) (*models.Guide, error) {
	args := m.Called(ctx, actor, guideID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Guide), args.Error(1)
}

func (m *MockGuidesService) Restore(ctx context.Context, actor *authulamodels.Actor, guideID string) (*models.Guide, error) {
	args := m.Called(ctx, actor, guideID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Guide), args.Error(1)
}

func (m *MockGuidesService) GetCount(ctx context.Context, teamID string, viewerUserID *string) (int, error) {
	args := m.Called(ctx, teamID, viewerUserID)
	if args.Get(0) == nil {
		return 0, args.Error(1)
	}
	return args.Get(0).(int), args.Error(1)
}

func (m *MockGuidesService) GetOrgCount(ctx context.Context, orgID string, viewerUserID *string) (int, error) {
	args := m.Called(ctx, orgID, viewerUserID)
	if args.Get(0) == nil {
		return 0, args.Error(1)
	}
	return args.Get(0).(int), args.Error(1)
}

func (m *MockGuidesService) PermanentlyDelete(ctx context.Context, actor *authulamodels.Actor, guideID string) (*models.Guide, error) {
	args := m.Called(ctx, actor, guideID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Guide), args.Error(1)
}

func (m *MockGuidesService) RecalculateDuration(ctx context.Context, guideID string) (*models.Guide, error) {
	args := m.Called(ctx, guideID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Guide), args.Error(1)
}

func (m *MockGuidesService) BulkDelete(ctx context.Context, guideIDs []string, teamID string, actorID string, isAdmin bool) (int64, error) {
	args := m.Called(ctx, guideIDs, teamID, actorID, isAdmin)
	if args.Get(0) == nil {
		return 0, args.Error(1)
	}
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockGuidesService) BulkRestore(ctx context.Context, guideIDs []string, teamID string, actor *authulamodels.Actor, isAdmin bool) (int64, error) {
	args := m.Called(ctx, guideIDs, teamID, actor, isAdmin)
	if args.Get(0) == nil {
		return 0, args.Error(1)
	}
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockGuidesService) BulkPermanentlyDelete(ctx context.Context, guideIDs []string, teamID string, actorID string, isAdmin bool) (int64, error) {
	args := m.Called(ctx, guideIDs, teamID, actorID, isAdmin)
	if args.Get(0) == nil {
		return 0, args.Error(1)
	}
	return args.Get(0).(int64), args.Error(1)
}
