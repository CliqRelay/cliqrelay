package auth

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConstructOrganizationsServiceHooks_InitialisesTeamRegistries(t *testing.T) {
	t.Parallel()

	// WHEN
	hooks := ConstructOrganizationsServiceHooks()

	// THEN
	assert.NotNil(t, hooks.Teams)
	assert.NotNil(t, hooks.TeamMembers)
}
