package views

import (
	"testing"

	"github.com/Felipalds/rancher-tui/internal/rancher"
	"github.com/stretchr/testify/assert"
)

func TestWrapCursor(t *testing.T) {
	assert.Equal(t, 0, wrapNext(0, 0), "empty list stays at 0")
	assert.Equal(t, 0, wrapPrev(0, 0))
	assert.Equal(t, 1, wrapNext(0, 3))
	assert.Equal(t, 0, wrapNext(2, 3), "wraps to top")
	assert.Equal(t, 2, wrapPrev(0, 3), "wraps to bottom")
	assert.Equal(t, 1, wrapPrev(2, 3))
}

func TestValidateLogin(t *testing.T) {
	cases := []struct {
		name, serverName, url, token string
		wantErr                      bool
	}{
		{"ok", "dev", "https://r.example.com", "token-abc:secret", false},
		{"ok http", "dev", "http://r.local", "t:s", false},
		{"empty name", "", "https://r.example.com", "t:s", true},
		{"empty url", "dev", "", "t:s", true},
		{"url without scheme", "dev", "r.example.com", "t:s", true},
		{"empty token", "dev", "https://r.example.com", "", true},
		{"blank token", "dev", "https://r.example.com", "   ", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateLogin(tc.serverName, tc.url, tc.token)
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestValidatePasswordLogin(t *testing.T) {
	assert.NoError(t, validatePasswordLogin("dev", "https://r.ex", "admin", "pw"))
	assert.Error(t, validatePasswordLogin("", "https://r.ex", "admin", "pw"))
	assert.Error(t, validatePasswordLogin("dev", "r.ex", "admin", "pw"))
	assert.Error(t, validatePasswordLogin("dev", "https://r.ex", "", "pw"))
	assert.Error(t, validatePasswordLogin("dev", "https://r.ex", "admin", ""))
}

func TestBuildUnifiedRows(t *testing.T) {
	deployer := []string{"aws-prod", "aws-dev"}
	servers := []rancher.Server{
		{Name: "dev", URL: "https://rancher-dev.example.com"},
		{Name: "stage", URL: "https://rancher-stage.example.com"},
	}
	rows := BuildUnifiedRows(deployer, servers, "dev")

	// Two sections, both represented.
	var deployerRows, rancherRows int
	for _, r := range rows {
		switch r.Section {
		case sectionDeployer:
			deployerRows++
		case sectionRanchers:
			rancherRows++
		}
	}
	assert.Equal(t, 2, deployerRows)
	assert.Equal(t, 2, rancherRows)

	// The current Rancher is marked in its detail.
	var devDetail string
	for _, r := range rows {
		if r.Section == sectionRanchers && r.Name == "dev" {
			devDetail = r.Detail
		}
	}
	assert.Contains(t, devDetail, "current")
	assert.Contains(t, devDetail, "https://rancher-dev.example.com")
}

func TestBuildUnifiedRowsEmpty(t *testing.T) {
	rows := BuildUnifiedRows(nil, nil, "")
	assert.Empty(t, rows)
}
