package preflight

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func stubSession(t *testing.T, awsInstalled bool, stsOutput []byte, stsErr error) *int {
	t.Helper()
	origLook, origRun := lookPath, runCommand
	t.Cleanup(func() { lookPath, runCommand = origLook, origRun })

	lookPath = func(name string) (string, error) {
		if name == "aws" && !awsInstalled {
			return "", errors.New("not found")
		}
		return "/usr/bin/" + name, nil
	}
	calls := 0
	runCommand = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		calls++
		return stsOutput, stsErr
	}
	return &calls
}

func TestCheckProfileSession(t *testing.T) {
	t.Run("aws cli missing skips the check", func(t *testing.T) {
		calls := stubSession(t, false, nil, nil)
		assert.NoError(t, CheckProfileSession(context.Background(), "dev"))
		assert.Equal(t, 0, *calls)
	})

	t.Run("valid session passes", func(t *testing.T) {
		calls := stubSession(t, true, []byte(`{"Account":"123"}`), nil)
		assert.NoError(t, CheckProfileSession(context.Background(), "dev"))
		assert.Equal(t, 1, *calls)
	})

	t.Run("failed session reports the last CLI line", func(t *testing.T) {
		stubSession(t, true, []byte("some context\nThe security token included in the request is expired"), errors.New("exit status 255"))
		err := CheckProfileSession(context.Background(), "dev")
		assert.Error(t, err)
		assert.Equal(t, `AWS profile "dev" has no valid session: The security token included in the request is expired`, err.Error())
	})

	t.Run("empty output falls back to the error", func(t *testing.T) {
		stubSession(t, true, []byte("  \n"), errors.New("exit status 255"))
		err := CheckProfileSession(context.Background(), "dev")
		assert.Equal(t, `AWS profile "dev" has no valid session: exit status 255`, err.Error())
	})
}

func TestCheckProfileSessionHonoursCancellation(t *testing.T) {
	stubSession(t, true, nil, nil)
	runCommand = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := CheckProfileSession(ctx, "dev")
	assert.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
}
