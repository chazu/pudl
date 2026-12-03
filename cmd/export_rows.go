package cmd

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chazu/pudl/internal/database"
	"github.com/chazu/pudl/internal/datalog"
	"github.com/chazu/pudl/internal/errors"
	"github.com/chazu/pudl/internal/rowexport"
	"github.com/chazu/pudl/internal/secrets"
)

var exportRowsOut string

var exportRowsCmd = &cobra.Command{
	Use:          "rows <export> [field=value ...]",
	Short:        "Write query rows as one document through a declared export",
	SilenceUsage: true,
	Long: `Run a declared export: query a relation, pass every row to the export's
CUE shape, and write the document that the shape returns.

A pack or the workspace declares exports in CUE files under
schema/pudl/exports/. A workspace export shadows a pack export of the same
name:

    exports: "addresses": {
        query:  "host_address"
        shape:  {in: _, out: {hosts: [for r in in {name: r.host, ip: r.ip}]}}
        format: "json"
    }

The shape gets all rows in one 'in' list and 'out' is the whole document. An
optional shape.summary (a list of strings) gives lines to print after the
write. Positional constraints filter the query, as in 'pudl query'.

--out is required. The command refuses a path inside the workspace or inside
any git work tree, because the file names live resources. It scans the
document for likely secrets and writes nothing when it finds one. It runs no
other command.

Examples:
    pudl export rows addresses --out ~/exports/addresses.json
    pudl export rows addresses zone=internal --out /tmp/addresses.json`,
	Args: cobra.MinimumNArgs(1),
	RunE: pudlRunE(runExportRows),
}

func init() {
	exportCmd.AddCommand(exportRowsCmd)
	exportRowsCmd.Flags().StringVar(&exportRowsOut, "out", "", "Output file (required; outside the workspace and outside any git work tree)")
}

// exportSearchPaths is the export search order: the exports directory beside
// each rules directory, so a workspace export shadows a dependency's.
func exportSearchPaths(configDir string) []string {
	rulePaths := queryRulePaths(configDir)
	paths := make([]string, len(rulePaths))
	for i, p := range rulePaths {
		paths[i] = filepath.Join(filepath.Dir(p), "exports")
	}
	return paths
}

// exportOutRoots lists the directories that must not hold an export file: the
// persistence root and, in a repository workspace, the repository.
func exportOutRoots(configDir string) []string {
	roots := []string{configDir}
	if wsPolicy != nil && wsPolicy.InWorkspace() {
		roots = append(roots, wsPolicy.Workspace.Root)
	}
	return roots
}

func runExportRows(cmd *cobra.Command, args []string) error {
	if exportRowsOut == "" {
		return errors.NewMissingRequiredError("out")
	}
	constraints, err := parseQueryConstraints(args[1:])
	if err != nil {
		return err
	}
	configDir := effectivePudlDir()

	exports, err := rowexport.Load(exportSearchPaths(configDir)...)
	if err != nil {
		return fmt.Errorf("failed to load exports: %w", err)
	}
	export, ok := exports[args[0]]
	if !ok {
		declared := "none declared"
		if names := rowexport.Names(exports); len(names) > 0 {
			declared = "declared: " + strings.Join(names, ", ")
		}
		return errors.NewInputError(fmt.Sprintf("No export named %q (%s)", args[0], declared),
			"Declare it in a CUE file under schema/pudl/exports/")
	}
	outPath, err := rowexport.CheckOutPath(exportRowsOut, exportOutRoots(configDir)...)
	if err != nil {
		return errors.NewInputError(err.Error())
	}

	rows, err := exportQueryRows(cmd, configDir, export.Query, constraints)
	if err != nil {
		return err
	}
	doc, err := export.Render(rows)
	if err != nil {
		return fmt.Errorf("export %s (%s): %w", export.Name, export.Source, err)
	}
	found, err := doc.Secrets()
	if err != nil {
		return err
	}
	if len(found) > 0 {
		return errors.NewInputError(
			fmt.Sprintf("Export %s was not written: the document holds likely secrets at %s", export.Name, secrets.Describe(found)),
			"Remove those fields from the export's shape")
	}
	if err := publishExport(outPath, func(w io.Writer) error {
		_, err := w.Write(doc.Bytes)
		return err
	}); err != nil {
		return err
	}

	if jsonOutput {
		summary := doc.Summary
		if summary == nil {
			summary = []string{}
		}
		return printJSON(map[string]any{
			"export": export.Name, "query": export.Query, "rows": len(rows),
			"out": outPath, "summary": summary,
		})
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Wrote %d row(s) of %s to %s\n", len(rows), export.Query, outPath)
	for _, line := range doc.Summary {
		fmt.Fprintln(&b, line)
	}
	_, err = fmt.Fprint(outw(), b.String())
	return err
}

// exportQueryRows evaluates the export's relation over current facts and
// returns each row's args.
func exportQueryRows(cmd *cobra.Command, configDir, relation string, constraints map[string]interface{}) ([]map[string]any, error) {
	db, err := database.NewCatalogDB(configDir)
	if err != nil {
		return nil, fmt.Errorf("failed to open catalog: %w", err)
	}
	defer db.Close()
	rules, err := loadQueryRules(configDir)
	if err != nil {
		return nil, err
	}
	warnProjectionHealth(db, rules, []string{relation})
	results, err := datalog.EvaluateContext(cmd.Context(), db, rules, relation, constraints,
		datalog.TemporalScope{}, datalog.EvalOptions{})
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, len(results))
	for i, t := range results {
		rows[i] = t.Args
	}
	return rows, nil
}
