package database

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rawPaths reads one row's stored_path and metadata_path as SQLite holds them.
func rawPaths(t *testing.T, db *CatalogDB, id string) (string, string) {
	t.Helper()
	var stored, metadata string
	require.NoError(t, db.DB().QueryRow(`SELECT stored_path, metadata_path FROM catalog_entries WHERE id = ?`, id).Scan(&stored, &metadata))
	return stored, metadata
}

func writeArtifact(t *testing.T, path, body string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
}

func TestCatalogPathsRoundTripThroughRelativeStorage(t *testing.T) {
	root := t.TempDir()
	db, err := NewCatalogDB(root)
	require.NoError(t, err)
	defer db.Close()

	stored := filepath.Join(root, "data", "raw", "2026", "a.json")
	metadata := filepath.Join(root, "data", "metadata", "a.meta")
	external := filepath.Join(t.TempDir(), "raw", "external.json")
	require.NoError(t, db.AddEntry(CatalogEntry{ID: "a", StoredPath: stored, MetadataPath: metadata, ImportTimestamp: time.Now(), Format: "json"}))
	require.NoError(t, db.AddEntry(CatalogEntry{ID: "ext", StoredPath: external, ImportTimestamp: time.Now(), Format: "json"}))

	rawStored, rawMetadata := rawPaths(t, db, "a")
	assert.Equal(t, "data/raw/2026/a.json", rawStored)
	assert.Equal(t, "data/metadata/a.meta", rawMetadata)
	rawExternal, rawEmpty := rawPaths(t, db, "ext")
	assert.Equal(t, external, rawExternal, "a path outside the root stays absolute")
	assert.Equal(t, "", rawEmpty)

	entry, err := db.GetEntry("a")
	require.NoError(t, err)
	assert.Equal(t, stored, entry.StoredPath)
	assert.Equal(t, metadata, entry.MetadataPath)
	ext, err := db.GetEntry("ext")
	require.NoError(t, err)
	assert.Equal(t, external, ext.StoredPath)
	assert.Equal(t, "", ext.MetadataPath)

	moved := filepath.Join(root, "data", "raw", "2026", "b.json")
	entry.StoredPath = moved
	require.NoError(t, db.UpdateEntry(*entry))
	rawStored, _ = rawPaths(t, db, "a")
	assert.Equal(t, "data/raw/2026/b.json", rawStored)

	require.NoError(t, db.WithCatalogTx(func(tx *CatalogTx) error {
		got, err := tx.GetEntry("a")
		require.NoError(t, err)
		assert.Equal(t, moved, got.StoredPath)
		return nil
	}))
}

// copyTree copies a workspace directory, as a user copies ~/.pudl.
func copyTree(t *testing.T, from, to string) {
	t.Helper()
	require.NoError(t, filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, body, 0o600)
	}))
}

func TestCopiedWorkspaceReadsAndCleansItsOwnPayloads(t *testing.T) {
	original := filepath.Join(t.TempDir(), "original")
	db, err := NewCatalogDB(original)
	require.NoError(t, err)
	raw := filepath.Join(original, "data", "raw")
	base := time.Now().Add(-10 * time.Hour)
	seedSnapshot(t, db, snapshotFor("snap_1", "m", SnapshotSourceMuObserve, base), raw, "rec_1")
	seedSnapshot(t, db, snapshotFor("snap_2", "m", SnapshotSourceMuObserve, base.Add(time.Hour)), raw, "rec_2")
	meta := filepath.Join(original, "data", "metadata", "doc.meta")
	doc := filepath.Join(original, "data", "raw", "doc.json")
	writeArtifact(t, doc, `{"doc":true}`)
	writeArtifact(t, meta, `{"id":"doc"}`)
	require.NoError(t, db.AddEntry(CatalogEntry{ID: "doc", StoredPath: doc, MetadataPath: meta, ImportTimestamp: time.Now(), Format: "json"}))
	require.NoError(t, db.Close())

	copied := filepath.Join(t.TempDir(), "copy")
	copyTree(t, original, copied)
	// The copy's payloads differ, so a read of the original's file shows.
	writeArtifact(t, filepath.Join(copied, "data", "raw", "rec_1.json"), `{"name":"copy"}`)

	cp, err := NewCatalogDB(copied)
	require.NoError(t, err)
	defer cp.Close()
	entry, err := cp.GetEntry("rec_1")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(copied, "data", "raw", "rec_1.json"), entry.StoredPath)
	body, err := os.ReadFile(entry.StoredPath)
	require.NoError(t, err)
	assert.Equal(t, `{"name":"copy"}`, string(body))

	// Prune in the copy removes the copy's file and leaves the original's.
	result, err := cp.PruneObserveSnapshots(PruneOptions{Model: "m", Keep: 1, OlderThan: time.Now(), DataDir: filepath.Join(copied, "data")})
	require.NoError(t, err)
	assert.Equal(t, []string{"snap_1"}, result.Snapshots)
	assert.Equal(t, 1, result.FilesRemoved)
	assert.Empty(t, result.FilesSkipped)
	_, err = os.Stat(filepath.Join(copied, "data", "raw", "rec_1.json"))
	assert.True(t, os.IsNotExist(err), "prune removes the copy's own payload")
	_, err = os.Stat(filepath.Join(original, "data", "raw", "rec_1.json"))
	assert.NoError(t, err, "prune leaves the original's payload")

	// Delete in the copy cleans the copy's files.
	plan, err := cp.DeleteEntriesAtomic("doc", false)
	require.NoError(t, err)
	for _, path := range []string{plan.Entry.StoredPath, plan.Entry.MetadataPath} {
		require.True(t, strings.HasPrefix(path, copied+string(filepath.Separator)), path)
		removed, err := cp.RemoveCommittedOrphan(path)
		require.NoError(t, err)
		assert.True(t, removed, path)
	}
	_, err = os.Stat(filepath.Join(original, "data", "raw", "doc.json"))
	assert.NoError(t, err, "delete leaves the original's payload")
}

