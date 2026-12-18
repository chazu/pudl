package database

import (
	"path/filepath"
	"strings"
)

// Catalog rows store stored_path and metadata_path relative to the workspace
// root, as slash-separated paths such as "data/raw/2026/x.json". A copied
// workspace then reads its own payloads, not the payloads of the original.
//
// CatalogDB converts at its boundary. It makes a path relative when it writes a
// row, and it resolves the path against its root when it reads a row. Callers
// see absolute paths only. An absolute path outside the root (for example an
// external data directory) is stored and returned unchanged.

// absoluteRoot returns the absolute form of a workspace root.
func absoluteRoot(configDir string) string {
	if configDir == "" {
		return ""
	}
	if abs, err := filepath.Abs(configDir); err == nil {
		return abs
	}
	return configDir
}

// toStoredPath converts an in-memory path into its stored form: relative to
// root when the path is inside root, otherwise unchanged.
func toStoredPath(root, path string) string {
	if path == "" || root == "" {
		return path
	}
	absolute := path
	if !filepath.IsAbs(absolute) {
		abs, err := filepath.Abs(absolute)
		if err != nil {
			return path
		}
		absolute = abs
	}
	rel, ok := insideRoot(root, absolute)
	if !ok {
		return path
	}
	return rel
}

// insideRoot returns the slash-separated path of absolute relative to root
// when absolute is strictly inside root.
func insideRoot(root, absolute string) (string, bool) {
	rel, err := filepath.Rel(root, filepath.Clean(absolute))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// fromStoredPath resolves a stored path against root. Absolute stored paths
// (rows the migration left alone) pass through unchanged.
func fromStoredPath(root, stored string) string {
	if stored == "" || root == "" || filepath.IsAbs(stored) {
		return stored
	}
	return filepath.Join(root, filepath.FromSlash(stored))
}

// storedPathForms returns every stored form that can name path in this
// catalog: the root-relative form and the absolute form. Reference checks
// match either, so a row that still holds an absolute path inside the root
// still counts as a reference.
func storedPathForms(root, path string) (string, string) {
	stored := toStoredPath(root, path)
	return stored, fromStoredPath(root, stored)
}

// resolveEntryPaths converts a scanned row's stored paths to absolute paths.
func resolveEntryPaths(root string, entry *CatalogEntry) {
	entry.StoredPath = fromStoredPath(root, entry.StoredPath)
	entry.MetadataPath = fromStoredPath(root, entry.MetadataPath)
}
