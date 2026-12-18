package cmd

import (
	stderrors "errors"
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

var (
	exportRowsOut        string
	exportRowsAllowStale bool
)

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
write. '{out}' in a summary line becomes the output path. Positional
constraints filter the query, as in 'pudl query'.

An export can read more relations:

    with: {owners: "host_owner"}

The shape then gets every row of host_owner at with.owners. Constraints do
not filter a with relation. The .cue files of one exports directory are one
CUE package, so they can share hidden fields.

An export can declare a freshness guard:

    freshness: {schemas: ["inventory.#Host"], max_lag: "24h"}

The command then refuses to run when the newest snapshot of those schemas is
older than the newest snapshot of any other schema by more than max_lag
(default 24h), or when no snapshot of them exists. --allow-stale turns the
refusal into a warning.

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
	exportRowsCmd.Flags().BoolVar(&exportRowsAllowStale, "allow-stale", false, "Run when the export's freshness guard finds stale data")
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

	db, err := database.NewCatalogDB(configDir)
	if err != nil {
		return fmt.Errorf("failed to open catalog: %w", err)
	}
	defer db.Close()
	if err := checkExportFreshness(db, export); err != nil {
		return err
	}
	rows, err := exportQueryRows(cmd, db, configDir, export.Query, constraints)
	if err != nil {
		return err
	}
	with := map[string][]map[string]any{}
	for name, relation := range export.With {
		// A with relation gets every row: the constraints filter the
		// export's own query only.
		if with[name], err = exportQueryRows(cmd, db, configDir, relation, nil); err != nil {
			return err
		}
	}
	doc, err := export.RenderWith(rows, with)
	if err != nil {
		return fmt.Errorf("export %s (%s): %w", export.Name, export.Source, err)
	}
	if doc.SummaryErr != nil {
		fmt.Fprintf(errw(), "⚠️  Export %s (%s): the summary failed to evaluate, so it prints no lines: %v\n",
			export.Name, export.Source, doc.SummaryErr)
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

	// {out} in a summary line is the path of the written file.
	summary := make([]string, len(doc.Summary))
	for i, line := range doc.Summary {
		summary[i] = strings.ReplaceAll(line, "{out}", outPath)
	}
	if jsonOutput {
		return printJSON(map[string]any{
			"export": export.Name, "query": export.Query, "rows": len(rows),
			"out": outPath, "summary": summary,
		})
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Wrote %d row(s) of %s to %s\n", len(rows), export.Query, outPath)
	for _, line := range summary {
		fmt.Fprintln(&b, line)
	}
	_, err = fmt.Fprint(outw(), b.String())
	return err
}

// exportQueryRows evaluates the export's relation over current facts and
// returns each row's args.
func exportQueryRows(cmd *cobra.Command, db *database.CatalogDB, configDir, relation string, constraints map[string]interface{}) ([]map[string]any, error) {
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

// checkExportFreshness runs the export's freshness guard over the catalog's
// snapshots. Stale data is an error, or a warning with --allow-stale.
func checkExportFreshness(db *database.CatalogDB, export rowexport.Export) error {
	if export.Freshness == nil {
		return nil
	}
	snapshots, err := db.ListObserveSnapshots("", 0)
	if err != nil {
		return err
	}
	observations := make([]rowexport.Observation, len(snapshots))
	for i, s := range snapshots {
		observations[i] = rowexport.Observation{Model: s.Model, Schemas: s.Schemas, At: s.CreatedAt}
	}
	err = export.Freshness.Check(observations)
	var stale *rowexport.StaleError
	if !stderrors.As(err, &stale) {
		return err
	}
	if exportRowsAllowStale {
		fmt.Fprintf(errw(), "⚠️  Stale data: %s (--allow-stale)\n", stale.Reason)
		return nil
	}
	return errors.NewInputError(
		fmt.Sprintf("Export %s was not written: %s", export.Name, stale.Reason),
		"Run the collectors of both sides again, or pass --allow-stale")
}
