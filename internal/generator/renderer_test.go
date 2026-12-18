package generator

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// renderInput is the data passed to templates under test. A template that
// references a field it does not have (e.g. `.Nope`) triggers a template
// execution error partway through, which is how we prove nothing partial is
// left on disk — the exact failure mode that produced a truncated main.tf.
type renderInput struct {
	Region string
}

func TestRender_WritesCompleteFileOnSuccess(t *testing.T) {
	r := NewTemplateRenderer()
	dir := t.TempDir()

	tmplPath := filepath.Join(dir, "main.tf.tmpl")
	require.NoError(t, os.WriteFile(tmplPath, []byte("region = \"{{.Region}}\"\n"), 0600))

	out := filepath.Join(dir, "build", "main.tf")
	err := r.Render(context.Background(), tmplPath, renderInput{Region: "us-east-2"}, out)
	require.NoError(t, err)

	got, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, "region = \"us-east-2\"\n", string(got))
}

func TestRender_LeavesNoFileWhenTemplateExecutionFails(t *testing.T) {
	r := NewTemplateRenderer()
	dir := t.TempDir()

	// `.Nope` does not exist on renderInput -> execution error mid-render.
	tmplPath := filepath.Join(dir, "main.tf.tmpl")
	require.NoError(t, os.WriteFile(tmplPath, []byte("region = \"{{.Region}}\"\nbroken = {{.Nope}}\n"), 0600))

	out := filepath.Join(dir, "main.tf")
	err := r.Render(context.Background(), tmplPath, renderInput{Region: "us-east-2"}, out)
	require.Error(t, err)

	// The whole point of atomic rendering: no truncated output file is left.
	_, statErr := os.Stat(out)
	assert.True(t, os.IsNotExist(statErr), "output file must not exist after a failed render, got statErr=%v", statErr)
}

func TestRender_PreservesExistingFileWhenRenderFails(t *testing.T) {
	r := NewTemplateRenderer()
	dir := t.TempDir()

	out := filepath.Join(dir, "main.tf")
	original := "ORIGINAL VALID CONFIG\n"
	require.NoError(t, os.WriteFile(out, []byte(original), 0600))

	tmplPath := filepath.Join(dir, "main.tf.tmpl")
	require.NoError(t, os.WriteFile(tmplPath, []byte("partial... {{.Nope}}\n"), 0600))

	err := r.Render(context.Background(), tmplPath, renderInput{}, out)
	require.Error(t, err)

	// A failed re-render must not clobber the previously good file.
	got, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, original, string(got))
}

func TestRender_LeavesNoTempFilesBehind(t *testing.T) {
	r := NewTemplateRenderer()
	dir := t.TempDir()

	tmplPath := filepath.Join(dir, "main.tf.tmpl")
	require.NoError(t, os.WriteFile(tmplPath, []byte("boom {{.Nope}}\n"), 0600))

	out := filepath.Join(dir, "main.tf")
	_ = r.Render(context.Background(), tmplPath, renderInput{}, out)

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, e := range entries {
		assert.NotContains(t, e.Name(), ".render-", "temp render file must be cleaned up, found %s", e.Name())
	}
}

func TestRenderString_Atomic(t *testing.T) {
	r := NewTemplateRenderer()
	dir := t.TempDir()
	out := filepath.Join(dir, "out.txt")

	t.Run("success writes complete file", func(t *testing.T) {
		err := r.RenderString(context.Background(), "t", "hello {{.Region}}", renderInput{Region: "r1"}, out)
		require.NoError(t, err)
		got, err := os.ReadFile(out)
		require.NoError(t, err)
		assert.Equal(t, "hello r1", string(got))
	})

	t.Run("failure preserves prior file", func(t *testing.T) {
		err := r.RenderString(context.Background(), "t", "x {{.Nope}}", renderInput{}, out)
		require.Error(t, err)
		got, err := os.ReadFile(out)
		require.NoError(t, err)
		assert.Equal(t, "hello r1", string(got))
	})
}

func TestRenderWithFuncs_Atomic(t *testing.T) {
	r := NewTemplateRenderer()
	dir := t.TempDir()

	tmplPath := filepath.Join(dir, "t.tmpl")
	require.NoError(t, os.WriteFile(tmplPath, []byte(`{{up .Region}}`), 0600))

	out := filepath.Join(dir, "out.txt")
	funcs := template.FuncMap{"up": func(s string) string { return "UP:" + s }}

	err := r.RenderWithFuncs(context.Background(), tmplPath, renderInput{Region: "x"}, out, funcs)
	require.NoError(t, err)
	got, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, "UP:x", string(got))

	// Now fail and confirm the good file survives.
	badTmpl := filepath.Join(dir, "bad.tmpl")
	require.NoError(t, os.WriteFile(badTmpl, []byte(`{{.Nope}}`), 0600))
	err = r.RenderWithFuncs(context.Background(), badTmpl, renderInput{}, out, funcs)
	require.Error(t, err)
	got, err = os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, "UP:x", string(got))
}
