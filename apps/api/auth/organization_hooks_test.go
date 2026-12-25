package auth

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Authula/authula"
	authulaconfig "github.com/Authula/authula/config"
	coreerrors "github.com/Authula/authula/core/errors"
	authulamodels "github.com/Authula/authula/models"
	accesscontrolplugin "github.com/Authula/authula/plugins/access-control"
	accesscontrolplugintypes "github.com/Authula/authula/plugins/access-control/types"
	organizations "github.com/Authula/authula/plugins/organizations"
	organizationsplugintypes "github.com/Authula/authula/plugins/organizations/types"
	authulaservices "github.com/Authula/authula/services"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/tests"
)

const (
	adminRole        = "admin"
	editorRole       = "editor"
	organizationName = "Acme"
)

var testDSN string

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	dsn, cleanupContainer, err := tests.StartPostgresContainer(ctx)
	if err != nil {
		println("ERROR: StartPostgresContainer:", err.Error())
		os.Exit(1)
	}
	testDSN = dsn

	if err := installExtensions(ctx, dsn); err != nil {
		println("ERROR: installExtensions:", err.Error())
		cleanupContainer()
		os.Exit(1)
	}

	code := m.Run()

	cleanupContainer()
	os.Exit(code)
}

// installExtensions runs before the tests because parallel schema migrations
// otherwise race to create the same database-wide extension.
func installExtensions(ctx context.Context, dsn string) error {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "CREATE EXTENSION IF NOT EXISTS pgcrypto")
	return errors.Join(err, db.Close())
}

// organizationHooksFixture runs the hooks inside the real organizations plugin,
// whose API cannot be replaced with a mock.
type organizationHooksFixture struct {
	t             *testing.T
	auth          *authula.Auth
	organizations *organizations.OrganizationsPlugin
	owner         *authulamodels.Actor
}

func newOrganizationHooksFixture(t *testing.T) *organizationHooksFixture {
	t.Helper()

	db, cleanupSchema, err := tests.SetupTestSchema("auth", testDSN)
	require.NoError(t, err)
	t.Cleanup(cleanupSchema)

	hooks := ConstructOrganizationsServiceHooks()
	instance := authula.New(&authula.AuthConfig{
		Config: authulaconfig.NewConfig(
			authulaconfig.WithBaseURL("http://localhost:8080"),
			authulaconfig.WithSecret(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32))),
			authulaconfig.WithDatabase(authulamodels.DatabaseConfig{Provider: "postgres", URL: testDSN}),
			authulaconfig.WithLogger(authulamodels.LoggerConfig{Level: "error"}),
		),
		Plugins: []authulamodels.Plugin{
			accesscontrolplugin.New(accesscontrolplugintypes.AccessControlPluginConfig{Enabled: true}),
			organizations.New(organizationsplugintypes.OrganizationsPluginConfig{Enabled: true, ServiceHooks: &hooks}),
		},
		DB: db,
	})
	t.Cleanup(func() {
		require.NoError(t, instance.CloseSystems())
		require.NoError(t, instance.ClosePlugins())
	})
	require.NoError(t, SeedRolesAndPermissions(context.Background(), instance))

	plugin, ok := instance.PluginRegistry.GetPlugin(authulamodels.PluginOrganizations.String()).(*organizations.OrganizationsPlugin)
	require.True(t, ok)

	fixture := &organizationHooksFixture{t: t, auth: instance, organizations: plugin}
	fixture.owner = fixture.newUser()

	return fixture
}

func (f *organizationHooksFixture) newUser() *authulamodels.Actor {
	f.t.Helper()

	usersService, ok := f.auth.ServiceRegistry.Get(authulamodels.ServiceUser.String()).(authulaservices.UserService)
	require.True(f.t, ok)
	user, err := usersService.Create(context.Background(), "Test User", fmt.Sprintf("user-%s@example.test", uuid.NewString()), true, nil, nil)
	require.NoError(f.t, err)

	return &authulamodels.Actor{ID: user.ID, Type: authulamodels.ActorUser}
}

func (f *organizationHooksFixture) createOrganization() *organizationsplugintypes.Organization {
	f.t.Helper()

	organization, err := f.organizations.Api.CreateOrganization(context.Background(), f.owner, organizationsplugintypes.CreateOrganizationRequest{
		Name: organizationName,
		Role: adminRole,
	})
	require.NoError(f.t, err)

	return organization
}

func (f *organizationHooksFixture) addMember(organizationID string, user *authulamodels.Actor, role string) *organizationsplugintypes.OrganizationMember {
	f.t.Helper()

	member, err := f.organizations.Api.AddMember(context.Background(), f.owner, organizationID, organizationsplugintypes.AddOrganizationMemberRequest{
		UserID: user.ID,
		Role:   role,
	})
	require.NoError(f.t, err)

	return member
}

func (f *organizationHooksFixture) teams(organizationID string) []organizationsplugintypes.OrganizationTeam {
	f.t.Helper()

	teams, err := f.organizations.Api.GetAllTeams(context.Background(), f.owner, organizationID)
	require.NoError(f.t, err)

	return teams
}

