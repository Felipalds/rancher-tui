package views

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestOpManager_BeginRefusesConcurrent(t *testing.T) {
	m := newOpManager()

	_, release, ok := m.begin("c", true)
	assert.True(t, ok, "first op should start")

	_, _, ok2 := m.begin("c", false)
	assert.False(t, ok2, "second op must be refused while one is running")

	release()

	_, release3, ok3 := m.begin("c", true)
	assert.True(t, ok3, "op can start again after release")
	release3()
}

func TestOpManager_IsBusy(t *testing.T) {
	m := newOpManager()
	assert.False(t, m.isBusy("c"))

	_, release, _ := m.begin("c", true)
	assert.True(t, m.isBusy("c"))

	release()
	assert.False(t, m.isBusy("c"))
}

func TestOpManager_CancelDeployCancelsAndWaits(t *testing.T) {
	m := newOpManager()
	ctx, release, ok := m.begin("c", true)
	assert.True(t, ok)

	// Simulate a deploy goroutine that only releases once cancelled.
	go func() {
		<-ctx.Done()
		release()
	}()

	done := make(chan struct{})
	go func() { m.cancelDeploy("c"); close(done) }()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("cancelDeploy did not return after the op released")
	}
	assert.False(t, m.isBusy("c"), "slot freed after cancel")
}

func TestOpManager_CancelDeployIgnoresDeleteOp(t *testing.T) {
	m := newOpManager()
	_, release, _ := m.begin("c", false) // a delete, not a deploy
	defer release()

	done := make(chan struct{})
	go func() { m.cancelDeploy("c"); close(done) }()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cancelDeploy must not block on a non-deploy op")
	}
	assert.True(t, m.isBusy("c"), "the delete op must remain registered")
}

func TestOpManager_RequestAbort(t *testing.T) {
	m := newOpManager()
	assert.False(t, m.requestAbort("c"), "no-op when nothing is running")

	ctx, release, _ := m.begin("c", true)
	defer release()
	assert.True(t, m.requestAbort("c"))
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("requestAbort must cancel the deploy context")
	}

	// A delete op cannot be aborted.
	m2 := newOpManager()
	_, release2, _ := m2.begin("d", false)
	defer release2()
	assert.False(t, m2.requestAbort("d"))
}
