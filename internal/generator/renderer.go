package generator

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"text/template"
)

// TemplateRenderer handles rendering of external template files
type TemplateRenderer struct{}

// NewTemplateRenderer creates a new template renderer
func NewTemplateRenderer() *TemplateRenderer {
	return &TemplateRenderer{}
}

// renderToFile writes template output atomically: it renders into a temporary
// file in the destination directory and renames it into place only after a
// successful render. This guarantees outputPath is never left half-written — a
// render that errors or a process killed mid-render leaves the previous file
// (or no file) intact instead of a truncated one. A truncated main.tf, for
// example, makes "tofu destroy" fail with "Unclosed configuration block".
func renderToFile(outputPath string, exec func(w io.Writer) error) error {
	outputDir := filepath.Dir(outputPath)
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory '%s': %w", outputDir, err)
	}

	// Create the temp file in the same directory so the final rename stays on
	// the same filesystem and is therefore atomic.
	tmpFile, err := os.CreateTemp(outputDir, ".render-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp file in '%s': %w", outputDir, err)
	}
	tmpName := tmpFile.Name()

	// On any failure path, close and remove the temp file so no partial output
	// is left behind. Cleared once the rename succeeds.
	success := false
	defer func() {
		if !success {
			_ = tmpFile.Close()
			_ = os.Remove(tmpName)
		}
	}()

	if err := exec(tmpFile); err != nil {
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("failed to close temp file '%s': %w", tmpName, err)
	}
	if err := os.Rename(tmpName, outputPath); err != nil {
		return fmt.Errorf("failed to finalize output file '%s': %w", outputPath, err)
	}
	success = true
	return nil
}

// Render renders a template file with the provided data and writes to outputPath
func (r *TemplateRenderer) Render(ctx context.Context, templatePath string, data interface{}, outputPath string) error {
	// Read template file
	templateContent, err := os.ReadFile(templatePath)
	if err != nil {
		return fmt.Errorf("failed to read template file '%s': %w", templatePath, err)
	}

	// Parse template
	tmpl, err := template.New(filepath.Base(templatePath)).Parse(string(templateContent))
	if err != nil {
		return fmt.Errorf("failed to parse template '%s': %w", templatePath, err)
	}

	return renderToFile(outputPath, func(w io.Writer) error {
		if err := tmpl.Execute(w, data); err != nil {
			return fmt.Errorf("failed to execute template '%s': %w", templatePath, err)
		}
		return nil
	})
}

// RenderWithFuncs renders a template with custom functions
func (r *TemplateRenderer) RenderWithFuncs(ctx context.Context, templatePath string, data interface{}, outputPath string, funcMap template.FuncMap) error {
	// Read template file
	templateContent, err := os.ReadFile(templatePath)
	if err != nil {
		return fmt.Errorf("failed to read template file '%s': %w", templatePath, err)
	}

	// Parse template with custom functions
	tmpl, err := template.New(filepath.Base(templatePath)).Funcs(funcMap).Parse(string(templateContent))
	if err != nil {
		return fmt.Errorf("failed to parse template '%s': %w", templatePath, err)
	}

	return renderToFile(outputPath, func(w io.Writer) error {
		if err := tmpl.Execute(w, data); err != nil {
			return fmt.Errorf("failed to execute template '%s': %w", templatePath, err)
		}
		return nil
	})
}

// RenderString renders a template string (not from file) with the provided data
func (r *TemplateRenderer) RenderString(ctx context.Context, templateName string, templateStr string, data interface{}, outputPath string) error {
	// Parse template string
	tmpl, err := template.New(templateName).Parse(templateStr)
	if err != nil {
		return fmt.Errorf("failed to parse template string: %w", err)
	}

	return renderToFile(outputPath, func(w io.Writer) error {
		if err := tmpl.Execute(w, data); err != nil {
			return fmt.Errorf("failed to execute template: %w", err)
		}
		return nil
	})
}
