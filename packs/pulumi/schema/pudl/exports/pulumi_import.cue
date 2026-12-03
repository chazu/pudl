package exports

import (
	"encoding/json"
	"list"
	"regexp"
	"strings"
)

// The pulumi-import export: a bulk import file for `pulumi import --file`
// from the resources that no stack manages. pudl writes the file and runs
// nothing. See docs/design/2026-12-02-iac-import-plan.md, sections 4 to 6.
//
//	pudl export rows pulumi-import stack=<org>/<project>/<stack> --out FILE

// _pulumiImportName makes a resource name from the last segment of a path:
// letters, digits and single dashes only. So a name never holds "_", which
// the export uses to number names that collide.
_pulumiImportName: {
	from: string
	out:  strings.Trim(regexp.ReplaceAll("[^A-Za-z0-9]+", regexp.ReplaceAll("^.*/", from, ""), "-"), "-")
}

// _pulumiImport is the import map: one {in, out} shape per live schema that
// can link (iac_link_kind gcp.resource). It is the reverse of the
// _pulumiGCPName table in models/pulumi_pack.cue.
//
//	in   one pulumi_import_row row, and name: the relative resource name
//	     from the row's key (projects/P/global/networks/N, b/<bucket>)
//	out  type: the Pulumi type token
//	     id:   the ID that the provider's import accepts
//	     name: the resource name in the stack, before it is made unique
//
// A schema with no entry can link but cannot be imported. The export lists
// its rows under "No import mapping" and keeps them out of the file.
_pulumiImport: {
	"gcp.#Network": {
		in: _
		out: {
			type: "gcp:compute/network:Network"
			id:   in.name
			name: (_pulumiImportName & {from: in.name}).out
		}
	}
	"gcp.#Subnetwork": {
		in: _
		out: {
			type: "gcp:compute/subnetwork:Subnetwork"
			id:   in.name
			name: (_pulumiImportName & {from: in.name}).out
		}
	}
	// A global address and a global forwarding rule are types of their own.
	"gcp.#Address": {
		in: _
		out: {
			type: [
				if strings.Contains(in.name, "/global/") {"gcp:compute/globalAddress:GlobalAddress"},
				"gcp:compute/address:Address",
			][0]
			id:   in.name
			name: (_pulumiImportName & {from: in.name}).out
		}
	}
	"gcp.#ForwardingRule": {
		in: _
		out: {
			type: [
				if strings.Contains(in.name, "/global/") {"gcp:compute/globalForwardingRule:GlobalForwardingRule"},
				"gcp:compute/forwardingRule:ForwardingRule",
			][0]
			id:   in.name
			name: (_pulumiImportName & {from: in.name}).out
		}
	}
	"gcp.#Router": {
		in: _
		out: {
			type: "gcp:compute/router:Router"
			id:   in.name
			name: (_pulumiImportName & {from: in.name}).out
		}
	}
	// The name is the account ID: the email up to "@".
	"gcp.#ServiceAccount": {
		in: _
		out: {
			type: "gcp:serviceaccount/account:Account"
			id:   in.name
			name: (_pulumiImportName & {from: regexp.ReplaceAll("@.*$", in.name, "")}).out
		}
	}
	// Pulumi names every location locations/L. The key of a zonal cluster
	// says zones/Z.
	"gcp.#GKECluster": {
		in: _
		out: {
			type: "gcp:container/cluster:Cluster"
			id:   regexp.ReplaceAll("^(projects/[^/]+/)zones/", in.name, "${1}locations/")
			name: (_pulumiImportName & {from: in.name}).out
		}
	}
	// The key is b/<bucket>. The import ID is the bare bucket name.
	"gcp.#Bucket": {
		in: _
		out: {
			type: "gcp:storage/bucket:Bucket"
			id:   strings.TrimPrefix(in.name, "b/")
			name: (_pulumiImportName & {from: in.name}).out
		}
	}
}

