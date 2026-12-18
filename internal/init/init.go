package init

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/chazu/pudl/internal/artifacts"
	"github.com/chazu/pudl/internal/config"
	"github.com/chazu/pudl/internal/importer"
	"github.com/chazu/pudl/internal/packsettings"
	"github.com/chazu/pudl/internal/skills"
)

// InitOptions contains options for initialization
type InitOptions struct {
	Force   bool      // Force re-initialization even if already exists
	Verbose bool      // Show verbose output
	Out     io.Writer // Where verbose output goes (default: stdout)
}

// Initialize sets up the PUDL workspace
// output is where verbose progress is written.
func (o InitOptions) output() io.Writer {
	if o.Out != nil {
		return o.Out
	}
	return os.Stdout
}

func Initialize(opts InitOptions) error {
	out := opts.output()
	pudlDir := config.GetPudlDir()

	// Already initialized (and not forced): repair, keeping the configuration.
	if !opts.Force && config.Exists() {
		return repair(pudlDir, opts)
	}

	if opts.Verbose {
		fmt.Fprintf(out, "Initializing PUDL workspace at %s\n", pudlDir)
	}

	// Create the main PUDL directory
	if err := os.MkdirAll(pudlDir, 0755); err != nil {
		return fmt.Errorf("failed to create PUDL directory: %w", err)
	}

	// Load default configuration
	cfg := config.DefaultConfig()

	// Create schema directory
	if err := os.MkdirAll(cfg.SchemaPath, 0755); err != nil {
		return fmt.Errorf("failed to create schema directory: %w", err)
	}

	// Create data directory
	if err := artifacts.MkdirPrivate(cfg.DataPath); err != nil {
		return fmt.Errorf("failed to create data directory: %w", err)
	}

	// Initialize CUE module in schema directory
	if err := initCUEModule(cfg.SchemaPath, opts.Verbose, out); err != nil {
		return fmt.Errorf("failed to initialize CUE module: %w", err)
	}

	// Copy every built-in resource schema, rule package, and #SystemModel.
	if err := importer.CopyBootstrapSchemas(cfg.SchemaPath); err != nil {
		return fmt.Errorf("failed to copy bootstrap schemas: %w", err)
	}
	if opts.Verbose {
		fmt.Fprintln(out, "✅ Built-in schemas, rules, and #SystemModel copied")
	}
	if _, err := packsettings.Ensure(cfg.SchemaPath); err != nil {
		return err
	}

	// Write skill files if .claude/ exists in project root
	if err := writeSkillFiles(cfg.SchemaPath, opts.Verbose, out); err != nil {
		// Non-fatal — skill files are a convenience
		if opts.Verbose {
			fmt.Fprintf(out, "⚠️  Failed to write skill files: %v\n", err)
		}
	}

	// Initialize git repository in schema directory
	if err := initGitRepo(cfg.SchemaPath, opts.Verbose, out); err != nil {
		return fmt.Errorf("failed to initialize git repository: %w", err)
	}

	// Save configuration
	if err := cfg.Save(); err != nil {
		return fmt.Errorf("failed to save configuration: %w", err)
	}

	if opts.Verbose {
		fmt.Fprintln(out, "✅ PUDL workspace initialized successfully!")
		fmt.Fprintf(out, "   Schema repository: %s\n", cfg.SchemaPath)
		fmt.Fprintf(out, "   Data directory: %s\n", cfg.DataPath)
		fmt.Fprintf(out, "   Configuration: %s\n", config.GetConfigPath())
	}

	return nil
}

