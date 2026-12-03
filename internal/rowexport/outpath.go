package rowexport

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CheckOutPath returns the absolute path of an export's output file. It
// returns an error when the file would be inside one of the roots (the
// workspace and its data directory) or inside any git work tree. An export
// names live resources, so it is operational data and must not reach a
// repository.
//
// The parent directory must exist. Symbolic links in it are resolved first,
// so a link cannot move the file into a refused directory.
func CheckOutPath(out string, roots ...string) (string, error) {
	const advice = "an export names live resources, so write it outside the workspace and outside any git work tree"
	abs, err := filepath.Abs(out)
	if err != nil {
		return "", err
	}
	if info, err := os.Lstat(abs); err == nil && info.IsDir() {
		return "", fmt.Errorf("--out %s is a directory", out)
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", fmt.Errorf("--out: the directory of %s is not usable: %w", out, err)
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		resolved, err := filepath.EvalSymlinks(root)
		if err != nil {
			continue // a root that does not exist contains nothing
		}
		if within(dir, resolved) {
			return "", fmt.Errorf("--out %s is inside the workspace (%s): %s", out, root, advice)
		}
	}
	if tree := gitWorkTree(dir); tree != "" {
		return "", fmt.Errorf("--out %s is inside a git work tree (%s): %s", out, tree, advice)
	}
	return filepath.Join(dir, filepath.Base(abs)), nil
}

// within reports whether dir is root or below it.
func within(dir, root string) bool {
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// gitWorkTree returns the nearest directory at or above dir that holds a
// .git entry (a directory, or the file that a linked work tree has), or "".
func gitWorkTree(dir string) string {
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
