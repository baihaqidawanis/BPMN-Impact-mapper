package agenttools

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// GoProductionNameUse reports whether a Go production file of the snapshot
// names an identifier anywhere except where a function or method declares it:
// a call, a method value, a call through an interface, a field or a type.
// Names are not resolved to types, so a use of another member with the same
// name counts as a use. Known is false when a Go production file does not
// parse, since a use there cannot be ruled out.
func (s *Snapshot) GoProductionNameUse(name string) (used, known bool) {
	if s == nil || name == "" {
		return false, false
	}
	s.nameOnce.Do(func() {
		s.prodNames = map[string]bool{}
		s.prodNamesKnown = true
		fset := token.NewFileSet()
		for f, content := range s.files {
			if !strings.HasSuffix(f, ".go") || isGoTestFile(f) {
				continue
			}
			tree, err := parser.ParseFile(fset, f, content, parser.SkipObjectResolution)
			if err != nil {
				s.prodNamesKnown = false
				continue
			}
			declared := map[*ast.Ident]bool{}
			for _, d := range tree.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok {
					declared[fn.Name] = true
				}
			}
			ast.Inspect(tree, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && !declared[id] {
					s.prodNames[id.Name] = true
				}
				return true
			})
		}
	})
	return s.prodNames[name], s.prodNamesKnown
}
