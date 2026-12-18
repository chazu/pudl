package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chazu/pudl/internal/doctor"
	"github.com/chazu/pudl/internal/systemmodel"
)

// resolvedPopulate returns a model's populate as JSON, after CUE resolved
// the workspace's settings into it.
func resolvedPopulate(t *testing.T, pudlDir, name string) string {
	t.Helper()
	tmpl, err := systemmodel.ResolveTemplate([]string{filepath.Join(pudlDir, "schema")}, name)
	require.NoError(t, err)
	model, err := tmpl.Model()
	require.NoError(t, err)
	b, err := json.Marshal(model.Populate)
	require.NoError(t, err)
	return string(b)
}

func readSettings(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}

// TestPackSettingsFile checks that pudl init writes schema/settings.cue with
// no values, that a model reads a setting from it next to a per-pack
// settings file, and that pack install keeps the file.
func TestPackSettingsFile(t *testing.T) {
	pudlDir := cliWorkspace(t)
	settings := filepath.Join(pudlDir, "schema", "settings.cue")
	info, err := os.Stat(settings)
	require.NoError(t, err, "pudl init writes settings.cue")
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	require.Contains(t, readSettings(t, filepath.Join(pudlDir, ".gitignore")), "schema/settings.cue")

	r := runCLI(t, "pack", "install", "gcp")
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
	require.Contains(t, resolvedPopulate(t, pudlDir, "gcp-firewalls"), `"gcloud","projects","list","--format=json"`)
	require.NotContains(t, resolvedPopulate(t, pudlDir, "gcp-firewalls"), "--filter=", "the template sets no values")

	require.NoError(t, os.WriteFile(settings, []byte("package models\n\n_gcpProjectFilter: \"labels.env=staging\"\n"), 0o600))
	writeFile(t, filepath.Join(pudlDir, "schema", "models", "gcp_settings.cue"), "package models\n\n_gcpImageHistory: 3\n")
	require.Contains(t, resolvedPopulate(t, pudlDir, "gcp-firewalls"), "--filter=labels.env=staging", "from settings.cue")
	require.Contains(t, resolvedPopulate(t, pudlDir, "gcp-container-images"), `"{{item}}","3"`, "from gcp_settings.cue")
	require.Equal(t, "ok", doctor.CheckPackSettingsAt(filepath.Join(pudlDir, "schema")).Status)

	r = runCLI(t, "pack", "install", "aws")
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
	require.Contains(t, readSettings(t, settings), "labels.env=staging", "pack install keeps settings.cue")

	writeFile(t, filepath.Join(pudlDir, "schema", "models", "gcp_settings.cue"), "package models\n\n_gcpProjectFilter: \"labels.env=staging\"\n")
	res := doctor.CheckPackSettingsAt(filepath.Join(pudlDir, "schema"))
	require.Equal(t, "warning", res.Status)
	require.Equal(t, "gcp_settings.cue: _gcpProjectFilter", res.Details)
}

// TestPackInstallWritesSettingsFile checks that pack install writes a missing
// schema/settings.cue.
func TestPackInstallWritesSettingsFile(t *testing.T) {
	pudlDir := cliWorkspace(t)
	settings := filepath.Join(pudlDir, "schema", "settings.cue")
	require.NoError(t, os.Remove(settings))
	r := runCLI(t, "pack", "install", "pulumi")
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
	require.Contains(t, readSettings(t, settings), "package models")
}
