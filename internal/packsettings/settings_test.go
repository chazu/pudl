package packsettings

import (
	"os"
	"path/filepath"
	"testing"

	"cuelang.org/go/cue/parser"
	"github.com/stretchr/testify/require"
)

func TestEnsure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)

	wrote, err := Ensure(dir)
	require.NoError(t, err)
	require.True(t, wrote)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	src, err := os.ReadFile(path)
	require.NoError(t, err)
	f, err := parser.ParseFile(path, src)
	require.NoError(t, err)
	require.Equal(t, "models", f.PackageName())
	require.Len(t, f.Decls, 1, "the package clause only: the template sets no values")

	require.NoError(t, os.WriteFile(path, []byte("package models\n\n_x: 1\n"), 0o600))
	wrote, err = Ensure(dir)
	require.NoError(t, err)
	require.False(t, wrote)
	src, err = os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "package models\n\n_x: 1\n", string(src), "an existing file is kept")
}