func (f *organizationHooksFixture) memberUserIDs(organizationID string) []string {
	f.t.Helper()

	members, err := f.organizations.Api.GetAllMembers(context.Background(), f.owner, organizationID)
	require.NoError(f.t, err)

	userIDs := make([]string, len(members))
	for index, member := range members {
		userIDs[index] = member.User.ID
	}
	return userIDs
}

// hookContext is the context Authula passes to service hooks.
func (f *organizationHooksFixture) hookContext() context.Context {
	return authulamodels.NewContextWithPluginRegistry(context.Background(), f.auth.PluginRegistry)
}

type emptyPluginRegistry struct {
	authulamodels.PluginRegistry
}

func (emptyPluginRegistry) GetPlugin(string) authulamodels.Plugin {
	return nil
}

func TestConstructOrganizationsServiceHooks(t *testing.T) {
	t.Parallel()

	// WHEN
	hooks := ConstructOrganizationsServiceHooks()

	// THEN
	require.NotNil(t, hooks.Organizations)
	require.NotNil(t, hooks.Members)
	require.NotNil(t, hooks.Teams)
	require.NotNil(t, hooks.TeamMembers)

	assert.Len(t, hooks.Organizations.AfterCreateHooks(), 1)
	assert.Len(t, hooks.Members.BeforeDeleteHooks(), 1)

	assert.Empty(t, hooks.Organizations.BeforeCreateHooks())
	assert.Empty(t, hooks.Organizations.BeforeUpdateHooks())
	assert.Empty(t, hooks.Organizations.AfterUpdateHooks())
	assert.Empty(t, hooks.Organizations.BeforeDeleteHooks())
	assert.Empty(t, hooks.Organizations.AfterDeleteHooks())
	assert.Empty(t, hooks.Members.BeforeCreateHooks())
	assert.Empty(t, hooks.Members.AfterCreateHooks())
	assert.Empty(t, hooks.Members.BeforeUpdateHooks())
	assert.Empty(t, hooks.Members.AfterUpdateHooks())
	assert.Empty(t, hooks.Members.AfterDeleteHooks())

	assert.Empty(t, hooks.Teams.BeforeCreateHooks())
	assert.Empty(t, hooks.Teams.AfterCreateHooks())
	assert.Empty(t, hooks.Teams.BeforeUpdateHooks())
	assert.Empty(t, hooks.Teams.AfterUpdateHooks())
	assert.Empty(t, hooks.Teams.BeforeDeleteHooks())
	assert.Empty(t, hooks.Teams.AfterDeleteHooks())
	assert.Empty(t, hooks.TeamMembers.BeforeCreateHooks())
	assert.Empty(t, hooks.TeamMembers.AfterCreateHooks())
	assert.Empty(t, hooks.TeamMembers.BeforeDeleteHooks())
	assert.Empty(t, hooks.TeamMembers.AfterDeleteHooks())
}

func TestCreateDefaultTeam_MissingPlugin(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		ctx     context.Context
		wantErr string
	}{
		{name: "fails without a plugin registry", ctx: context.Background(), wantErr: "plugin registry not available in context"},
		{
			name:    "fails without the organizations plugin",
			ctx:     authulamodels.NewContextWithPluginRegistry(context.Background(), emptyPluginRegistry{}),
			wantErr: "organizations plugin not found",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			actor := &authulamodels.Actor{ID: uuid.NewString(), Type: authulamodels.ActorUser}

			// WHEN
			err := createDefaultTeam(tc.ctx, actor, &organizationsplugintypes.Organization{ID: uuid.NewString()})

			// THEN
			require.EqualError(t, err, tc.wantErr)
		})
	}
}

func TestCreateDefaultTeam_MachineActor(t *testing.T) {
	t.Parallel()

	// GIVEN
	actor := &authulamodels.Actor{ID: uuid.NewString(), Type: authulamodels.ActorMachine}

	// WHEN
	err := createDefaultTeam(context.Background(), actor, &organizationsplugintypes.Organization{ID: uuid.NewString()})

	// THEN
	require.NoError(t, err)
}

func TestCreateDefaultTeam_NewOrganization(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newOrganizationHooksFixture(t)

	// WHEN
	organization := fixture.createOrganization()

	// THEN
	teams := fixture.teams(organization.ID)
	require.Len(t, teams, 1)
	assert.Equal(t, "Acme's Team", teams[0].Name)

	teamMembers, err := fixture.organizations.Api.GetAllTeamMembers(context.Background(), fixture.owner, organization.ID, teams[0].ID)
	require.NoError(t, err)
	require.Len(t, teamMembers, 1)
	assert.Equal(t, fixture.owner.ID, teamMembers[0].Member.User.ID)
	assert.Equal(t, adminRole, teamMembers[0].Member.Role)
}

