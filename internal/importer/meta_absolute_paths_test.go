package importer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Older .meta files carried absolute stored_path and metadata_path values.
// Catalog rows now hold workspace-relative paths, and the readers take paths
// from the row, so an old .meta file must still load.
func TestOldMetaWithAbsolutePathsStillLoads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "old.meta")
	body := `{
  "id": "old",
  "stored_path": "/elsewhere/.pudl/data/raw/2025/old.json",
  "metadata_path": "/elsewhere/.pudl/data/metadata/old.meta",
  "schema_info": {"cue_package": "aws", "cue_definition": "#Bucket", "explanation": {"selected": "aws.#Bucket"}}
}`
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))

	info := readSchemaInfo(path)
	assert.Equal(t, "aws", info.CuePackage)
	assert.Equal(t, "#Bucket", info.CueDefinition)
	assert.NotNil(t, loadOriginalExplanation(path))
}
