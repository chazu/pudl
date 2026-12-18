package models

import (
	"strings"

	sm "pudl.schemas/pudl/systemmodel@v0"
)

// Argo CD API collectors (README: packs/argocd/README.md in the PUDL
// source). They read the same objects as argocd-applications and
// argocd-applicationsets, from the Argo CD API server instead of kubectl,
// and shape them with the same transforms (argocd_shape.cue). A record
// from either source has the same identity, so the two unify.
//
//   argocd-api-applications     GET /api/v1/applications;
//   argocd-api-applicationsets  GET /api/v1/applicationsets.
//
// Each sends GET requests only, to _argocdAPI only, with the token in
// PUDL_ARGOCD_TOKEN, after the guard (_argocdAPIGuard) passes. pudl never
// calls the managed-resources or manifests endpoints, which serve live
// manifests. The settings _argocdAPI, _argocdAPIAccount and
// _argocdAPICluster have no default (argocd_settings.cue): the collectors
// refuse to run until you set them.

// The token guard. Before any other request, pudl reads the token's
// session and asks Argo CD if the account may update, delete or sync
// Applications. The check passes only for the account _argocdAPIAccount
// when Argo CD answers "no" to all three. can-i checks one object: "*/*"
// is every project and every Application, so a policy that grants an
// action on all Applications fails the guard. A policy for one project
// only does not match "*/*" and is not seen.
_argocdAPIDenied: ["update", "delete", "sync"]

_argocdAPIGuard: {
	get: {
		userinfo: "/api/v1/session/userinfo"
		for a in _argocdAPIDenied {
			(a): "/api/v1/account/can-i/applications/\(a)/*/*"
		}
	}
	check: {
		in: _
		_user: (*in.userinfo.loggedIn | false) == true &&
			(*in.userinfo.username | "") == _argocdAPIAccount
		_allowed: [for a in _argocdAPIDenied if (*in[a].value | "") != "no" {a}]
		ok: _user && len(_allowed) == 0
		reason: [
			if !_user {"PUDL_ARGOCD_TOKEN must be an API key of the Argo CD account \(_argocdAPIAccount)"},
			"the account of PUDL_ARGOCD_TOKEN may \(strings.Join(_allowed, ", ")) Applications; pudl accepts only a read-only account",
		][0]
	}
}

// _argocdAPIListTransform shapes the items of one API list response with
// _shape. The API omits each item's apiVersion and kind, so they get the
// CRD's values, and it can omit items, or send null, for an empty list.
_argocdAPIListTransform: {
	_shape: _
	_kind:  string
	in:     _
	let crdKind = _kind
	let items = [if (in.items & [...]) != _|_ {in.items}, []][0]
	out: [for item in items if (_argocdKept & {_ns: item.metadata.namespace}).ok {
		_shape & {_in: {apiVersion: *"argoproj.io/v1alpha1" | string, kind: *crdKind | string} & item}
	}]
}

// _argocdAPILive is an API collector of one Argo CD resource type. Every
// record's cluster is _argocdAPICluster, the cluster Argo CD runs in.
_argocdAPILive: {
	_path:   string
	_kind:   string
	_schema: string
	_shape:  _
	let shape = _shape
	let crdKind = _kind
	populate: sm.#HTTPObserve & {
		schema: _schema
		base:   _argocdAPI
		auth: env: "PUDL_ARGOCD_TOKEN"
		guard: _argocdAPIGuard
		runs: [{
			get: _path
			set: cluster: _argocdAPICluster
			transform: _argocdAPIListTransform & {_shape: shape, _kind: crdKind}
		}]
	}
}

// The account sees only the Applications its RBAC policy allows, so the
// list may be partial: complete is false, as for the kubectl collectors.
#ArgoCDAPIApplications: sm.#SystemModel & {
	name: "argocd-api-applications"
	observation: {scope: "argocd-api/applications", complete: false}
	_argocdAPILive & {
		_path:   "/api/v1/applications"
		_kind:   "Application"
		_schema: "argocd.#Application"
		_shape:  _argocdApplication
	}
}

#ArgoCDAPIApplicationSets: sm.#SystemModel & {
	name: "argocd-api-applicationsets"
	observation: {scope: "argocd-api/applicationsets", complete: false}
	_argocdAPILive & {
		_path:   "/api/v1/applicationsets"
		_kind:   "ApplicationSet"
		_schema: "argocd.#ApplicationSet"
		_shape:  _argocdApplicationSet
	}
}