func TestOrphanCleanupCountsAbsoluteRowsInsideTheRoot(t *testing.T) {
	root := t.TempDir()
	db, err := NewCatalogDB(root)
	require.NoError(t, err)
	defer db.Close()
	path := filepath.Join(root, "data", "raw", "kept.json")
	writeArtifact(t, path, `{}`)
	_, err = db.DB().Exec(`INSERT INTO catalog_entries (id, stored_path, metadata_path, import_timestamp, format, origin, schema, confidence, record_count, size_bytes, created_at, updated_at)
		VALUES ('legacy', ?, '', ?, 'json', 'o', 's', 1, 1, 2, ?, ?)`, path, formatCatalogTime(time.Now()), formatCatalogTime(time.Now()), formatCatalogTime(time.Now()))
	require.NoError(t, err)
	removed, err := db.RemoveCommittedOrphan(path)
	require.NoError(t, err)
	assert.False(t, removed, "a legacy absolute row still references the file")
	referenced, err := db.IsArtifactReferenced(path)
	require.NoError(t, err)
	assert.True(t, referenced)
}

// rerunPathMigration forgets migration 29 and reopens the catalog, so the
// migration runs again on the rows as they are.
func rerunPathMigration(t *testing.T, db *CatalogDB, root string) *CatalogDB {
	t.Helper()
	_, err := db.DB().Exec(`DELETE FROM schema_migrations WHERE version = 29`)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	reopened, err := NewCatalogDB(root)
	require.NoError(t, err)
	return reopened
}

func TestRelativePathMigrationIsIdempotentAndKeepsForeignPaths(t *testing.T) {
	var warnings bytes.Buffer
	previous := pathMigrationWarnings
	pathMigrationWarnings = &warnings
	t.Cleanup(func() { pathMigrationWarnings = previous })

	root := t.TempDir()
	db, err := NewCatalogDB(root)
	require.NoError(t, err)
	inside := filepath.Join(root, "data", "raw", "inside.json")
	// A row copied from another workspace whose file exists in this one.
	writeArtifact(t, filepath.Join(root, "data", "raw", "2026", "copied.json"), `{}`)
	writeArtifact(t, filepath.Join(root, "data", "metadata", "copied.meta"), `{}`)
	elsewhere := filepath.Join(t.TempDir(), "other.pudl")
	copiedRaw := filepath.Join(elsewhere, "data", "raw", "2026", "copied.json")
	copiedMeta := filepath.Join(elsewhere, "data", "metadata", "copied.meta")
	// A foreign row: the file is not in this workspace.
	foreign := filepath.Join(elsewhere, "data", "raw", "missing.json")
	now := formatCatalogTime(time.Now())
	for _, row := range [][3]string{
		{"inside", inside, ""},
		{"copied", copiedRaw, copiedMeta},
		{"foreign", foreign, ""},
		{"relative", "data/raw/rel.json", "data/metadata/rel.meta"},
	} {
		_, err := db.DB().Exec(`INSERT INTO catalog_entries (id, stored_path, metadata_path, import_timestamp, format, origin, schema, confidence, record_count, size_bytes, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'json', 'o', 's', 1, 1, 2, ?, ?)`, row[0], row[1], row[2], now, now, now)
		require.NoError(t, err)
	}

	want := map[string][2]string{
		"inside":   {"data/raw/inside.json", ""},
		"copied":   {"data/raw/2026/copied.json", "data/metadata/copied.meta"},
		"foreign":  {foreign, ""},
		"relative": {"data/raw/rel.json", "data/metadata/rel.meta"},
	}
	for run := 1; run <= 2; run++ {
		warnings.Reset()
		db = rerunPathMigration(t, db, root)
		for id, paths := range want {
			stored, metadata := rawPaths(t, db, id)
			assert.Equal(t, paths[0], stored, "run %d: %s stored_path", run, id)
			assert.Equal(t, paths[1], metadata, "run %d: %s metadata_path", run, id)
		}
		assert.Equal(t, 1, strings.Count(warnings.String(), "warning:"), "run %d: one warning", run)
		assert.Contains(t, warnings.String(), foreign)
	}
	entry, err := db.GetEntry("foreign")
	require.NoError(t, err)
	assert.Equal(t, foreign, entry.StoredPath, "a foreign absolute path reads back unchanged")
	copiedEntry, err := db.GetEntry("copied")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(root, "data", "raw", "2026", "copied.json"), copiedEntry.StoredPath)
	require.NoError(t, db.Close())
}
