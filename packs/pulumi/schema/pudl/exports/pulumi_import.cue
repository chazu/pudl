package exports

import "list"

// The pulumi-import export: a bulk import file for `pulumi import --file`
// from the resources that no stack manages. pudl writes the file and runs
// nothing. See docs/design/2026-12-02-iac-import-plan.md, sections 4 to 6.
//
//	pudl export rows pulumi-import stack=<org>/<project>/<stack> --out FILE
//
// Every entry is flat. pulumi-import-into-components
// (pulumi_import_into_components.cue) also sets a parent.
exports: "pulumi-import": {
	query:  "pulumi_import_row"
	format: "json"
	// Stale Pulumi data makes a managed resource read as unmanaged, and an
	// import then gives it two owners.
	with: details: "iac_import_detail"
	freshness: {schemas: ["pulumi.#Resource"], max_lag: "24h"}
	shape: {
		in: _
		with: details: _
		let set = _pulumiImportRows & {rows: in, details: with.details}

		// The file. Each entry holds a type, a name and an ID, and nothing
		// else: no parent and no provider (the entries are flat), and never
		// a version, so the target stack's own provider decides.
		out: resources: [for e in set.entries {type: e.type, name: e.name, id: e.id}]

		summary: list.Concat([
			["\(len(set.entries)) resource(s) in the file. Each entry is flat, at the stack root: no parent, no provider, no version."],
			set.lines.byType,
			set.lines.hints,
			set.lines.readBy,
			set.lines.noMapping,
			set.lines.noDetail,
			set.lines.preview,
			[if len(set.entries) > 0 {"Next: pulumi import --file {out} --stack <stack>"}],
		])
	}
}
