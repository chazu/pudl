package database

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// pathMigrationWarnings receives the warning about absolute paths that the
// relative-path migration leaves alone. Tests replace it.
var pathMigrationWarnings io.Writer = os.Stderr

// relativizePayloadPaths is migration 29. It rewrites absolute stored_path and
// metadata_path values to the root-relative form (see catalog_paths.go).
//
// A path inside this root becomes relative. A path outside this root becomes
// relative when its data/raw/... or data/metadata/... suffix names a file that
// exists under this root: that is a catalog copied from another workspace,
// whose rows still name the original. Every other absolute path (an external
// data directory, or a file this copy does not have) stays unchanged, and one
// warning reports them. Relative rows are skipped, so a second run changes
// nothing.
func (c *CatalogDB) relativizePayloadPaths() error {
	changed, foreign, err := c.planPathMigration()
	if err != nil {
		return err
	}
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	for _, r := range changed {
		if _, err := tx.Exec(`UPDATE catalog_entries SET stored_path = ?, metadata_path = ? WHERE id = ?`,
			r.stored, r.metadata, r.id); err != nil {
			return fmt.Errorf("rewrite paths of %s: %w", r.id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if len(foreign) > 0 {
		fmt.Fprintf(pathMigrationWarnings,
			"warning: catalog %s: %d payload paths are outside this workspace and stay absolute (first: %s)\n",
			c.root, len(foreign), foreign[0])
	}
	return nil
}

// migratedRow is one row whose paths migration 29 rewrites.
type migratedRow struct{ id, stored, metadata string }

// planPathMigration reads every row and returns the rows to rewrite and the
// foreign absolute paths that stay unchanged.
func (c *CatalogDB) planPathMigration() ([]migratedRow, []string, error) {
	rows, err := c.db.Query(`SELECT id, stored_path, metadata_path FROM catalog_entries`)
	if err != nil {
		return nil, nil, fmt.Errorf("read catalog paths: %w", err)
	}
	defer rows.Close()
	var changed []migratedRow
	var foreign []string
	for rows.Next() {
		var r migratedRow
		if err := rows.Scan(&r.id, &r.stored, &r.metadata); err != nil {
			return nil, nil, fmt.Errorf("scan catalog paths: %w", err)
		}
		stored, storedForeign := c.migratedPath(r.stored)
		metadata, metadataForeign := c.migratedPath(r.metadata)
		if storedForeign {
			foreign = append(foreign, r.stored)
		}
		if metadataForeign {
			foreign = append(foreign, r.metadata)
		}
		if stored != r.stored || metadata != r.metadata {
			changed = append(changed, migratedRow{r.id, stored, metadata})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("read catalog paths: %w", err)
	}
	return changed, foreign, nil
}

// migratedPath returns the stored form of one path for migration 29, and
// whether the path is a foreign absolute path that stays unchanged.
func (c *CatalogDB) migratedPath(path string) (string, bool) {
	if path == "" || !filepath.IsAbs(path) {
		return path, false
	}
	if rel, ok := insideRoot(c.root, path); ok {
		return rel, false
	}
	if rel, ok := c.localArtifactSuffix(path); ok {
		return rel, false
	}
	return path, true
}

// localArtifactSuffix finds a data/raw/... or data/metadata/... suffix of path
// whose file exists under this root. It tries the shortest suffix first.
func (c *CatalogDB) localArtifactSuffix(path string) (string, bool) {
	parts := strings.Split(filepath.ToSlash(filepath.Clean(path)), "/")
	for i := len(parts) - 3; i >= 0; i-- {
		if parts[i] != "data" || (parts[i+1] != "raw" && parts[i+1] != "metadata") {
			continue
		}
		rel := strings.Join(parts[i:], "/")
		info, err := os.Stat(filepath.Join(c.root, filepath.FromSlash(rel)))
		if err == nil && !info.IsDir() {
			return rel, true
		}
	}
	return "", false
}
