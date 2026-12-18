# Upgrade CUE to v0.18.1

**Date**: 2026-12-18
**Type**: Dependency upgrade
**Status**: Complete

## Summary

`cuelang.org/go` goes from v0.16.0 to v0.18.1. `go mod tidy` also raised
some indirect modules (apd, ociregistry, go-internal, x/net, x/sys and others).

## Breaking changes found

1. Strict embedding (language v0.18.0). A struct that embeds a closed value
   is closed to that value's fields. `#CommandObserve` in
   `internal/systemmodel/schema.cue` embedded `#CommandSource` and declared
   `schema`, `allow_schema_fallback` and `fallback` beside it. Under
   `CompileString` (latest language version) every command populate with
   those fields failed with "field not allowed", and the populate
   disjunction became empty.
   Fix: `#CommandObserve` embeds the open hidden struct `_commandSource`,
   and `#CommandSource: _commandSource` keeps the closed definition for
   `fallback.observe`. The schema is valid at language v0.16.0 and v0.18.0.
2. `cue.Value.Context` is deprecated (v0.17.0). staticcheck SA1019 flags
   the call sites. A narrow exclusion in `.golangci.yml` keeps lint at its
   earlier result. Moving the call sites to their own contexts is follow-up
   work.

No Go API removal affected pudl: `go build` and `go vet` passed without
code changes. No golden file changed.

## Language version decision

`internal/init/init.go` and `internal/repo/init.go` write
`language: version: "v0.16.0"`. They stay at v0.16.0. Production loads
schemas and packs with `cue/load` inside that module, so their semantics
do not change. A raise to v0.18.0 would turn on strict embedding for user
schemas and packs (for example `sm.#SystemModel` and `_#ArgoSpec`
embedded beside other fields), and needs its own migration.

## Public API

No change.
