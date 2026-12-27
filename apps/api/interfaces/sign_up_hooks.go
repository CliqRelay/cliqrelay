package interfaces

import (
	"context"

	authulamodels "github.com/Authula/authula/models"
	emailpasswordplugintypes "github.com/Authula/authula/plugins/email-password/types"
)

type BeforeSignUpHook func(ctx context.Context, user *authulamodels.User) error

type AfterSignUpHook func(ctx context.Context, result *emailpasswordplugintypes.SignUpResult) error

type SignUpHooks struct {
	beforeSignUp []BeforeSignUpHook
	afterSignUp  []AfterSignUpHook
}

func (h *SignUpHooks) RegisterBeforeSignUp(fn BeforeSignUpHook) {
	h.beforeSignUp = append(h.beforeSignUp, fn)
}

func (h *SignUpHooks) RegisterAfterSignUp(fn AfterSignUpHook) {
	h.afterSignUp = append(h.afterSignUp, fn)
}

func (h *SignUpHooks) BeforeSignUpHooks() []BeforeSignUpHook { return h.beforeSignUp }
func (h *SignUpHooks) AfterSignUpHooks() []AfterSignUpHook   { return h.afterSignUp }
