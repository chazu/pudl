# Link Kubernetes Nodes to GCE instances and EC2 by providerID

**Date**: 2026-12-18
**Type**: Feature (tracker task pudl-0qh)
**Status**: Complete

## Summary

A Kubernetes Node's `spec.providerID` names its VM. A Node and that VM now
group as one resource in `pudl graph export`, `pudl ui` and `pudl show`.

## Public API

- `_pudl.graph` and `_pudl.same_resource` values take `match`: a regular
  expression with exactly one capture group. The value is the group's text.
  A value that does not match yields nothing, so a key with that part is
  not made. `trim_prefix`, `last_segment` and `prepend` apply after
  `match`. A bad pattern, or a pattern without exactly one group, is a load
  error.
- Go: `graphspec.Value.Match *regexp.Regexp`. `sameresource.Spec.Canonical`
  adds `;match=<pattern>` only when a part sets `match`, so the
  fingerprints of existing specs do not change.
- Built-in kind `cloud.vm` ("Cloud VM") in
  `internal/importer/bootstrap/pudl/rules/same_resource.cue`.

## Keys

| Schema | Key parts |
| --- | --- |
| `k8s.#Node` (`gce://project/zone/name`) | `project`, `zone`, `name` |
| `gcp.#ComputeInstance` | `project`, last segment of `zone`, `name` |
| `k8s.#Node` (`aws:///zone/i-...`) | `zone`, `instance_id` |
| `aws.#EC2Instance` | `Placement.AvailabilityZone`, `InstanceId` |

GCE and EC2 keys have different part names, so they never collide. The
built-in `pudl/aws.#Instance` (normalized shape, no zone) has no key.

## Tests

- `internal/graphspec`: `match` keeps the group, trims and prepends after
  it, rejects bad patterns.
- `internal/sameresource`: one field split into three parts; no key for an
  unknown provider or a malformed ID; `Canonical` changes with `match`.
- `cmd/k8s_pack_node_vm_test.go`: with the GCP, AWS and Kubernetes packs,
  a GCE node and an EC2 node each group with their fixture VM; a node on
  another provider stays alone.
