# pudl-s8x: catalog payload paths relative to the workspace

**Date**: 2026-12-18
**Type**: Bug fix (follow-up to `implog/2026_11_04_catalog_commands_resolved_workspace.md`)

## Problem

Catalog rows stored absolute `stored_path` and `metadata_path` values. A
copied workspace therefore read the payloads of the original. Delete and
prune in the copy refused to clean those files ("refusing artifact cleanup
outside workspace"), so the copy's own files stayed as orphans.

## Fix

Rows store both paths relative to the pudl root, as slash-separated paths
such as `data/raw/2026/x.json`. `CatalogDB` converts at its boundary
(`internal/database/catalog_paths.go`):

- On write, `AddEntry`, `UpdateEntry`, `CatalogTx.AddEntry` and
  `CatalogTx.RekeyScrubbedEntry` make a path inside the root relative. A path
  outside the root (for example an external data directory) stays absolute.
- On read, `scanEntry` resolves a relative path against the root. Absolute
  paths pass through. Callers see absolute paths only, so the code outside
  `internal/database` did not change, except the bundle.
- `CatalogDB` and `CatalogTx` carry the absolute root. The executor-level
  helpers (`getEntryIn`, `addEntryIn`, `findByContentHashIn`,
  `currentResourceEntriesIn`, `entriesNeedingProjectionIn`, `runCatalogTx`)
  take it as a parameter.
- Orphan cleanup (`RemoveCommittedOrphan`) and `IsArtifactReferenced` compare
  resolved paths: they match the relative form and the absolute form of the
  path. Prune resolves the stored paths that `deleteSnapshotIn` returns
  before it checks and removes the files.

Migration 29 (`relative_payload_paths`,
`internal/database/catalog_paths_migration.go`) rewrites existing rows:

- An absolute path inside the root becomes relative.
- An absolute path outside the root becomes relative when its
  `data/raw/...` or `data/metadata/...` suffix names a file under this root.
  This recovers a catalog copied before the migration ran.
- Other absolute paths stay unchanged. One warning on stderr gives their
  count and the first path.
- Relative rows are skipped, so a second run changes nothing.

Bundles: capture opens the staged catalog copy with
`OpenCatalogDBReadOnlyWithRoot(stage, root)`, so its relative rows resolve
against the captured workspace. Restore resolves against the manifest's
original root, and writes the root-relative form to the rows and to any
`stored_path`/`metadata_path` keys in `.meta` files.

`.meta` files: the current importer does not write `stored_path` or
`metadata_path` into `.meta` files, and no reader takes a path from them.
Only the bundle restore rewrites those keys in old `.meta` files, and it now
writes the relative form. Old `.meta` files with absolute values still load.

## API changes (internal)

- `database.OpenCatalogDBReadOnlyWithRoot(configDir, root string) (*CatalogDB, error)`
- Migration 29 `relative_payload_paths`; `LatestMigrationVersion()` is 29.

No public (`pkg/`) API changed.

## Tests

`internal/database/catalog_paths_test.go`:

- `TestCatalogPathsRoundTripThroughRelativeStorage`: SQLite holds the
  relative form, reads return absolute paths, external paths stay absolute.
- `TestCopiedWorkspaceReadsAndCleansItsOwnPayloads`: copy a workspace
  directory, open the copy; reads, prune and delete use the copy's files and
  leave the original's files.
- `TestOrphanCleanupCountsAbsoluteRowsInsideTheRoot`: a legacy absolute row
  still protects its file.
- `TestRelativePathMigrationIsIdempotentAndKeepsForeignPaths`: two runs give
  the same rows; a foreign absolute path stays and gives one warning.

`internal/importer/meta_absolute_paths_test.go`: an old `.meta` file with
absolute paths still loads. `internal/bundle/bundle_test.go` now expects the
relative form in a restored `.meta` file.
