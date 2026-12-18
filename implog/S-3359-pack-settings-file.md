# Top-level settings.cue for pack settings

**Date**: 2026-12-18
**Type**: Feature (tracker task pudl-bcm2)
**Status**: Complete

## Summary

`pudl init` (workspace and `--global`) and `pudl pack install` write
`schema/settings.cue` when it is missing. The file is in CUE package
`models` and has comments only: it lists example settings of each pack and
sets no values. pudl never replaces an existing file. The file mode is 0600.

CUE adds a `package models` file in an ancestor directory of
`schema/models` to that package, so the models of every pack read the
settings in this one file. `TestPackSettingsFile` (cmd/pack_settings_test.go)
resolves a GCP model with a setting from `settings.cue` and another from a
per-pack `models/gcp_settings.cue`. Both apply.

New `.gitignore` files keep the settings out of Git: a workspace's
`.pudl/.gitignore` lists `schema/settings.cue`, and the global schema
repository's `.gitignore` lists `settings.cue`. pudl does not change an
existing `.gitignore`.

`pudl doctor` has a new health check, "Pack Settings". It warns when
`settings.cue` and a `schema/models/*_settings.cue` file that no pack ships
set the same field.

The gcp, aws and pulumi READMEs and the settings comments in
`gcp_pack.cue`, `aws_pack.cue` and `pulumi_pack.cue` now name
`.pudl/schema/settings.cue`. Per-pack files such as
`models/gcp_settings.cue` still work.

## Public API

- `internal/packsettings`: `FileName` ("settings.cue") and
  `Ensure(schemaDir string) (bool, error)`, which writes the file when it
  is missing and reports whether it wrote it.
- `internal/doctor`: `CheckPackSettingsAt(schemaPath string) *CheckResult`.
- `internal/packs.Install` also calls `packsettings.Ensure` on
  `<root>/schema`.