// initGitRepo initializes a git repository in the specified directory
func initGitRepo(dir string, verbose bool, out io.Writer) error {
	// Check if git is available
	if _, err := exec.LookPath("git"); err != nil {
		if verbose {
			fmt.Fprintln(out, "⚠️  Git not found - schema repository will not be version controlled")
		}
		return nil // Not a fatal error
	}

	// Check if already a git repository
	gitDir := filepath.Join(dir, ".git")
	if _, err := os.Stat(gitDir); err == nil {
		if verbose {
			fmt.Fprintf(out, "Git repository already exists in %s\n", dir)
		}
		return nil
	}

	// Initialize git repository
	cmd := exec.Command("git", "init")
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to run git init: %w", err)
	}

	// Create initial .gitignore
	gitignorePath := filepath.Join(dir, ".gitignore")
	gitignoreContent := `# PUDL Schema Repository
# Add any files you don't want to version control here

# OS generated files
.DS_Store
.DS_Store?
._*
.Spotlight-V100
.Trashes
ehthumbs.db
Thumbs.db

# Content pack settings name your accounts and projects
settings.cue

# Editor files
*.swp
*.swo
*~
.vscode/
.idea/
`

	if err := os.WriteFile(gitignorePath, []byte(gitignoreContent), 0644); err != nil {
		return fmt.Errorf("failed to create .gitignore: %w", err)
	}

	// Create initial README
	readmePath := filepath.Join(dir, "README.md")
	readmeContent := `# PUDL Schema Repository

This directory contains CUE schema definitions for your PUDL data lake, organized as a proper CUE module with third-party dependencies.

## Structure

- **cue.mod/module.cue** - Module definition with third-party dependencies
- **pudl/** - Built-in and local schema definitions, rules, and #SystemModel
- **examples/** - Usage examples showing how to combine local and third-party schemas
- All changes are version controlled with git

## Third-Party Modules

This repository includes access to curated third-party schemas:

- **cue.dev/x/k8s.io** - Complete Kubernetes API schemas for all resource types (included by default)
- Additional modules can be added using ` + "`cue mod get <module>`" + ` from the schema directory

## Usage

### Schema Management
- Add new schemas: ` + "`pudl schema add <name> <cue-file>`" + `
- List schemas: ` + "`pudl schema list`" + `
- Commit changes: ` + "`git commit -m \"message\"`" + `

### Module Management
- Add dependencies: ` + "`cue mod tidy`" + ` (or ` + "`cue mod get <module>`" + ` when available)
- Update dependencies: ` + "`cue mod tidy`" + `

## Getting Started

### Import Data with Schema Inference
` + "```bash" + `
# Import data and let PUDL infer a schema
pudl import --path data.json --infer-schema

# Review and confirm the inferred schema
pudl schema review
` + "```" + `

### Use Third-Party Schemas
` + "```cue" + `
package myschema

import k8s "cue.dev/x/k8s.io/api/apps/v1"

// Validate Kubernetes deployments with PUDL metadata
#MyDeployment: k8s.#Deployment & {
    _pudl: {
        schema_type: "kubernetes"
        resource_type: "deployment"
    }
}
` + "```" + `

See the **examples/** directory for more usage patterns.

## System Models

` + "`pudl/systemmodel.#SystemModel`" + ` is installed with the other built-ins.
Repository models normally live under ` + "`.pudl/schema/models/`" + ` and can be inspected
with ` + "`pudl model list`" + `. Check one or more models with ` + "`pudl check <model>...`" + `
and read the result again with ` + "`pudl report`" + `.
`

	if err := os.WriteFile(readmePath, []byte(readmeContent), 0644); err != nil {
		return fmt.Errorf("failed to create README.md: %w", err)
	}

	// Add and commit initial files
	addCmd := exec.Command("git", "add", ".")
	addCmd.Dir = dir
	if err := addCmd.Run(); err != nil {
		return fmt.Errorf("failed to add files to git: %w", err)
	}

	commitCmd := exec.Command("git", append(commitIdentityArgs(dir), "commit", "-m", "Initial PUDL schema repository")...)
	commitCmd.Dir = dir
	if output, err := commitCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to create initial commit: %w: %s", err, strings.TrimSpace(string(output)))
	}

	if verbose {
		fmt.Fprintf(out, "✅ Git repository initialized in %s\n", dir)
	}

	return nil
}

// commitIdentityArgs makes the initial commit work where git has no
// identity configured (a fresh machine, a CI runner): git then refuses to
// commit. With no user.email in effect the commit is attributed to pudl;
// otherwise the user's own identity is used.
func commitIdentityArgs(dir string) []string {
	cmd := exec.Command("git", "config", "user.email")
	cmd.Dir = dir
	if out, err := cmd.Output(); err == nil && strings.TrimSpace(string(out)) != "" {
		return nil
	}
	return []string{"-c", "user.name=pudl", "-c", "user.email=pudl@localhost"}
}

