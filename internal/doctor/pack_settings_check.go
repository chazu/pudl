package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"

	"github.com/chazu/pudl/internal/packs"
	"github.com/chazu/pudl/internal/packsettings"
)

// CheckPackSettingsAt warns when schema/settings.cue and a per-pack settings
// file of your own (schema/models/*_settings.cue that no pack ships) set the
// same field. CUE unifies the two values, so different values make every
// model fail to load, and equal values leave two places to change.
func CheckPackSettingsAt(schemaPath string) *CheckResult {
	shared, err := topLevelFields(filepath.Join(schemaPath, packsettings.FileName))
	if os.IsNotExist(err) {
		return &CheckResult{Status: "ok", Message: "No schema/settings.cue"}
	}
	if err != nil {
		return &CheckResult{Status: "warning", Message: "schema/settings.cue could not be parsed", Details: err.Error()}
	}
	files, err := filepath.Glob(filepath.Join(schemaPath, "models", "*_settings.cue"))
	if err != nil {
		return &CheckResult{Status: "warning", Message: "Pack settings files could not be listed", Details: err.Error()}
	}
	shipped := packModelFiles()
	var dups []string
	for _, file := range files {
		if shipped[filepath.Base(file)] {
			continue
		}
		fields, err := topLevelFields(file)
		if err != nil {
			continue // Schema Loading reports files that do not parse.
		}
		var both []string
		for f := range fields {
			if shared[f] {
				both = append(both, f)
			}
		}
		if len(both) > 0 {
			sort.Strings(both)
			dups = append(dups, fmt.Sprintf("%s: %s", filepath.Base(file), strings.Join(both, ", ")))
		}
	}
	if len(dups) == 0 {
		return &CheckResult{Status: "ok", Message: "No pack setting is set twice"}
	}
	return &CheckResult{
		Status:  "warning",
		Message: fmt.Sprintf("%d settings file(s) set fields that schema/settings.cue also sets", len(dups)),
		Details: strings.Join(dups, "\n"),
		Fix:     "Keep each setting in schema/settings.cue only, and remove it from the other file",
	}
}

// topLevelFields lists the labels of the fields a CUE file declares at its
// top level.
func topLevelFields(path string) (map[string]bool, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := parser.ParseFile(path, src)
	if err != nil {
		return nil, err
	}
	fields := map[string]bool{}
	for _, decl := range f.Decls {
		field, ok := decl.(*ast.Field)
		if !ok {
			continue
		}
		if name, _, err := ast.LabelName(field.Label); err == nil {
			fields[name] = true
		}
	}
	return fields, nil
}

// packModelFiles lists the file names that the packs ship in schema/models.
func packModelFiles() map[string]bool {
	names := map[string]bool{}
	for _, name := range packs.Names() {
		files, err := packs.Files(name)
		if err != nil {
			continue
		}
		for path := range files {
			if filepath.Dir(path) == "schema/models" {
				names[filepath.Base(path)] = true
			}
		}
	}
	return names
}
