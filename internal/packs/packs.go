// Package packs installs the bundled content packs (pudl pack install) into
// initialized PUDL workspaces. Installs are recorded under <workspace>/.packs;
// see package fileset for upgrades and conflicts.
package packs

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/chazu/pudl/internal/fileset"
	"github.com/chazu/pudl/internal/packsettings"
	argocdpack "github.com/chazu/pudl/packs/argocd"
	awspack "github.com/chazu/pudl/packs/aws"
	cloudflarepack "github.com/chazu/pudl/packs/cloudflare"
	gcppack "github.com/chazu/pudl/packs/gcp"
	k8spack "github.com/chazu/pudl/packs/k8s"
	pulumipack "github.com/chazu/pudl/packs/pulumi"
)

// Kind is the content-pack family of file sets.
var Kind = fileset.Kind{Noun: "pack", RecordDir: ".packs"}

// Pack is one installable content pack.
type Pack struct {
	Name    string
	Summary string
	files   fs.FS
}

// all lists the packs in display order.
var all = []Pack{
	{Name: "gcp", Summary: "Google Cloud inventory schemas, policies, gcloud and fixture collectors; network, data and GKE checks", files: gcppack.Files},
	{Name: "aws", Summary: "AWS inventory schemas, policies, aws CLI and fixture collectors; network, data and identity checks", files: awspack.Files},
	{Name: "pulumi", Summary: "Pulumi Cloud stacks and their latest update, read with GET requests behind a read-only token guard; fixture collectors", files: pulumipack.Files},
	{Name: "k8s", Summary: "Kubernetes cluster record of kubectl's current context, linked to the GKE cluster the GCP pack sees; fixture collector", files: k8spack.Files},
	{Name: "argocd", Summary: "Argo CD Applications and ApplicationSets read with kubectl, with Helm values redacted; deploy edges to clusters and workloads; fixture collectors", files: argocdpack.Files},
	{Name: "cloudflare", Summary: "Cloudflare accounts, zones, DNS records, zone settings, WAF rulesets, tunnels and their routes, Access applications, R2 buckets and their public domains, read with GET requests; posture checks; fixture collectors", files: cloudflarepack.Files},
}

// List returns every pack in display order.
func List() []Pack {
	return append([]Pack(nil), all...)
}

// Names lists the installable packs.
func Names() []string {
	names := make([]string, len(all))
	for i, p := range all {
		names[i] = p.Name
	}
	return names
}

// Files returns a pack's files by their path in the workspace.
func Files(name string) (map[string][]byte, error) {
	for _, p := range all {
		if p.Name == name {
			return fileset.TreeFiles(p.files)
		}
	}
	return nil, fmt.Errorf("unknown pack %q (available: %s)", name, strings.Join(Names(), ", "))
}

// Install writes pack name into the workspace at root, and the workspace's
// schema/settings.cue when it is missing (see package packsettings).
func Install(root, name string, opts fileset.Options) (*fileset.Result, error) {
	files, err := Files(name)
	if err != nil {
		return nil, err
	}
	res, err := fileset.Install(root, Kind, name, files, opts)
	if err != nil {
		return nil, err
	}
	if _, err := packsettings.Ensure(filepath.Join(root, "schema")); err != nil {
		return nil, err
	}
	return res, nil
}

// State reports how the workspace's install record of pack name compares
// with this pudl's version of it.
func State(root, name string) (fileset.State, error) {
	files, err := Files(name)
	if err != nil {
		return "", err
	}
	return fileset.RecordedState(root, Kind, name, files)
}
