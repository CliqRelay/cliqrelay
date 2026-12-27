package auth

import (
	"context"
	"time"

	authulamodels "github.com/Authula/authula/models"
	emailpasswordplugintypes "github.com/Authula/authula/plugins/email-password/types"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/services/lifecycle"
)

const (
	MarketingConsentMetadataKey = "marketing_consent"
	defaultSignUpHookWait       = 5 * time.Second
)

func ConstructSignUpHooks() *interfaces.SignUpHooks {
	hooks := &interfaces.SignUpHooks{}
	hooks.RegisterBeforeSignUp(normalizeMarketingConsent)
	return hooks
}

func ConstructEmailPasswordServiceHooks(signUpHooks *interfaces.SignUpHooks) emailpasswordplugintypes.EmailPasswordServiceHooksConfig {
	if signUpHooks == nil {
		return emailpasswordplugintypes.EmailPasswordServiceHooksConfig{}
	}

	return emailpasswordplugintypes.EmailPasswordServiceHooksConfig{
		SignUp: &emailpasswordplugintypes.SignUpServiceHooksConfig{
			BeforeSignUp: func(ctx context.Context, user *authulamodels.User) error {
				for _, hook := range signUpHooks.BeforeSignUpHooks() {
					if err := hook(ctx, user); err != nil {
						return err
					}
				}
				return nil
			},
			AfterSignUp: func(ctx context.Context, result *emailpasswordplugintypes.SignUpResult) error {
				lifecycle.DispatchWithin(context.WithoutCancel(ctx), defaultSignUpHookWait, nil, events.HookUserSignedUp, signUpHooks.AfterSignUpHooks(), func(ctx context.Context) (func(context.Context, interfaces.AfterSignUpHook) error, bool) {
					return func(ctx context.Context, hook interfaces.AfterSignUpHook) error {
						return hook(ctx, result)
					}, true
				})
				return nil
			},
		},
	}
}

func MarketingConsent(metadata map[string]any) bool {
	consent, _ := metadata[MarketingConsentMetadataKey].(bool)
	return consent
}

func normalizeMarketingConsent(_ context.Context, user *authulamodels.User) error {
	if user.Metadata == nil {
		user.Metadata = make(map[string]any)
	}
	user.Metadata[MarketingConsentMetadataKey] = MarketingConsent(user.Metadata)
	return nil
}
