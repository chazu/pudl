package exports

import (
	"list"
	"strings"
)

// The pulumi-import-new-components export: the pulumi-import file, plus a
// new component instance for each set of unmanaged resources that fits a
// component shape of the hinted stack. See
// docs/design/2026-12-02-iac-import-plan.md, section 6.
//
//	pudl export rows pulumi-import-new-components stack=<org>/<project>/<stack> --out FILE
//
// A new instance is one entry {type, name, component: true} with no id. Its
// children set parent to its name. The export never guesses: a partial
// match, a name that does not fit and a match that competes with another
// one go to lists in the summary, and those resources stay flat. pudl
// writes no program code.
//
// No entry sets remote. State does not show whether a component type comes
// from a provider package: the record of a component is the same in both
// cases.
exports: "pulumi-import-new-components": {
	query:  "pulumi_import_row"
	format: "json"
	with: {containers: "iac_container", shapes: "pulumi_component_shape", details: "iac_import_detail"}
	freshness: {schemas: ["pulumi.#Resource"], max_lag: "24h"}
	shape: {
		in: _
		with: {containers: _, shapes: _, details: _}
		let set = _pulumiImportRows & {rows: in, details: with.details}
		let match = _pulumiComponentMatch & {
			rows:       in
			entries:    set.entries
			sameName:   set.sameName
			containers: with.containers
			shapes:     with.shapes
		}
		let typeOf = {for e in set.entries {(e.resource_id): e.type}}
		let stacks = {for m in match.used {(m.stack): true}}

		// The file: each new instance, then every resource. A child of a
		// new instance also holds parent.
		out: resources: list.Concat([
			[for m in match.used {type: m.type, name: m.name, component: true}],
			[for e in set.entries {
				type: e.type
				name: e.name
				id:   e.id
				if match.parentOf[e.resource_id] != _|_ {parent: match.parentOf[e.resource_id]}
			}],
		])

		summary: list.Concat([
			["\(len(set.entries)) resource(s) in the file, and \(len(match.used)) new component instance(s) that hold \(len(match.parentOf)) of them. The other resources are flat, at the stack root. No provider, no version."],
			set.lines.byType,
			[if len(match.used) > 0 {"New component instances (component type, then the children):"}],
			list.FlattenN([for m in match.used {[
				"  \(m.name): \(m.type) (stack \(m.stack), shape seen in \(m.instances) instances)",
				for id in m.ids {"    \(set.nameOf[id]) (\(typeOf[id]))"},
			]}], 1),
			[if len(match.notUsed) > 0 {"Full matches that the file does not use (the resources are flat):"}],
			list.FlattenN([for m in match.notUsed {[
				"  \(m.name): \(m.type): \(m.reason)",
				"    \(strings.Join([for id in m.ids {set.nameOf[id]}], ", "))",
			]}], 1),
			[if len(match.partial) > 0 {"Partial matches (the resources are flat):"}],
			list.FlattenN([for m in match.partial {[
				"  \(m.name): \(m.type) (shape seen in \(m.instances) instance(s)): found \(strings.Join(m.found, ", "))",
				for s in m.missing {"    no resource for \(s)"},
				for s in m.several {"    more than one resource for \(s)"},
			]}], 1),
			[if len(match.mismatch) > 0 {"Names that fit no component child (the resources are flat):"}],
			[for r in match.mismatch {"  \(r.name) (\(r.type)): a child is \(strings.Join(r.expected, ", or "))"}],
			[if len(stacks) > 1 {"The new instances follow \(len(stacks)) stacks (\(strings.Join(list.SortStrings([for s, _ in stacks {s}]), ", "))). An import takes one stack: write one file for each stack with stack=<name>."}],
			set.lines.hints,
			set.lines.readBy,
			set.lines.noMapping,
			set.lines.noDetail,
			set.lines.preview,
			[if len(match.used) > 0 {"No entry sets remote: state does not show whether a component type comes from a provider package."}],
			[if len(match.used) > 0 {"After the import, write each component call in the program by hand, with the instance name from this file. pudl writes no program code."}],
			[if len(set.entries) > 0 {"Next: pulumi import --file {out} --stack <stack> --generate-code=false"}],
		])
	}
}
