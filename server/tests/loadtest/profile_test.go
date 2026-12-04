package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommittedProfilesAreValid(t *testing.T) {
	profiles, err := LoadProfileDir(profileDir())
	require.NoError(t, err)
	require.NotEmpty(t, profiles, "no profiles found under load/profiles")

	seen := map[string]string{}
	for _, p := range profiles {
		assert.NoError(t, p.Validate(), "profile %s", p.Name)
		if other, dup := seen[p.Name]; dup {
			t.Errorf("profile name %q is used by both %s and %s", p.Name, other, p.Name)
		}
		seen[p.Name] = p.Name
	}
}

func TestEveryFamilyHasAProfile(t *testing.T) {
	profiles, err := LoadProfileDir(profileDir())
	require.NoError(t, err)

	have := map[Family]bool{}
	for _, p := range profiles {
		have[p.Family] = true
	}
	for _, family := range Families() {
		assert.True(t, have[family], "no profile declares family %q", family)
	}
}
