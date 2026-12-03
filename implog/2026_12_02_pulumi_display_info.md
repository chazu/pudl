# Pulumi pack: display info for both types (2026-12-02)

`pulumi.#Stack` and `pulumi.#Resource` are `member_only`, and declared no
`graph: display`. With their records in the catalog, `pudl doctor` and
`pudl graph vocab` reported "has no display info" for `pulumi.stack` and
`pulumi.resource`.

Both schemas now declare display info (`STACK` "Pulumi stack", `PUL`
"Pulumi resource", class `logical`). The records still draw no node of
their own. No public API change.

Test: `TestPulumiPackTypesHaveDisplayInfo` (`cmd/pulumi_pack_doctor_test.go`).
