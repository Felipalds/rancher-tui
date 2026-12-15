package aws

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
)

// renderMainTF renders the AWS main.tf template with the given config, exercising
// the same template + AWSConfig methods the provider uses at deploy time.
func renderMainTF(t *testing.T, cfg *AWSConfig) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("templates", "main.tf.tmpl"))
	assert.NoError(t, err)
	tmpl, err := template.New("main").Parse(string(raw))
	assert.NoError(t, err)
	var buf bytes.Buffer
	assert.NoError(t, tmpl.Execute(&buf, cfg))
	return buf.String()
}

func TestMainTF_DynamicAMILookup(t *testing.T) {
	cfg := &AWSConfig{}
	cfg.FromMap(map[string]interface{}{"distro": "Ubuntu 22.04 LTS"})

	out := renderMainTF(t, cfg)

	assert.Contains(t, out, `data "aws_ami" "selected"`)
	assert.Contains(t, out, `owners      = ["099720109477"]`)
	assert.Contains(t, out, "ami           = data.aws_ami.selected.id")
	assert.Contains(t, out, "ignore_changes = [ami]")
	// No stale hardcoded block or quoted AMI.
	assert.NotContains(t, out, `data "aws_ami" "ubuntu"`)
}

func TestMainTF_SSOProfile(t *testing.T) {
	cfg := &AWSConfig{}
	cfg.FromMap(map[string]interface{}{"profile": "dev-sso", "region": "eu-west-1"})

	out := renderMainTF(t, cfg)

	assert.Contains(t, out, `profile    = "dev-sso"`)
	assert.Contains(t, out, `region     = "eu-west-1"`)
	assert.NotContains(t, out, "access_key")
	assert.NotContains(t, out, "secret_key")
}

func TestMainTF_AccessKeys(t *testing.T) {
	cfg := &AWSConfig{}
	cfg.FromMap(map[string]interface{}{"access_key": "AKIA123", "secret_key": "secret"})

	out := renderMainTF(t, cfg)

	assert.Contains(t, out, `access_key = "AKIA123"`)
	assert.Contains(t, out, `secret_key = "secret"`)
	assert.NotContains(t, out, "profile")
}

func TestMainTF_AMIOverride(t *testing.T) {
	cfg := &AWSConfig{}
	cfg.FromMap(map[string]interface{}{"ami": "ami-0123456789"})

	out := renderMainTF(t, cfg)

	assert.NotContains(t, out, `data "aws_ami"`)
	assert.Contains(t, out, `ami           = "ami-0123456789"`)
	assert.Contains(t, out, "ignore_changes = [ami]")
}

func TestMainTF_ProfileIsEscapedHCL(t *testing.T) {
	cases := map[string]string{
		`dev"ops`: `"dev\"ops"`,
		`c:\d`:    `"c:\\d"`,
		`a${b}`:   `"a$${b}"`,
		`x%{y}`:   `"x%%{y}"`,
	}
	for profile, want := range cases {
		cfg := &AWSConfig{}
		cfg.FromMap(map[string]interface{}{"profile": profile, "region": "eu-west-1"})
		out := renderMainTF(t, cfg)
		assert.Contains(t, out, "profile    = "+want+"\n", "profile %q", profile)
	}
}
