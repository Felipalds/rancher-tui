package workflow

import (
	"context"
	"errors"
	"testing"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/Felipalds/rancher-tui/internal/core"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

type recordingProvider struct {
	core.Provider
	validated bool
}

func (p *recordingProvider) Validate(map[string]interface{}) error {
	p.validated = true
	return errors.New("stop after validation")
}

type rejectingOrchestrator struct {
	core.Orchestrator
}

func (o *rejectingOrchestrator) Validate(map[string]interface{}) error {
	return errors.New("unsupported CNI \"weave\"")
}

func TestRunWithBuildDir_OrchestratorValidationBeforeProvisioning(t *testing.T) {
	provider := &recordingProvider{}
	r := &ModularRunner{
		Config: &config.Config{
			ProviderConfig:     map[string]interface{}{},
			OrchestratorConfig: map[string]interface{}{"cni": "weave"},
		},
		Provider:     provider,
		Orchestrator: &rejectingOrchestrator{},
		Logger:       zap.NewNop(),
	}

	err := r.RunWithBuildDir(context.Background(), t.TempDir())

	assert.ErrorContains(t, err, "orchestrator validation failed")
	assert.ErrorContains(t, err, "weave")
	assert.False(t, provider.validated, "provider must not run when the orchestrator config is invalid")
}