// initCUEModule initializes a CUE module in the schema directory
func initCUEModule(schemaDir string, verbose bool, out io.Writer) error {
	// Check if cue command is available
	if _, err := exec.LookPath("cue"); err != nil {
		if verbose {
			fmt.Fprintln(out, "⚠️  CUE command not found - CUE module will not be initialized")
			fmt.Fprintln(out, "   Install CUE from https://cuelang.org/docs/install/ to enable third-party module support")
		}
		return nil // Not a fatal error, but functionality will be limited
	}

	// Create cue.mod directory
	cueModDir := filepath.Join(schemaDir, "cue.mod")
	if err := os.MkdirAll(cueModDir, 0755); err != nil {
		return fmt.Errorf("failed to create cue.mod directory: %w", err)
	}

	// Check if module.cue already exists
	moduleCuePath := filepath.Join(cueModDir, "module.cue")
	if _, err := os.Stat(moduleCuePath); err == nil {
		if verbose {
			fmt.Fprintf(out, "CUE module already exists in %s\n", schemaDir)
		}
		return nil
	}

	// Create module.cue file with Kubernetes schemas dependency
	// Note: We don't pre-declare deps because cue mod tidy will resolve them
	// from the imports in the example file. This ensures we always get the
	// latest compatible version from the CUE Central Registry.
	moduleContent := `language: version: "v0.16.0"

module: "pudl.schemas@v0"

source: kind: "self"

description: "PUDL Schema Repository - CUE schemas for data lake validation and processing with Kubernetes API support"
`

	if err := os.WriteFile(moduleCuePath, []byte(moduleContent), 0644); err != nil {
		return fmt.Errorf("failed to create module.cue: %w", err)
	}

	// Create local schema directory structure
	localSchemaDir := filepath.Join(schemaDir, "pudl")
	if err := os.MkdirAll(localSchemaDir, 0755); err != nil {
		return fmt.Errorf("failed to create local schema directory: %w", err)
	}

	// Create examples directory
	examplesDir := filepath.Join(schemaDir, "examples")
	if err := os.MkdirAll(examplesDir, 0755); err != nil {
		return fmt.Errorf("failed to create examples directory: %w", err)
	}

	// Create definitions directory
	definitionsDir := filepath.Join(schemaDir, "definitions")
	if err := os.MkdirAll(definitionsDir, 0755); err != nil {
		return fmt.Errorf("failed to create definitions directory: %w", err)
	}

	// Create Kubernetes example file
	k8sExampleContent := `package examples

// Import official Kubernetes schemas from cue.dev/x/k8s.io
// These are fetched automatically by 'cue mod tidy'
import (
	apps "cue.dev/x/k8s.io/api/apps/v1"
	core "cue.dev/x/k8s.io/api/core/v1"
)

// Example 1: Local PUDL schema definition (without external dependencies)
#BasicKubernetesDeployment: {
	// PUDL metadata for tracking and validation
	_pudl: {
		schema_type:      "kubernetes"
		resource_type:    "deployment"
		identity_fields: ["metadata.name", "metadata.namespace"]
	}

	// Basic Kubernetes Deployment structure
	apiVersion: "apps/v1"
	kind:       "Deployment"
	metadata: {
		name:      string
		namespace: string | *"default"
		labels?: [string]: string
	}
	spec: {
		replicas: int & >=1
		selector: matchLabels: [string]: string
		template: {
			metadata: labels: [string]: string
			spec: {
				containers: [...{
					name:  string
					image: string
					ports?: [...{
						containerPort: int
						protocol?:     "TCP" | "UDP"
					}]
				}]
			}
		}
	}
}

// Example 2: Using the local schema
exampleDeployment: #BasicKubernetesDeployment & {
	metadata: {
		name: "example-app"
		labels: app: "example"
	}
	spec: {
		replicas: 3
		selector: matchLabels: app: "example"
		template: {
			metadata: labels: app: "example"
			spec: containers: [{
				name:  "app"
				image: "nginx:latest"
				ports: [{
					containerPort: 80
					protocol:      "TCP"
				}]
			}]
		}
	}
}

// Example 3: Using official Kubernetes schemas with PUDL metadata
// These extend the complete K8s API schemas from the CUE Central Registry
#KubernetesDeployment: apps.#Deployment & {
	_pudl: {
		schema_type:      "kubernetes"
		resource_type:    "k8s.apps.deployment"
		identity_fields: ["metadata.name", "metadata.namespace"]
	}
}

#KubernetesPod: core.#Pod & {
	_pudl: {
		schema_type:      "kubernetes"
		resource_type:    "k8s.core.pod"
		identity_fields: ["metadata.name", "metadata.namespace"]
	}
}

#KubernetesService: core.#Service & {
	_pudl: {
		schema_type:      "kubernetes"
		resource_type:    "k8s.core.service"
		identity_fields: ["metadata.name", "metadata.namespace"]
	}
}
`

	k8sExamplePath := filepath.Join(examplesDir, "kubernetes.cue")
	if err := os.WriteFile(k8sExamplePath, []byte(k8sExampleContent), 0644); err != nil {
		return fmt.Errorf("failed to create kubernetes example file: %w", err)
	}

	// Create GitLab CI/CD example file
	gitlabExampleContent := `package examples

// Import GitLab CI/CD schemas from cue.dev/x/gitlab
// These are fetched automatically by 'cue mod tidy'
import "cue.dev/x/gitlab/gitlabci"

// Example: GitLab CI/CD Pipeline with PUDL metadata
#GitLabPipeline: gitlabci.#Pipeline & {
	_pudl: {
		schema_type:      "cicd"
		resource_type:    "gitlab.pipeline"
		identity_fields: ["stages"]
	}
}

// Example pipeline definition
examplePipeline: #GitLabPipeline & {
	default: image: "golang:1.26.10"

	stages: ["build", "test", "deploy"]

	variables: {
		GO111MODULE: "on"
		CGO_ENABLED: "0"
	}

	build: {
		stage: "build"
		script: [
			"go build -o app ./...",
		]
		artifacts: paths: ["app"]
	}

	test: {
		stage: "test"
		script: [
			"go test -v ./...",
		]
	}

	deploy: {
		stage: "deploy"
		script: [
			"echo 'Deploying application...'",
		]
		rules: [{if: "$CI_COMMIT_BRANCH == \"main\""}]
		environment: "production"
	}
}
`

	gitlabExamplePath := filepath.Join(examplesDir, "gitlab-ci.cue")
	if err := os.WriteFile(gitlabExamplePath, []byte(gitlabExampleContent), 0644); err != nil {
		return fmt.Errorf("failed to create gitlab-ci example file: %w", err)
	}

	// Run cue mod tidy to fetch dependencies
	// This must run AFTER the example file is created so CUE can see the imports
	if verbose {
		fmt.Fprintln(out, "Fetching CUE module dependencies...")
	}

	tidyCmd := exec.Command("cue", "mod", "tidy")
	tidyCmd.Dir = schemaDir
	if output, err := tidyCmd.CombinedOutput(); err != nil {
		if verbose {
			fmt.Fprintf(out, "⚠️  Failed to fetch CUE dependencies: %s\n", string(output))
			fmt.Fprintln(out, "   You can run 'cue mod tidy' manually later in the schema directory")
		}
		// Don't return error - module structure is still valid
	} else if verbose {
		fmt.Fprintln(out, "✅ CUE module dependencies fetched successfully")
	}

	if verbose {
		fmt.Fprintf(out, "✅ CUE module initialized in %s\n", schemaDir)
		fmt.Fprintln(out, "   - Third-party dependencies:")
		fmt.Fprintln(out, "     • cue.dev/x/k8s.io (complete Kubernetes API schemas)")
		fmt.Fprintln(out, "     • cue.dev/x/gitlab (GitLab CI/CD pipeline schemas)")
		fmt.Fprintln(out, "   - Local schemas: pudl/ (AWS, custom schemas)")
		fmt.Fprintln(out, "   - Examples: examples/ (usage patterns and integrations)")
	}

	return nil
}