exports: "pulumi-import": {
	query:  "pulumi_import_row"
	format: "json"
	// Stale Pulumi data makes a managed resource read as unmanaged, and an
	// import then gives it two owners.
	freshness: {schemas: ["pulumi.#Resource"], max_lag: "24h"}
	shape: {
		in: _

		// One resource per resource_id. A resource is in one row for each
		// stack hint and each stack that reads it.
		let byID = {for r in in {(r.resource_id): {
			resource_id: r.resource_id
			schema:      r.schema
			kind:        r.kind
			key:         r.key
			name: [if (json.Unmarshal(r.key).name & string) != _|_ {json.Unmarshal(r.key).name}, ""][0]
		}}}
		let mapped = [for r in byID if _pulumiImport[r.schema] != _|_ {
			(_pulumiImport[r.schema] & {in: r}).out
			resource_id: r.resource_id
		}]
		let unmapped = [for r in byID if _pulumiImport[r.schema] == _|_ {r}]

		// Names are unique in the file. Resources that share a name get a
		// number each: web_1, web_2.
		let sameName = {for e in mapped {(e.name): (e.resource_id): true}}
		let entries = [for e in mapped {
			let ids = [for id, _ in sameName[e.name] {id}]
			type:        e.type
			id:          e.id
			resource_id: e.resource_id
			name: [
				if len(ids) == 1 {e.name},
				for n, id in ids if id == e.resource_id {"\(e.name)_\(n+1)"},
			][0]
		}]
		let nameOf = {for e in entries {(e.resource_id): e.name}}

		// The file. Each entry holds a type, a name and an ID, and nothing
		// else: no parent and no provider (the entries are flat), and never
		// a version, so the target stack's own provider decides.
		out: resources: [for e in entries {type: e.type, name: e.name, id: e.id}]

		let byType = {for e in entries {(e.type): (e.resource_id): true}}
		let hinted = {for r in in if r.stack != "" && nameOf[r.resource_id] != _|_ {
			(r.stack): (nameOf[r.resource_id]): (r.via): true
		}}
		let noHint = {for r in in if r.stack == "" && nameOf[r.resource_id] != _|_ {
			(nameOf[r.resource_id]): true
		}}
		let readBy = {for r in in if r.read_by != "" && nameOf[r.resource_id] != _|_ {
			(r.read_by): (nameOf[r.resource_id]): true
		}}
		summary: list.Concat([
			["\(len(entries)) resource(s) in the file. Each entry is flat, at the stack root: no parent, no provider, no version."],
			[if len(entries) > 0 {"By type:"}],
			[for t in list.SortStrings([for t, _ in byType {t}]) {"  \(t): \(len(byType[t]))"}],
			[if len(hinted) > 0 {"Stack hints (the stack manages the network or the subnet of the resource):"}],
			list.FlattenN([for s in list.SortStrings([for s, _ in hinted {s}]) {[
				"  \(s): \(len(hinted[s]))",
				for name, vias in hinted[s] {"    \(name) (\(strings.Join([for v, _ in vias {v}], ", ")))"},
			]}], 1),
			[if len(noHint) > 0 {"  no hint: \(len(noHint))"}],
			[for name, _ in noHint {"    \(name)"}],
			[if len(readBy) > 0 {"Read by a stack. Before an import into that stack, change its get call into a declaration:"}],
			[for s in list.SortStrings([for s, _ in readBy {s}]) {
				"  \(s): \(strings.Join([for name, _ in readBy[s] {name}], ", "))"
			}],
			[if len(unmapped) > 0 {"No import mapping (\(len(unmapped)) resource(s), not in the file):"}],
			[for r in unmapped {"  \(r.schema) \(r.key)"}],
			[if len(entries) > 0 {"Before the import, run `pulumi preview` on the target stack and make sure it is clean. If another stack manages one of these resources, do not import it: it gets two owners."}],
			[if len(entries) > 0 {"Next: pulumi import --file {out} --stack <stack>"}],
		])
	}
}
