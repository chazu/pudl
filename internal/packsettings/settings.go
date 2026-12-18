// Package packsettings writes a workspace's schema/settings.cue: the one
// file, in CUE package models, where every content pack's settings go.
//
// CUE adds a package models file in an ancestor directory of schema/models
// to that package, so the models of every pack read the settings in this
// file. The file is per workspace: pudl writes it once, with comments only,
// and never changes it after that.
package packsettings

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// FileName is the settings file's name in the schema directory.
const FileName = "settings.cue"

// template is the content of a new settings file. It sets no values.
const template = `package models

// Content pack settings for this workspace. pudl init and pudl pack install
// write this file when it is missing and never change it after that. Set
// pack settings here, not in the pack's own files: a pack upgrade replaces
// those files.
//
// CUE adds a package models file in an ancestor directory of schema/models
// to that package, so every model reads the settings in this file. Each
// pack's README lists its settings and their defaults. To set one, copy its
// line below this comment without the comment marks.
//
// Google Cloud (gcp):
//	_gcpProjectFilter: "labels.env=staging"
//	_gcpAssetScope:    "projects"
//
// AWS (aws):
//	_awsProfileFilter: "*-readonly"
//	_awsRegionFilter:  "us-*"
//
// Pulumi Cloud (pulumi). The live collectors need the first two:
//	_pulumiOrg:       "my-org"
//	_pulumiTokenName: "pudl-reader"
//
// Argo CD (argocd):
//	_argocdNamespaces: ["argocd"]
//
// Cloudflare (cloudflare):
//	_cloudflareTokenVerify: "/client/v4/accounts/<account id>/tokens/verify"
`

// Ensure writes schemaDir/settings.cue when it does not exist. It never
// replaces an existing file. It reports whether it wrote the file.
func Ensure(schemaDir string) (bool, error) {
	path := filepath.Join(schemaDir, FileName)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("creating %s: %w", path, err)
	}
	if _, err := f.WriteString(template); err != nil {
		f.Close()
		return false, fmt.Errorf("writing %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return false, fmt.Errorf("writing %s: %w", path, err)
	}
	return true, nil
}
