package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// namesItsFix lists the errors that need no Next: hint, because the message
// already says what will work: the values a field takes, or what it needs.
// Each is keyed by the first string literal of its message, as the source
// writes it (decision 0055).
var namesItsFix = map[string]string{
	"%q is not a library family: use one of %s":                                                 "lists the families",
	"%q is not a library movement pattern: use one of %s":                                       "lists the patterns",
	"give a library entry id, or null to unlink":                                                "says both ways",
	"a name is required when there is no library_id":                                            "says what to add",
	"rep_unit (reps or seconds) is required when there is no library_id":                        "says what to add, and its values",
	"%q is not reps or seconds":                                                                 "lists the values",
	"laterality (bilateral, unilateral or alternating) is required when there is no library_id": "says what to add, and its values",
	"%q is not bilateral, unilateral or alternating":                                            "lists the values",
	"give ordinal, or week and day, not both":                                                   "says both ways",
	"give ordinal, or week and day":                                                             "says both ways",
	"append needs body, units or timezone":                                                      "says what to add",
	"%q is not replace or append":                                                               "lists the values",
	"%q is not kg or lb":                                                                        "lists the values",
	"must be more than 0, not %s":                                                               "says the range",
	"%q is not done, swapped, dropped or added":                                                 "lists the values",
	"%s performance needs a reason: %s":                                                         "lists the reasons",
	"a swapped performance needs the movement done instead":                                     "says what to add",
	"an added performance needs its movement":                                                   "says what to add",
	"%q is not left, right or none":                                                             "lists the values",
	"the workout has %d performances; the limit is %d":                                          "says how many will do",
	"the performance has %d sets; the limit is %d":                                              "says how many will do",
}

// errorConstructors are training's error constructors that take no hint.
var errorConstructors = map[string]int{ // name → index of the message argument
	"Invalid":   1,
	"NotFound":  1,
	"Conflict":  1,
	"Forbidden": 0,
}

// TestEveryErrorSaysWhatWillWork is the hint audit as a guard (design §7.2,
// decision 0055): every error an agent can see that training or mcpserver
// builds ends in a Next: hint, given in the same expression with WithHint,
// unless namesItsFix lists its message. sqlite's errors are the CLI's, or
// about ids Hewn made itself.
func TestEveryErrorSaysWhatWillWork(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	used := map[string]bool{}
	for _, dir := range []string{"internal/training", "internal/mcpserver"} {
		files, err := filepath.Glob(filepath.Join(root, dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			hinted := map[*ast.CallExpr]bool{}
			ast.Inspect(f, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "WithHint" {
						ast.Inspect(sel.X, func(m ast.Node) bool {
							if inner, ok := m.(*ast.CallExpr); ok {
								hinted[inner] = true
							}
							return true
						})
					}
				}
				return true
			})
			ast.Inspect(f, func(n ast.Node) bool {
				c, ok := n.(*ast.CallExpr)
				if !ok || hinted[c] {
					return true
				}
				name, arg := constructor(c, dir == "internal/training")
				if name == "" || arg >= len(c.Args) {
					return true
				}
				msg := firstString(c.Args[arg])
				if _, ok := namesItsFix[msg]; ok {
					used[msg] = true
					return true
				}
				t.Errorf("%s: %s(… %q …) has no Next: hint, and namesItsFix doesn't list its message",
					fset.Position(c.Pos()), name, msg)
				return true
			})
		}
	}
	for msg := range namesItsFix {
		if !used[msg] {
			t.Errorf("namesItsFix lists %q, which no error has any more", msg)
		}
	}
}

// constructor reports whether c calls one of errorConstructors, by its bare
// name inside training or as training.X elsewhere, and where its message is.
func constructor(c *ast.CallExpr, inTraining bool) (string, int) {
	var name string
	switch fn := c.Fun.(type) {
	case *ast.Ident:
		if inTraining {
			name = fn.Name
		}
	case *ast.SelectorExpr:
		if x, ok := fn.X.(*ast.Ident); ok && x.Name == "training" && !inTraining {
			name = fn.Sel.Name
		}
	}
	arg, ok := errorConstructors[name]
	if !ok {
		return "", 0
	}
	return name, arg
}

// firstString is the first string literal in e, unquoted: a message's
// format, or its first piece.
func firstString(e ast.Expr) string {
	var out string
	ast.Inspect(e, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && out == "" {
			out, _ = strconv.Unquote(lit.Value)
		}
		return out == ""
	})
	return out
}
