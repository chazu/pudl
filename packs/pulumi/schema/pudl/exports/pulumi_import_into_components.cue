package exports

import (
	"list"
	"regexp"
	"strings"
)

// The pulumi-import-into-components export: the pulumi-import file, plus a
// parent for each resource that has one component hint. See
// docs/design/2026-12-02-iac-import-plan.md, section 6.
//
//	pudl export rows pulumi-import-into-components stack=<org>/<project>/<stack> --out FILE
//
// A component hint (iac_component_hint) counts when its stack is a stack
// hint of the resource in the selected rows. A resource with one such
// component gets parent, and the nameTable maps that name to the
// component's URN from state. A resource with no hint, or with several,
// stays flat. pudl never chooses between components.
exports: "pulumi-import-into-components": {
	query:  "pulumi_import_row"
	format: "json"
	with: {hints: "iac_component_hint", details: "iac_import_detail"}
	freshness: {schemas: ["pulumi.#Resource"], max_lag: "24h"}
	shape: {
		in: _
		with: {hints: _, details: _}
		let set = _pulumiImportRows & {rows: in, details: with.details}

		// resource_id to its stack hints, then to the components of those
		// stacks that hold a resource in the same container.
		let stacksOf = {for r in in if r.stack != "" {(r.resource_id): (r.stack): true}}
		let hintsOf = {for h in with.hints if stacksOf[h.resource_id] != _|_ if stacksOf[h.resource_id][h.stack] != _|_ {
			(h.resource_id): (h.component_urn): h.stack
		}}
		let parentOf = {for e in set.entries if hintsOf[e.resource_id] != _|_ if len(hintsOf[e.resource_id]) == 1 {
			for urn, _ in hintsOf[e.resource_id] {(e.resource_id): urn}
		}}
		let several = [for e in set.entries if hintsOf[e.resource_id] != _|_ if len(hintsOf[e.resource_id]) > 1 {
			name: e.name
			urns: list.SortStrings([for urn, _ in hintsOf[e.resource_id] {urn}])
		}]

		// The components in use, each with its stack and its new children.
		let used = {for e in set.entries if parentOf[e.resource_id] != _|_ {
			(parentOf[e.resource_id]): {
				stack: hintsOf[e.resource_id][parentOf[e.resource_id]]
				children: (e.name): true
			}
		}}
		// A nameTable name: the component's own name and "__parent". No
		// resource name holds "__". Components that share a name get a
		// number each.
		let comps = list.SortStrings([for urn, _ in used {urn}])
		let label = {for urn in comps {(urn): (_pulumiImportName & {from: regexp.ReplaceAll("^.*::", urn, "")}).out}}
		let sameLabel = {for urn in comps {(label[urn]): (urn): true}}
		let keyOf = {for urn in comps {
			let same = [for u, _ in sameLabel[label[urn]] {u}]
			(urn): [
				if len(same) == 1 {"\(label[urn])__parent"},
				for n, u in same if u == urn {"\(label[urn])__parent_\(n+1)"},
			][0]
		}}
		let stacks = {for urn in comps {(used[urn].stack): true}}

		// The file. An entry with a component hint also holds parent. The
		// nameTable is in the file only when an entry needs it.
		out: {
			if len(comps) > 0 {nameTable: {for urn in comps {(keyOf[urn]): urn}}}
			resources: [for e in set.entries {
				type: e.type
				name: e.name
				id:   e.id
				if parentOf[e.resource_id] != _|_ {parent: keyOf[parentOf[e.resource_id]]}
			}]
		}

		summary: list.Concat([
			["\(len(set.entries)) resource(s) in the file. \(len(parentOf)) have a parent: a component that the stack holds. The others are flat, at the stack root. No provider, no version."],
			set.lines.byType,
			[if len(comps) > 0 {"Parents (the nameTable holds the URN of each component):"}],
			list.FlattenN([for urn in comps {[
				"  \(keyOf[urn]): \(urn) (stack \(used[urn].stack)): \(len(used[urn].children))",
				for name, _ in used[urn].children {"    \(name)"},
			]}], 1),
			[if len(several) > 0 {"Several component hints (\(len(several)) resource(s), flat: pudl does not choose a component):"}],
			list.FlattenN([for r in several {["  \(r.name):", for urn in r.urns {"    \(urn)"}]}], 1),
			[if len(stacks) > 1 {"The parents are in \(len(stacks)) stacks (\(strings.Join(list.SortStrings([for s, _ in stacks {s}]), ", "))). An import takes one stack: write one file for each stack with stack=<name>."}],
			set.lines.hints,
			set.lines.readBy,
			set.lines.noMapping,
			set.lines.noDetail,
			set.lines.preview,
			[if len(comps) > 0 {"After the import, declare each child inside its component by hand, with the name from this file. pudl writes no program code."}],
			[if len(set.entries) > 0 {"Next: pulumi import --file {out} --stack <stack> --generate-code=false"}],
		])
	}
}