// writeSkillFiles writes embedded PUDL skill files to .claude/skills/ if
// a .claude/ directory exists in the project root (detected by walking up
// from the schema path) or alongside the schema directory.
func writeSkillFiles(schemaPath string, verbose bool, out io.Writer) error {
	// Check for .claude/ in the schema path's parent (typical project root)
	projectRoot := filepath.Dir(schemaPath)
	claudeDir := filepath.Join(projectRoot, ".claude")

	// Also check current working directory
	if _, err := os.Stat(claudeDir); os.IsNotExist(err) {
		cwd, _ := os.Getwd()
		claudeDir = filepath.Join(cwd, ".claude")
		if _, err := os.Stat(claudeDir); os.IsNotExist(err) {
			// No .claude/ directory found — skip silently
			return nil
		}
	}

	targetDir := filepath.Join(claudeDir, "skills")
	if err := skills.WriteSkills(targetDir); err != nil {
		return fmt.Errorf("writing skill files: %w", err)
	}

	if verbose {
		skillList, _ := skills.ListSkills()
		fmt.Fprintf(out, "✅ Wrote %d PUDL skill files to %s\n", len(skillList), targetDir)
	}

	return nil
}

// AutoInitialize performs automatic initialization if needed
func AutoInitialize() error {
	if config.Exists() {
		return nil // Already initialized
	}

	// Perform silent initialization
	return Initialize(InitOptions{
		Force:   false,
		Verbose: false,
	})
}
