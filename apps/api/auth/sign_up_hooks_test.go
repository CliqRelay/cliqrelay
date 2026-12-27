package auth

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"testing"

	"github.com/Authula/authula"
	authulaconfig "github.com/Authula/authula/config"
	authulamodels "github.com/Authula/authula/models"
	emailpasswordplugin "github.com/Authula/authula/plugins/email-password"
	emailpasswordplugintypes "github.com/Authula/authula/plugins/email-password/types"
	authulaservices "github.com/Authula/authula/services"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/tests"
)

func TestMarketingConsent(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		metadata map[string]any
		want     bool
	}{
		{name: "nil metadata", metadata: nil, want: false},
		{name: "missing key", metadata: map[string]any{}, want: false},
		{name: "true consent", metadata: map[string]any{MarketingConsentMetadataKey: true}, want: true},
		{name: "false consent", metadata: map[string]any{MarketingConsentMetadataKey: false}, want: false},
		{name: "string true is not consent", metadata: map[string]any{MarketingConsentMetadataKey: "true"}, want: false},
		{name: "number one is not consent", metadata: map[string]any{MarketingConsentMetadataKey: 1}, want: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// WHEN
			got := MarketingConsent(tc.metadata)

			// THEN
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestConstructSignUpHooks(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		metadata map[string]any
		want     bool
	}{
		{name: "normalizes nil metadata", metadata: nil, want: false},
		{name: "preserves explicit consent", metadata: map[string]any{MarketingConsentMetadataKey: true}, want: true},
		{name: "normalizes string consent", metadata: map[string]any{MarketingConsentMetadataKey: "true"}, want: false},
		{name: "normalizes number consent", metadata: map[string]any{MarketingConsentMetadataKey: 1}, want: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			hooks := ConstructSignUpHooks()
			serviceHooks := ConstructEmailPasswordServiceHooks(hooks)
			user := &authulamodels.User{
				Email:    "user@example.test",
				Metadata: tc.metadata,
			}

			// WHEN
			err := serviceHooks.SignUp.BeforeSignUp(context.Background(), user)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, tc.want, user.Metadata[MarketingConsentMetadataKey])
		})
	}
}

func TestConstructEmailPasswordServiceHooks_BeforeSignUpRunsInOrder(t *testing.T) {
	t.Parallel()

	// GIVEN
	var calls []string
	hooks := &interfaces.SignUpHooks{}
	hooks.RegisterBeforeSignUp(func(_ context.Context, _ *authulamodels.User) error {
		calls = append(calls, "first")
		return nil
	})
	hooks.RegisterBeforeSignUp(func(_ context.Context, _ *authulamodels.User) error {
		calls = append(calls, "second")
		return nil
	})
	serviceHooks := ConstructEmailPasswordServiceHooks(hooks)

	// WHEN
	err := serviceHooks.SignUp.BeforeSignUp(context.Background(), &authulamodels.User{})

	// THEN
	require.NoError(t, err)
	assert.Equal(t, []string{"first", "second"}, calls)
}

func TestConstructEmailPasswordServiceHooks_BeforeSignUpStopsOnError(t *testing.T) {
	t.Parallel()

	// GIVEN
	wantErr := errors.New("reject signup")
	var calls []string
	hooks := &interfaces.SignUpHooks{}
	hooks.RegisterBeforeSignUp(func(_ context.Context, _ *authulamodels.User) error {
		calls = append(calls, "first")
		return wantErr
	})
	hooks.RegisterBeforeSignUp(func(_ context.Context, _ *authulamodels.User) error {
		calls = append(calls, "second")
		return nil
	})
	serviceHooks := ConstructEmailPasswordServiceHooks(hooks)

	// WHEN
	err := serviceHooks.SignUp.BeforeSignUp(context.Background(), &authulamodels.User{})

	// THEN
	require.ErrorIs(t, err, wantErr)
	assert.Equal(t, []string{"first"}, calls)
}

func TestConstructEmailPasswordServiceHooks_AfterSignUpIsolatesHookFailures(t *testing.T) {
	t.Parallel()

	// GIVEN
	var calls []string
	hooks := &interfaces.SignUpHooks{}
	hooks.RegisterAfterSignUp(func(_ context.Context, _ *emailpasswordplugintypes.SignUpResult) error {
		calls = append(calls, "error")
		return errors.New("hook failed")
	})
	hooks.RegisterAfterSignUp(func(_ context.Context, _ *emailpasswordplugintypes.SignUpResult) error {
		calls = append(calls, "panic")
		panic("hook panicked")
	})
	hooks.RegisterAfterSignUp(func(_ context.Context, _ *emailpasswordplugintypes.SignUpResult) error {
		calls = append(calls, "last")
		return nil
	})
	serviceHooks := ConstructEmailPasswordServiceHooks(hooks)

	// WHEN
	err := serviceHooks.SignUp.AfterSignUp(context.Background(), &emailpasswordplugintypes.SignUpResult{})

	// THEN
	require.NoError(t, err)
	assert.Equal(t, []string{"error", "panic", "last"}, calls)
}

