// Package arch holds guard tests: the architecture's rules as failing tests
// (design §11.3).
package arch

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/thompson-ad/hewn/"

// allowed is the import-direction rule (design §3): for every package under
// internal/, the internal packages its non-test files may import. The table
// is the rule; changing the rule means changing this table in the same
// commit. A package missing from the table fails the test.
var allowed = map[string][]string{
	"internal/training":          {},
	"internal/programdoc":        {},
	"internal/authn":             {},
	"internal/authn/authntest":   {},
	"internal/sqlite":            {"internal/training"},
	"internal/sqlite/sqlitetest": {"internal/sqlite"},
	"internal/mcpserver":         {"internal/sqlite", "internal/programdoc", "internal/training"},
	// The protocol driver wires the real verifier into the real edge, as cmd does.
	"internal/mcpserver/mcpservertest": {"internal/mcpserver", "internal/sqlite", "internal/sqlite/sqlitetest",
		"internal/authn", "internal/authn/authntest", "internal/training"},
	"internal/hewntest": {"internal/mcpserver/mcpservertest", "internal/sqlite/sqlitetest",
		"internal/authn/authntest", "internal/training"},
	"internal/acceptance": {"internal/hewntest"},
	"internal/arch":       {},
}

// testFilesToo are packages whose test files are held to the rule as well:
// acceptance is nothing but test files.
var testFilesToo = []string{"internal/acceptance"}

// stdlibOnly are packages that may import nothing outside the standard library.
var stdlibOnly = []string{"internal/training", "internal/programdoc"}

func TestImportBoundaries(t *testing.T) {
	t.Parallel()
	imports := map[string]map[string]bool{} // package dir → import paths
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		pkg := filepath.ToSlash(rel)
		if strings.HasSuffix(path, "_test.go") && !slices.Contains(testFilesToo, pkg) {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		if imports[pkg] == nil {
			imports[pkg] = map[string]bool{}
		}
		for _, spec := range f.Imports {
			p, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			imports[pkg][p] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for pkg, imps := range imports {
		rule, ok := allowed[pkg]
		if !ok {
			t.Errorf("%s is not in the import table; add its rule to internal/arch (design §3)", pkg)
			continue
		}
		for imp := range imps {
			if internal, ok := strings.CutPrefix(imp, module); ok && !slices.Contains(rule, internal) {
				t.Errorf("%s imports %s; it may import only %v (design §3)", pkg, internal, rule)
			}
			if slices.Contains(stdlibOnly, pkg) && isThirdParty(imp) {
				t.Errorf("%s imports %s; it may import only the standard library", pkg, imp)
			}
		}
	}
	for _, pkg := range []string{"internal/training", "internal/sqlite", "internal/mcpserver", "internal/acceptance"} {
		if imports[pkg] == nil {
			t.Errorf("found no files for %s: is the walk looking in the right place?", pkg)
		}
	}
}

// isThirdParty: a standard-library path has no dot in its first element.
func isThirdParty(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return strings.Contains(first, ".")
}
