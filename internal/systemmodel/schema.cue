package systemmodel

// #SystemModel — a packaging of the IDEA layers / ACUTE phases behind one
// declaration. pudl owns this schema; `pudl check <model>` loads an *instance*
// of it (the run unit) and orchestrates its phases.
//
// populate is #CommandObserve or #HTTPObserve. A model without populate is
// checks-only: it evaluates checks over what is already in the catalog. PUDL
// observes and reports; it never changes the systems it catalogs.
#SystemModel: {
	// Catalog classification: a #SystemModel instance is itself a catalog
	// resource (so `pudl schema list` shows the schema and instances can be
	// inventoried). Hidden + concrete, so loading/validating an instance never
	// has to supply it.
	_pudl: {
		schema_type:   "base"
		resource_type: "system_model"
		identity_fields: ["name"]
	}

	name: string
 observation?: {scope: string & !="", complete: bool | *false, schemas?: [...string]}
	// Quoted because this is the JSON-visible routing tag emitted when the
	// model itself is persisted as a typed catalog resource.
	"_schema"?: string

	// DEPENDS_ON — NAMES of other #SystemModel instances whose output this
	// model's desired/observed state depends on. Model names (each dependency's
	// `name:` field), not value references: this expresses ordering/impact, not
	// value interpolation, and not Datalog rule references (that is
	// `relations?`). Emitted as `model_depends_on(from,to)` facts on every run;
	// query the shipped recursive rules `depends_transitive` / `impacted_by` /
	// `cyclic`. See docs/cross-model-dependencies.md.
	depends_on?: [...string]

	// schema — definition references the model's records bind to (validation /
	// catalog binding). Opaque to orchestration; carried, not interpreted here.
	schema?: [...]

	// POPULATE — Accumulate: fetch the external system into the catalog.
	// Optional: without it the model is checks-only (no desired). The retired
	// arms are accepted only so the loader can reject them by name.
	populate?: #CommandObserve | #HTTPObserve | #PluginObserve | #EweTarget

	// RELATE — derived relationships (pudl Datalog rule references).
	relations?: [...string]

	// CHECK — the observe-only flag queries (pudl Datalog).
	checks?: [...#Check]

	// WAIVERS — accepted, time-boxed exceptions to the checks' findings.
	waivers?: [...#Waiver]

	// DESIRED — declared desired state (IDEA Definition layer). Present → each
	// run reports drift between it and what was observed; nothing is changed.
	desired?: [...#DesiredResource]

	// RETIRED — accepted here only so a model that still declares them
	// compiles; the loader rejects them with an error naming the field
	// (docs/retired-commands.md).
	plugins?:  [...#PluginDef]
	converge?: #PluginPlan
	inputs?: {...}
	bindings?: {[string]: #ValueBinding}

	// FRESHNESS — loop cadence.
	freshness?: #Freshness
}

// #CommandObserve — run plain commands that print JSON records (gcloud, kubectl,
// aws … --format=json) and ingest their output. Fan out with a CUE
// comprehension:
//
//	runs: [for p in _projects {argv: ["gcloud", "compute", "firewall-rules",
//	    "list", "--project=\(p)", "--format=json"], set: project: p}]
//
// Each run's stdout is a JSON array of records, or a stream of JSON objects.
// A run that fails is a failed input: the other runs' records are ingested,
// the observation is incomplete, and the report lists the failed run (argv,
// exit status, stderr tail). If every run fails, nothing is ingested. A
// failure whose stderr matches empty_when is an empty input instead (below).
// fail_fast: true restores all-or-nothing: the first failure fails the
// populate phase and nothing is ingested. argv and set are recorded with the
// model instance: keep secrets out of them.
//
// each enumerates the fan-out inputs at run time instead of in CUE: its
// command prints a JSON list of strings, or of objects whose select field
// holds the input. Every run is then repeated once per input, with "{{item}}"
// replaced in its argv and in set's string values:
//
//	each: {argv: ["gcloud", "projects", "list", "--format=json"], select: "projectId"}
//	runs: [{argv: ["gcloud", "compute", "firewall-rules", "list",
//	    "--project={{item}}", "--format=json"], set: project: "{{item}}"}]
//
// CUE interpolation cannot see a value that exists only at run time, so the
// placeholder is a literal string pudl substitutes. With each, every run must
// use it; without each, none may.
//
// A record may self-tag with a QUOTED "_schema" label (e.g.
// {"_schema": "git.repository", ...}) to route it. The quote matters in CUE —
// a bare _schema is a hidden field and is dropped from JSON.
#CommandObserve: {
	// Embed the open _commandSource, not #CommandSource: from CUE language
	// v0.18.0 on, embedding a definition closes this struct to its fields.
	_commandSource
	// schema routes every record like strict `pudl import --schema`.
	// allow_schema_fallback explicitly permits exploratory base/catchall fallback.
	schema?:                string
	allow_schema_fallback?: bool | *false
	// fallback observes the same resources another way (e.g. gcloud list
	// commands behind a Cloud Asset Inventory search) and is used instead of
	// these runs when one of them, or the each command, fails with stderr
	// matching a `when` pattern, or when each lists no inputs. The remaining
	// runs are skipped and their records discarded, so the two sources are
	// never mixed; the report names the fallback and what triggered it. The
	// fallback's records are routed by this populate's schema. Its own
	// failures are failed inputs as usual. partial: true says the fallback
	// sees only some of these resources (e.g. a project's own IAM policy, not
	// its buckets'): the observation is then incomplete, so nothing it cannot
	// see is marked gone.
	//
	//	fallback: {
	//		when: ["SERVICE_DISABLED", "USER_PROJECT_DENIED", "PERMISSION_DENIED"]
	//		observe: {each: ..., runs: [...]}
	//	}
	fallback?: {
		when: [string & !="", ...string & !=""]
		partial?: bool | *false
		observe:  #CommandSource
	}
}

// #CommandSource — the runs of a populate or of its fallback, and how they
// fan out and fail.
#CommandSource: _commandSource
_commandSource: {
	runs: [#CommandRun, ...#CommandRun]
	// timeout applies to each run and to each's command (Go duration).
	timeout?:   string
	each?:      #Enumeration
	fail_fast?: bool | *false
	// empty_when lists regular expressions (Go RE2) matched against the
	// stderr of a run that exited non-zero. A match is a definite "no
	// resources here" (an API that is disabled in the project, say): the run
	// is an empty input, observed with zero records, and does not make the
	// observation incomplete. The report lists it under empty_inputs. A
	// timeout, or a failure no pattern matches, is still a failed input.
	//
	//	empty_when: ["SERVICE_DISABLED"]
	empty_when?: [...string & !=""]
	// fail_when lists regular expressions (Go RE2) matched against the
	// stderr of a run that exited 0. A match means the command printed what
	// it could but not everything (gcloud's aggregated list commands warn
	// and exit 0 when a project refuses them): the run is a failed input,
	// its records are discarded, and the observation is incomplete, so
	// nothing is marked gone because the command could not see it.
	//
	//	fail_when: ["Some requests did not succeed"]
	fail_when?: [...string & !=""]
}

// #Enumeration — a command whose JSON output lists the fan-out inputs.
#Enumeration: {
	argv: [string, ...string]
	// select is the field path of the input in each object; omit it when the
	// command prints strings.
	select?: string & !=""
	// dir is the working directory, relative to the model file.
	dir?: string
}

// #CommandRun — one command. argv is executed directly (no shell).
#CommandRun: {
	argv: [string, ...string]
	// set assigns fields on every record this run prints, overwriting them
	// (nested structs set leaf fields), e.g. the project gcloud omits.
	set?: {...}
	// dir is the working directory, relative to the model file.
	dir?: string
	// transform reshapes each record before set applies and before routing:
	// out is evaluated with in bound to the record, and out is stored.
	// out: null drops the record; a list out stores one record per element
	// (the items of a kubectl List, say); any other out is a failed input.
	//
	//	transform: {in: _, out: in.versionedResources[0].resource}
	//	transform: {in: _, out: in.items}
	transform?: {in: _, out?: _}
}

// #HTTPObserve — read JSON records from an HTTPS API with GET requests only.
// pudl sends every request, and the token, to base alone; paths are relative
// to it. Responses are decoded in memory and never written to disk: only what
// a run's transform keeps goes on to routing and storage.
//
//	populate: #HTTPObserve & {
//		base: "https://api.example.com"
//		auth: {env: "EXAMPLE_TOKEN", scheme: "token"}
//		guard: {get: "/api/user", check: {in: _, ok: in.role == "reader", reason: "need a read-only token"}}
//		// or several requests, checked together:
//		// guard: {get: {user: "/api/user", roles: "/api/roles?mine=true"},
//		//	check: {in: _, ok: in.user.org == "acme" && len(in.roles.items) == 1}}
//		each: {get: "/api/stacks", list: "stacks", page: {next: "continuationToken", param: "continuationToken"},
//			item: {in: _, out: "\(in.org)/\(in.name)"}}
//		runs: [{get: "/api/stacks/{{item}}/export", records: "deployment.resources",
//			set: stack: "{{item}}", transform: {in: _, out: {urn: in.urn, type: in.type}}}]
//		reject_keys: ["ciphertext"]
//	}
//
// auth reads the token from the environment variable env when the populate
// starts; an unset or empty variable fails it. guard runs first: get is one
// path, whose response is bound to check.in, or a map of named paths, sent in
// name order, whose responses are bound to check.in.<name>. Unless check.ok
// is true the populate fails with check.reason and sends nothing else; a
// failed guard request fails it too. each lists the inputs:
// list is the field path of the array in its response, item (optional) maps
// one element to the input string, and page follows a continuation token
// (the response's `next` field, sent back as query parameter `param`). An
// input may hold only letters, digits and . _ ~ / -, and never "..".
// records is the field path of the record array in a run's response; without
// it the response is one record, or an array of records. A missing records
// path is a failed input, unless the run sets records_optional. reject_keys fails
// the populate, ingesting nothing, when a key of that name is still in any
// record after the transform. A non-2xx response is a failed input, kept
// without its body, unless the run lists the status in empty_status. page,
// on each or on a run, reads a list over several responses (#HTTPPage). Errors name paths, never values. base, headers and
// auth.env are recorded with the model instance: keep secrets out of them.
#HTTPObserve: {
	schema?:                string
	allow_schema_fallback?: bool | *false
	base:                   =~"^https://[^/?#@]+$"
	headers?: {[string]: string}
	auth?: {
		env:    =~"^[A-Z_][A-Z0-9_]*$"
		header: string & !="" | *"Authorization"
		scheme: string | *"Bearer"
	}
	guard?: {
		get: #HTTPPath | {[string]: #HTTPPath}
		// check is required; optional here only because it is not recorded
		// with the model instance (it depends on in).
		check?: {in: _, ok?: bool, reason?: string}
	}
	each?: {
		get:  #HTTPPath
		list: string & !=""
		item?: {in: _, out?: _}
		page?: #HTTPPage
		sub?:  #HTTPSubEnumeration
	}
	runs: [#HTTPRun, ...#HTTPRun]
	timeout?:     string
	fail_fast?:   bool | *false
	reject_keys?: [...string & !=""]
}

// #HTTPSubEnumeration — each.sub, a second level of inputs. For every input,
// get (with {{item}}) lists its sub-inputs, the same way each lists the
// inputs, and every run is repeated for each sub-input, with {{sub}}
// replaced in its get and set. The input stays the unit of a per-input
// scope: its records are those of all its sub-inputs. A listing whose
// status is in empty_status (and whose body passes empty_check) is an empty
// input; any other failed listing is a failed input. Without each.sub, no
// run may use {{sub}}.
//
//	each: {get: "/api/orgs", list: "orgs", item: {in: _, out: in.id},
//		sub: {get: "/api/orgs/{{item}}/repos", list: "repos", item: {in: _, out: in.name}}}
//	runs: [{get: "/api/orgs/{{item}}/repos/{{sub}}/hooks", set: repo: "{{sub}}"}]
#HTTPSubEnumeration: {
	get:  #HTTPPath
	list: string & !=""
	item?: {in: _, out?: _}
	page?: #HTTPPage
	empty_status?: [...int & >=400 & <=599]
	empty_check?: {in: _, ok?: bool}
}

// #HTTPPage — a list that spans several responses. With next, pudl follows a
// continuation token: the response's `next` field, sent back as query
// parameter `param`, until a response has none. Without next, pudl counts
// pages: `param` is 1, 2, ... until a page lists nothing, or until the page
// count at the field path `total`. A declared total that a response lacks,
// and a page that lists what the page before it listed, are errors.
//
//	page: {next: "result_info.cursor", param: "cursor"}
//	page: {param: "page", total: "result_info.total_pages"}
#HTTPPage: {
	param:  string & !=""
	next?:  string & !=""
	total?: string & !="" // not with next
}