func TestCreateDefaultTeam_CreateTeamFailure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name            string
		actorIsOutsider bool
		wantErr         error
	}{
		{name: "rejects an actor outside the organization", actorIsOutsider: true, wantErr: coreerrors.ErrForbidden},
		{name: "rejects a second default team", wantErr: coreerrors.ErrConflict},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newOrganizationHooksFixture(t)
			organization := fixture.createOrganization()
			actor := fixture.owner
			if tc.actorIsOutsider {
				actor = fixture.newUser()
			}

			// WHEN
			err := createDefaultTeam(fixture.hookContext(), actor, organization)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.ErrorContains(t, err, "failed to create team")
			assert.Len(t, fixture.teams(organization.ID), 1)
		})
	}
}

func TestPreventOwnerAndSelfRemoval_MissingPlugin(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		ctx     context.Context
		wantErr string
	}{
		{name: "fails without a plugin registry", ctx: context.Background(), wantErr: "plugin registry not available in context"},
		{
			name:    "fails without the organizations plugin",
			ctx:     authulamodels.NewContextWithPluginRegistry(context.Background(), emptyPluginRegistry{}),
			wantErr: "organizations plugin not found",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			actor := &authulamodels.Actor{ID: uuid.NewString(), Type: authulamodels.ActorUser}

			// WHEN
			err := preventOwnerAndSelfRemoval(tc.ctx, actor, &organizationsplugintypes.OrganizationMember{UserID: uuid.NewString()})

			// THEN
			require.EqualError(t, err, tc.wantErr)
		})
	}
}

func TestPreventOwnerAndSelfRemoval(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name           string
		actorIsOwner   bool
		targetIsOwner  bool
		targetIsActor  bool
		wantErrMessage string
	}{
		{name: "allows removing another member", actorIsOwner: true},
		{name: "refuses to remove the owner", targetIsOwner: true, wantErrMessage: "cannot remove the organization owner"},
		{name: "refuses self removal", targetIsActor: true, wantErrMessage: "cannot remove yourself from the organization"},
		{
			name:           "reports the owner rule when the owner removes themselves",
			actorIsOwner:   true,
			targetIsOwner:  true,
			wantErrMessage: "cannot remove the organization owner",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newOrganizationHooksFixture(t)
			organization := fixture.createOrganization()
			admin := fixture.newUser()
			fixture.addMember(organization.ID, admin, adminRole)

			actor := admin
			if tc.actorIsOwner {
				actor = fixture.owner
			}

			target := &organizationsplugintypes.OrganizationMember{OrganizationID: organization.ID, UserID: uuid.NewString()}
			switch {
			case tc.targetIsOwner:
				target.UserID = fixture.owner.ID
			case tc.targetIsActor:
				target.UserID = actor.ID
			}

			// WHEN
			err := preventOwnerAndSelfRemoval(fixture.hookContext(), actor, target)

			// THEN
			if tc.wantErrMessage != "" {
				require.EqualError(t, err, tc.wantErrMessage)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestPreventOwnerAndSelfRemoval_OrganizationLookupFailure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name                string
		unknownOrganization bool
		wantErr             error
	}{
		{name: "rejects an actor outside the organization", wantErr: coreerrors.ErrForbidden},
		{name: "rejects an unknown organization", unknownOrganization: true, wantErr: coreerrors.ErrNotFound},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newOrganizationHooksFixture(t)
			organizationID := fixture.createOrganization().ID
			if tc.unknownOrganization {
				organizationID = uuid.NewString()
			}
			outsider := fixture.newUser()

			// WHEN
			err := preventOwnerAndSelfRemoval(fixture.hookContext(), outsider, &organizationsplugintypes.OrganizationMember{
				OrganizationID: organizationID,
				UserID:         uuid.NewString(),
			})

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.ErrorContains(t, err, "failed to get organization")
		})
	}
}

func TestPreventOwnerAndSelfRemoval_RemoveMember(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name           string
		removesSelf    bool
		wantErrMessage string
	}{
		{name: "removes another member"},
		{name: "keeps a member who tries to remove themselves", removesSelf: true, wantErrMessage: "cannot remove yourself from the organization"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newOrganizationHooksFixture(t)
			organization := fixture.createOrganization()
			admin := fixture.newUser()
			fixture.addMember(organization.ID, admin, adminRole)
			editor := fixture.newUser()
			editorMember := fixture.addMember(organization.ID, editor, editorRole)

			actor, targetMemberID := admin, editorMember.ID
			if tc.removesSelf {
				self, err := fixture.organizations.Api.GetMemberByUserID(context.Background(), fixture.owner, organization.ID, admin.ID)
				require.NoError(t, err)
				targetMemberID = self.ID
			}

			// WHEN
			err := fixture.organizations.Api.RemoveMember(context.Background(), actor, organization.ID, targetMemberID)

			// THEN
			if tc.wantErrMessage != "" {
				require.EqualError(t, err, tc.wantErrMessage)
				assert.ElementsMatch(t, []string{fixture.owner.ID, admin.ID, editor.ID}, fixture.memberUserIDs(organization.ID))
				return
			}
			require.NoError(t, err)
			assert.ElementsMatch(t, []string{fixture.owner.ID, admin.ID}, fixture.memberUserIDs(organization.ID))
		})
	}
}
