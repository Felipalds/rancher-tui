package aws

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFindDistro(t *testing.T) {
	d, ok := FindDistro("Ubuntu 22.04 LTS")
	assert.True(t, ok)
	assert.Equal(t, "099720109477", d.Owner)
	assert.Equal(t, "ubuntu", d.SSHUser)
	assert.NotEmpty(t, d.NamePattern)

	_, ok = FindDistro("Nonexistent OS")
	assert.False(t, ok)
}

func TestDistroNames(t *testing.T) {
	names := DistroNames()
	assert.NotEmpty(t, names)
	assert.Contains(t, names, DefaultDistroName)
	// A fresh slice each call so callers can append safely.
	assert.Len(t, DistroNames(), len(Distros))
}

func TestDistros_WellFormed(t *testing.T) {
	for _, d := range Distros {
		t.Run(d.Name, func(t *testing.T) {
			assert.NotEmpty(t, d.Owner, "owner account required")
			assert.NotEmpty(t, d.NamePattern, "name pattern required")
			assert.NotEmpty(t, d.SSHUser, "ssh user required")
		})
	}
}