// #HTTPPath — a request path (and query) relative to base.
#HTTPPath: =~"^/([^/].*)?$"

// #HTTPRun — one GET request whose response holds JSON records.
#HTTPRun: {
	get:      #HTTPPath
	records?: string & !=""
	// records_optional reads a response without the records path as no
	// records (an API that omits an empty array) instead of a failed input.
	records_optional?: bool
	// page reads the records of every page; it needs records.
	page?: #HTTPPage
	// empty_status lists response statuses that mean "nothing here", such
	// as 404 for a resource that was never created: the run is an empty
	// input (no records, the observation stays complete), not a failed one.
	empty_status?: [...int & >=400 & <=599]
	// empty_check narrows empty_status when the status alone is ambiguous
	// (403 for "product not enabled" and for "permission missing"): in is
	// the response body, and the run is an empty input only if ok is true.
	// The body is read in memory for this check and never stored or shown.
	//
	//	empty_status: [403]
	//	empty_check: {in: _, ok: list.Contains([for e in in.errors {e.code}], 10042)}
	empty_check?: {in: _, ok?: bool}
	set?: {...}
	transform?: {in: _, out?: _}
}

// RETIRED shapes (docs/retired-commands.md). Kept so model files that still
// reference them compile and the loader can reject them with an error naming
// the field. Each is closed, so the populate disjunction stays unambiguous.
#PluginDef: {...}

