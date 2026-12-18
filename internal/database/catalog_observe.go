package database

import (
	"database/sql"
	"fmt"

	"github.com/chazu/pudl/internal/errors"
)

// GetLatestObserve returns the most recent observe entry for a target.
func (c *CatalogDB) GetLatestObserve(targetName string) (*CatalogEntry, error) {
	selectSQL := `
	SELECT ` + entrySelect("catalog_entries") + `
	FROM catalog_entries
	WHERE entry_type = 'observe' AND target = ?
	ORDER BY import_timestamp DESC
	LIMIT 1`

	entry, err := scanEntry(c.db.QueryRow(selectSQL, targetName), c.root)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, errors.WrapError(errors.ErrCodeDatabaseError,
			fmt.Sprintf("Failed to get latest observe for %s", targetName), err)
	}

	return entry, nil
}

// GetLatestObserveByOrigin returns the most recent observe entry for a target
// filtered by origin.
func (c *CatalogDB) GetLatestObserveByOrigin(targetName, origin string) (*CatalogEntry, error) {
	selectSQL := `
	SELECT ` + entrySelect("catalog_entries") + `
	FROM catalog_entries
	WHERE entry_type = 'observe' AND target = ? AND origin = ?
	ORDER BY import_timestamp DESC
	LIMIT 1`

	entry, err := scanEntry(c.db.QueryRow(selectSQL, targetName, origin), c.root)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, errors.WrapError(errors.ErrCodeDatabaseError,
			fmt.Sprintf("Failed to get latest observe by origin for %s", targetName), err)
	}

	return entry, nil
}
