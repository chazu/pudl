package models

import sm "pudl.schemas/pudl/systemmodel@v0"

// IaC coverage check (rules: schema/pudl/rules/pulumi_iac.cue).
//
// The check is off by default: without exemption rules that fit your
// resources it reports too much. To turn it on, set this in another file of
// package models (the file that holds _pulumiOrg), then run
// `pudl check pulumi-iac-coverage`:
//
//	_pulumiIaCUnmanagedCheck: true
_pulumiIaCUnmanagedCheck: *false | bool

// pulumi-iac-coverage is checks-only. Its checks read the latest known
// facts of every collector, so run the live collectors and the Pulumi
// collectors first.
if _pulumiIaCUnmanagedCheck {
	#PulumiIaCCoverage: sm.#SystemModel & {
		name: "pulumi-iac-coverage"
		checks: [{
			name:     "iac-unmanaged"
			query:    "iac_unmanaged"
			expect:   "empty"
			severity: "warn"
			message:  "No Pulumi stack manages these resources"
		}, {
			// The note for the rows above that a stack reads with a get
			// function: an import into that stack also needs a code change.
			name:     "iac-unmanaged-read-by"
			query:    "iac_unmanaged_read_by"
			expect:   "empty"
			severity: "info"
			message:  "These stacks read an unmanaged resource: before an import into one of them, change its get call into a declaration"
		}]
	}
}