func TestInitAuthServiceHooks_RegistersSignUpHooks(t *testing.T) {
	t.Parallel()

	// WHEN
	hooks := InitAuthServiceHooks()

	// THEN
	require.NotNil(t, hooks.SignUpHooks)
	assert.Len(t, hooks.SignUpHooks.BeforeSignUpHooks(), 1)
	assert.Empty(t, hooks.SignUpHooks.AfterSignUpHooks())
}

type signUpHooksFixture struct {
	auth           *authula.Auth
	emailPassword  *emailpasswordplugin.EmailPasswordPlugin
	signUpHooks    *interfaces.SignUpHooks
	afterSignUp    []bool
	pluginRegistry bool
	serviceReg     bool
}

func newSignUpHooksFixture(t *testing.T) *signUpHooksFixture {
	t.Helper()

	db, cleanupSchema, err := tests.SetupTestSchema("signup_hooks", testDSN)
	require.NoError(t, err)
	t.Cleanup(cleanupSchema)

	fixture := &signUpHooksFixture{signUpHooks: ConstructSignUpHooks()}
	fixture.signUpHooks.RegisterAfterSignUp(func(ctx context.Context, result *emailpasswordplugintypes.SignUpResult) error {
		fixture.afterSignUp = append(fixture.afterSignUp, MarketingConsent(result.User.Metadata))
		fixture.pluginRegistry = authulamodels.GetPluginRegistryFromContext(ctx) != nil
		fixture.serviceReg = authulamodels.GetServiceRegistry(ctx) != nil
		return nil
	})

	emailPasswordHooks := ConstructEmailPasswordServiceHooks(fixture.signUpHooks)
	instance := authula.New(&authula.AuthConfig{
		Config: authulaconfig.NewConfig(
			authulaconfig.WithBaseURL("http://localhost:8080"),
			authulaconfig.WithSecret(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32))),
			authulaconfig.WithDatabase(authulamodels.DatabaseConfig{Provider: "postgres", URL: testDSN}),
			authulaconfig.WithLogger(authulamodels.LoggerConfig{Level: "error"}),
		),
		Plugins: []authulamodels.Plugin{
			emailpasswordplugin.New(emailpasswordplugintypes.EmailPasswordPluginConfig{
				Enabled:                  true,
				RequireEmailVerification: true,
				AutoSignIn:               false,
				SendEmailOnSignUp:        false,
				ServiceHooks:             &emailPasswordHooks,
			}),
		},
		DB: db,
	})
	t.Cleanup(func() {
		require.NoError(t, instance.CloseSystems())
		require.NoError(t, instance.ClosePlugins())
	})

	plugin, ok := instance.PluginRegistry.GetPlugin(authulamodels.PluginEmailPassword.String()).(*emailpasswordplugin.EmailPasswordPlugin)
	require.True(t, ok)
	fixture.auth = instance
	fixture.emailPassword = plugin

	return fixture
}

func TestEmailPasswordPlugin_SignUpPassesMarketingConsentToHooks(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		metadata map[string]any
		want     bool
	}{
		{name: "no metadata", metadata: nil, want: false},
		{name: "consent given", metadata: map[string]any{MarketingConsentMetadataKey: true}, want: true},
		{name: "non-boolean consent rejected", metadata: map[string]any{MarketingConsentMetadataKey: "true"}, want: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignUpHooksFixture(t)
			email := fmt.Sprintf("user-%s@example.test", uuid.NewString())

			// WHEN
			result, err := fixture.emailPassword.Api.SignUp(
				context.Background(),
				"Test User",
				email,
				"Password123!",
				nil,
				tc.metadata,
				nil,
				nil,
				nil,
			)

			// THEN
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Len(t, fixture.afterSignUp, 1)
			assert.Equal(t, tc.want, fixture.afterSignUp[0])
			assert.Equal(t, tc.want, result.User.Metadata[MarketingConsentMetadataKey])
			assert.True(t, fixture.pluginRegistry)
			assert.True(t, fixture.serviceReg)

			usersService, ok := fixture.auth.ServiceRegistry.Get(authulamodels.ServiceUser.String()).(authulaservices.UserService)
			require.True(t, ok)
			persisted, err := usersService.GetByID(context.Background(), result.User.ID)
			require.NoError(t, err)
			require.NotNil(t, persisted)
			assert.Equal(t, tc.want, persisted.Metadata[MarketingConsentMetadataKey])
		})
	}
}