#PluginObserve: {
	plugin:         string
	input?:         {...}
	differential?:  bool
	sealed_inputs?: _
}

#EweTarget: {
	eweSource:      string
	outputs?:       [...string]
	network?:       bool
	impure?:        bool
	sealed_inputs?: _
}

#PluginPlan: {
	plugin:          string
	input?:          {...}
	sealed_inputs?:  _
	sealed_outputs?: _
}

// #ValueBinding is the retired value-binding shape, kept so old model files
// compile and are rejected by name.
#ValueBinding: {
	source: #ResourceRef
	path:   string & !=""
}

#ResourceRef: {
	model:  string & !=""
	schema: string & !=""
	identity: {[string]: _}
}

// #DesiredResource — one declared resource. Open: the fields a resource carries
// belong to its own schema, not to #SystemModel, so anything is allowed through.
#DesiredResource: {...}

// #Check — an observe-only flag: evaluate a Datalog relation, assert empty /
// nonempty, attach a severity.
#Check: {
 evidence?: [...string] // snapshot IDs, "current", "model:<name>", or "scope:<name>"
 max_age?: string // maximum selected observation age, Go duration
	name:     string
	query:    string
	expect:   "empty" | "nonempty"
	severity: "info" | "warn" | "fail"
	message:  string
}

// #Waiver — an accepted exception to this model's check findings. A waived
// finding is reported `waived`, not passed, and does not fail the check. Target
// either one check's witnesses:
//
//	{check: "nat-ip-not-in-use", witness: {address: "<selfLink>"}, ...}
//
// (a witness is waived when it carries every selector value), or one
// compliance-policy violation:
//
//	{policy: "gcp.#BucketBestPractice", rule: "gcp-bucket-uniform-access",
//	 resource: "<resource ID>", ...}
//
// (a check witness with resource and policy arguments is waived when every
// violation it stands for is). owner, reason, created and expires are
// required. A waiver applies through its expires date (UTC); after that the
// finding counts again and the report flags the expired waiver. A waiver that
// matches no finding is reported stale.
#Waiver: {
	check?:    string & !=""
	witness?:  {[string]: _}
	policy?:   string & !=""
	rule?:     string & !=""
	resource?: string & !=""
	owner:     string & !=""
	reason:    string & !=""
	created:   #Date
	expires:   #Date
}

// #Date — a calendar date, YYYY-MM-DD.
#Date: =~"^[0-9]{4}-[0-9]{2}-[0-9]{2}$"

// #Freshness — how the model stays current.
#Freshness: {
	every?: string
	drift?: bool | *false
}
