# Stop using the deprecated cue.Value.Context

**Date**: 2026-12-18
**Type**: Refactor (tracker task pudl-cf87)
**Status**: Complete

## Summary

CUE v0.17 deprecated `cue.Value.Context`. The packages inference, policy,
validator and systemmodel no longer call it. The staticcheck SA1019
exclusion for it is gone from `.golangci.yml`.

## How each package gets its context

1. validator: `CUEModuleLoader.Context()` returns the loader's context.
   `LoadSchemaSet` records it per schema in `SchemaSet.Contexts`.
   `ChainValidator` compiles record data in that context. A `MatchRule`
   keeps the context that built its constraint (`decodeMatch` takes it).
2. inference: `SchemaInferrer` keeps `SchemaSet.Contexts`. `unifyError`
   takes the schema's context as an argument.
3. policy: `policy.Source` has a new method `GetSchemaContext`. Each chain
   member keeps the context of its schema. Record compiles and the
   annotation check use it.
4. systemmodel: `NewTemplate` takes the context that built the value. Its
   callers (`ResolveTemplateIn`, `cmd/model_list.go`) pass the shared
   loader's context. `fillIn` passes the JSON expression to `FillPath`,
   which builds it in the transform value's own context.

Schemas from different search paths still use different contexts. Data
compiled for a schema always uses that schema's loader context.

## Public API

Internal packages only:

- `func (*validator.CUEModuleLoader) Context() *cue.Context`
- `validator.SchemaSet.Contexts map[string]*cue.Context`
- `func (*inference.SchemaInferrer) GetSchemaContext(name string) (*cue.Context, bool)`
- `policy.Source` adds `GetSchemaContext(name string) (*cue.Context, bool)`
- `systemmodel.NewTemplate(ctx *cue.Context, value cue.Value, origin TemplateOrigin)`

## Checks

`make test`, `go vet ./...` and `make lint` pass. Lint reports only the
earlier errcheck issue in `internal/populate/http.go:222`. The transform
benchmarks are about 15% faster.
