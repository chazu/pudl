package exports

import (
	"regexp"
	"strings"
)

// The import map of the pulumi-import exports (pulumi_import.cue). See
// docs/design/2026-12-02-iac-import-plan.md, section 4.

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
