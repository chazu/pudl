package exports

import (
	"encoding/json"
	"list"
	"strings"
)

// _pulumiImportRows turns pulumi_import_row rows into the parts that every
// pulumi-import export shares: the file entries, and the summary lines.
//
//	rows      the rows of pulumi_import_row
//	details   the rows of iac_import_detail: the parent ID and a readable
//	          name for a resource whose key holds only its own ID
//	entries   one {type, id, name, base, resource_id} per mapped resource.
//	          name is unique in the file. base is the name before a number
//	          was added
//	unmapped  the resources whose schema has no _pulumiImport entry
//	detailless  the resources whose entry needs a detail row that is absent
//	nameOf    resource_id to name
//	sameName  base name to the resource_ids that share it
//	lines     summary lines, in groups
_pulumiImportRows: {
	rows: _
	details: [...]
	let detailOf = {for d in details {(d.resource_id): d}}

	// One resource per resource_id. A resource is in one row for each
	// stack hint and each stack that reads it.
	let byID = {for r in rows {(r.resource_id): {
		resource_id: r.resource_id
		schema:      r.schema
		kind:        r.kind
		key:         r.key
		name: [if (json.Unmarshal(r.key).name & string) != _|_ {json.Unmarshal(r.key).name}, ""][0]
		id: [if (json.Unmarshal(r.key).id & string) != _|_ {json.Unmarshal(r.key).id}, ""][0]
		// "" with no detail row.
		parent: [if detailOf[r.resource_id] != _|_ {detailOf[r.resource_id].parent}, ""][0]
		label: [if detailOf[r.resource_id] != _|_ {detailOf[r.resource_id].name}, ""][0]
		qualifier: [if detailOf[r.resource_id] != _|_ {detailOf[r.resource_id].qualifier}, ""][0]
	}}}
	// An entry with needsDetail is in the file only with its detail row:
	// its import ID starts with the parent ID.
	let known = [for r in byID if _pulumiImport[r.schema] != _|_ {
		r
		needsDetail: *_pulumiImport[r.schema].needsDetail | false
	}]
	let mapped = [for r in known if !r.needsDetail || r.parent != "" {
		(_pulumiImport[r.schema] & {in: {
			resource_id: r.resource_id, schema: r.schema, kind: r.kind, key: r.key
			name:        r.name, id:      r.id, parent:   r.parent, label: r.label, qualifier: r.qualifier
		}}).out
		resource_id: r.resource_id
	}]
	unmapped: [for r in byID if _pulumiImport[r.schema] == _|_ {r}]
	detailless: [for r in known if r.needsDetail && r.parent == "" {r}]

	// Names are unique in the file. Resources that share a name get a
	// number each: web_1, web_2.
	sameName: {for e in mapped {(e.name): (e.resource_id): true}}
	entries: [for e in mapped {
		let ids = [for id, _ in sameName[e.name] {id}]
		type:        e.type
		id:          e.id
		resource_id: e.resource_id
		base:        e.name
		name: [
			if len(ids) == 1 {e.name},
			for n, id in ids if id == e.resource_id {"\(e.name)_\(n+1)"},
		][0]
	}]
	nameOf: {for e in entries {(e.resource_id): e.name}}

	let typeIDs = {for e in entries {(e.type): (e.resource_id): true}}
	let hinted = {for r in rows if r.stack != "" && nameOf[r.resource_id] != _|_ {
		(r.stack): (nameOf[r.resource_id]): (r.via): true
	}}
	let noHint = {for r in rows if r.stack == "" && nameOf[r.resource_id] != _|_ {
		(nameOf[r.resource_id]): true
	}}
	let readers = {for r in rows if r.read_by != "" && nameOf[r.resource_id] != _|_ {
		(r.read_by): (nameOf[r.resource_id]): true
	}}
	lines: {
		byType: list.Concat([
			[if len(entries) > 0 {"By type:"}],
			[for t in list.SortStrings([for t, _ in typeIDs {t}]) {"  \(t): \(len(typeIDs[t]))"}],
		])
		hints: list.Concat([
			[if len(hinted) > 0 {"Stack hints (the stack manages the network or the subnet of the resource):"}],
			list.FlattenN([for s in list.SortStrings([for s, _ in hinted {s}]) {[
				"  \(s): \(len(hinted[s]))",
				for name, vias in hinted[s] {"    \(name) (\(strings.Join([for v, _ in vias {v}], ", ")))"},
			]}], 1),
			[if len(noHint) > 0 {"  no hint: \(len(noHint))"}],
			[for name, _ in noHint {"    \(name)"}],
		])
		readBy: list.Concat([
			[if len(readers) > 0 {"Read by a stack. Before an import into that stack, change its get call into a declaration:"}],
			[for s in list.SortStrings([for s, _ in readers {s}]) {
				"  \(s): \(strings.Join([for name, _ in readers[s] {name}], ", "))"
			}],
		])
		noMapping: list.Concat([
			[if len(unmapped) > 0 {"No import mapping (\(len(unmapped)) resource(s), not in the file):"}],
			[for r in unmapped {"  \(r.schema) \(r.key)"}],
		])
		noDetail: list.Concat([
			[if len(detailless) > 0 {"No import detail (\(len(detailless)) resource(s), not in the file). Install the pack of these schemas, so that its rules give the zone or account of each resource:"}],
			[for r in detailless {"  \(r.schema) \(r.key)"}],
		])
		preview: [if len(entries) > 0 {"Before the import, run `pulumi preview` on the target stack and make sure it is clean. If another stack manages one of these resources, do not import it: it gets two owners."}]
	}
}
