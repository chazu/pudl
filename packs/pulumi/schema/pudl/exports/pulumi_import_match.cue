package exports

import (
	"encoding/json"
	"list"
	"strings"
)

// _pulumiComponentMatch fits unmanaged resources to the component shapes of
// their hinted stack (rules/pulumi_component.cue).
//
//	rows        the rows of pulumi_import_row
//	entries     the entries of _pulumiImportRows
//	sameName    its sameName
//	containers  the rows of iac_container
//	shapes      the rows of pulumi_component_shape
//
// A resource fits a child of a shape when the shape's stack is a stack hint
// of the resource, the types are equal, and the resource's name ends with
// the child's suffix. The rest of the name is the name of the new instance.
// The fits of one shape, one instance name and one container are a match.
// A match is full when each child of the shape has one resource.
//
//	used      full matches that the file holds as a new instance
//	notUsed   full matches that the file does not hold, with the reason
//	partial   matches with a child that has no resource, or more than one
//	mismatch  resources whose type is a child of a shape, with a name that
//	          fits no child
//	parentOf  resource_id to the name of its new instance
_pulumiComponentMatch: {
	rows:       _
	entries:    _
	sameName:   _
	containers: _
	shapes:     _

	let shapeOf = {for s in shapes {(s.shape): {
		type:       s.type
		stack:      s.stack
		instances:  s.instances
		confidence: s.confidence
		slots: (json.Marshal([s.child_type, s.suffix])): {type: s.child_type, suffix: s.suffix}
	}}}
	let stacksOf = {for r in rows if r.stack != "" {(r.resource_id): (r.stack): true}}
	let containersOf = {for c in containers if stacksOf[c.resource_id] != _|_ {(c.resource_id): (c.container): true}}
	let baseOf = {for e in entries {(e.resource_id): e.base}}
	let nameOf = {for e in entries {(e.resource_id): e.name}}

	// One row per resource and child that fit. base is the name before a
	// number was added.
	let fits = [for e in entries if stacksOf[e.resource_id] != _|_
		for id, sh in shapeOf if stacksOf[e.resource_id][sh.stack] != _|_
		for key, child in sh.slots if child.type == e.type && strings.HasSuffix(e.base, child.suffix) && len(e.base) > len(child.suffix) {
			resource_id: e.resource_id
			shape:       id
			slot:        key
			name:        strings.TrimSuffix(e.base, child.suffix)
		}]
	let fitIDs = {for f in fits {(f.resource_id): true}}

	// The fits by shape, instance name and container.
	let groups = {for f in fits if containersOf[f.resource_id] != _|_ for c, _ in containersOf[f.resource_id] {
		(json.Marshal([f.shape, f.name, c])): {shape: f.shape, name: f.name, slots: (f.slot): (f.resource_id): true}
	}}
	// One match per shape, instance name and set of resources: two
	// containers that hold the same resources give one match.
	let matches = {for _, g in groups {
		let ids = list.SortStrings(list.FlattenN([for _, rs in g.slots {[for id, _ in rs {id}]}], 1))
		(json.Marshal([g.shape, g.name, ids])): {
			shape: g.shape
			name:  g.name
			"ids": ids
			slots: g.slots
			full:  len(g.slots) == len(shapeOf[g.shape].slots) && len(ids) == len(g.slots)
		}
	}}

	// A full match is used only when nothing else competes with it.
	let usedBy = {for k, m in matches if m.full for id in m.ids {(id): (k): true}}
	let instanceNames = {for k, m in matches if m.full {(m.name): (k): true}}
	let rated = [for _, m in matches if m.full {
		let shared = [for id in m.ids if len(usedBy[id]) > 1 {nameOf[id]}]
		let twice = list.Concat([
			[if len(instanceNames[m.name]) > 1 || sameName[m.name] != _|_ {m.name}],
			[for id in m.ids if len(sameName[baseOf[id]]) > 1 || instanceNames[baseOf[id]] != _|_ {baseOf[id]}],
		])
		name:      m.name
		ids:       m.ids
		type:      shapeOf[m.shape].type
		stack:     shapeOf[m.shape].stack
		instances: shapeOf[m.shape].instances
		reason: [
			if shapeOf[m.shape].confidence != "seen" {"the shape is seen in one instance only"},
			if len(shared) > 0 {"\(shared[0]) fits more than one new instance"},
			if len(twice) > 0 {"the name \(twice[0]) would be in the file twice"},
			"",
		][0]
	}]
	used: [for m in rated if m.reason == "" {m}]
	notUsed: [for m in rated if m.reason != "" {m}]
	parentOf: {for m in used for id in m.ids {(id): m.name}}

	partial: [for _, m in matches if !m.full if len([for id in m.ids if parentOf[id] == _|_ {id}]) > 0 {
		name:      m.name
		type:      shapeOf[m.shape].type
		instances: shapeOf[m.shape].instances
		found: [for id in m.ids {nameOf[id]}]
		missing: [for key, slot in shapeOf[m.shape].slots if m.slots[key] == _|_ {"\(slot.type) \(m.name)\(slot.suffix)"}]
		several: [for key, rs in m.slots if len(rs) > 1 {"\(shapeOf[m.shape].slots[key].type) \(m.name)\(shapeOf[m.shape].slots[key].suffix)"}]
	}]

	let wanted = {for e in entries if stacksOf[e.resource_id] != _|_ if fitIDs[e.resource_id] == _|_ {
		(e.resource_id): {for _, sh in shapeOf if stacksOf[e.resource_id][sh.stack] != _|_ for _, slot in sh.slots if slot.type == e.type {
			("\(sh.type) <name>\(slot.suffix)"): true
		}}
	}}
	mismatch: [for e in entries if wanted[e.resource_id] != _|_ if len(wanted[e.resource_id]) > 0 {
		name: e.name
		type: e.type
		expected: list.SortStrings([for w, _ in wanted[e.resource_id] {w}])
	}]
}
