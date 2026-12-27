package config

import (
	organizationsplugintypes "github.com/Authula/authula/plugins/organizations/types"

	"github.com/CliqRelay/cliqrelay/interfaces"
)

type AuthServiceHooks struct {
	OrganizationsServiceHooksConfig organizationsplugintypes.OrganizationsServiceHooksConfig
	SignUpHooks                     *interfaces.SignUpHooks
}
