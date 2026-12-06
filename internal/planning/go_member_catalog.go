package planning

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// GoMemberIndex records the fields and methods of the named struct types in a
// Go snapshot, and the statically evident type of each variable name declared
// in each file. It lets the host reject plan text such as `d.Reason` when the
// variable's real type has no such member.
type GoMemberIndex struct {
	types map[string]*goTypeInfo
	// vars maps file -> variable name -> type key. An empty key means the name
	// is declared with an unknown, external or conflicting type in that file.
	vars map[string]map[string]string
	// httpDirs marks package directories where some Go file imports net/http
	// (or a subpackage) or an HTTP framework or client library.
	httpDirs map[string]bool
}

type goTypeInfo struct {
	Name    string
	Package string
	Dir     string
	File    string
	Members map[string]bool
	// Open marks a struct that embeds another type, so promoted members are
	// not known from its own declaration.
	Open bool
}

// GoMemberCatalog is implemented by source tools that can index Go members.
type GoMemberCatalog interface {
	GoMemberIndex() *GoMemberIndex
}

type goModule struct{ path, root string }

var goModuleLine = regexp.MustCompile(`(?m)^module\s+(\S+)`)

// ParseGoMembers parses every Go file of a snapshot. Files that fail to parse
// are skipped, so their types and variables are never checked.
func ParseGoMembers(files map[string]string) *GoMemberIndex {
	var modules []goModule
	for file, src := range files {
		if path.Base(file) != "go.mod" {
			continue
		}
		if m := goModuleLine.FindStringSubmatch(src); m != nil {
			modules = append(modules, goModule{path: strings.Trim(m[1], `"`), root: path.Dir(file)})
		}
	}
	idx := &GoMemberIndex{types: map[string]*goTypeInfo{}, vars: map[string]map[string]string{}, httpDirs: map[string]bool{}}
	methods := map[string][]string{}
	names := make([]string, 0, len(files))
	for file := range files {
		if strings.HasSuffix(file, ".go") {
			names = append(names, file)
		}
	}
	sort.Strings(names)
	fset := token.NewFileSet()
	for _, file := range names {
		f, err := parser.ParseFile(fset, file, files[file], parser.SkipObjectResolution)
		if err != nil || f == nil {
			continue
		}
		dir := path.Dir(file)
		external := strings.HasSuffix(f.Name.Name, "_test")
		imports := goFileImports(f, modules)
		for _, spec := range f.Imports {
			if p, err := strconv.Unquote(spec.Path.Value); err == nil && goHTTPImport(p) {
				idx.httpDirs[dir] = true
			}
		}
		keyOf := func(expr ast.Expr) string { return goTypeKey(expr, dir, imports) }
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				if d.Tok != token.TYPE || external {
					continue
				}
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					st, ok := ts.Type.(*ast.StructType)
					if !ok {
						continue
					}
					info := &goTypeInfo{Name: ts.Name.Name, Package: f.Name.Name, Dir: dir, File: file, Members: map[string]bool{}}
					for _, field := range st.Fields.List {
						if len(field.Names) == 0 {
							info.Open = true
							if base := goBaseTypeName(field.Type); base != "" {
								info.Members[base] = true
							}
							continue
						}
						for _, n := range field.Names {
							info.Members[n.Name] = true
						}
					}
					key := dir + "#" + ts.Name.Name
					if prev, dup := idx.types[key]; dup {
						prev.Open = true
						continue
					}
					idx.types[key] = info
				}
			case *ast.FuncDecl:
				if d.Recv != nil && len(d.Recv.List) == 1 && !external {
					if base := goBaseTypeName(d.Recv.List[0].Type); base != "" {
						key := dir + "#" + base
						methods[key] = append(methods[key], d.Name.Name)
					}
				}
			}
		}
		vars := map[string]string{}
		record := func(name, key string) {
			if name == "" || name == "_" {
				return
			}
			if prev, seen := vars[name]; seen && prev != key {
				key = ""
			}
			vars[name] = key
		}
		recordFields := func(list *ast.FieldList) {
			if list == nil {
				return
			}
			for _, field := range list.List {
				key := keyOf(field.Type)
				for _, n := range field.Names {
					record(n.Name, key)
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				recordFields(x.Recv)
				recordFields(x.Type.Params)
				recordFields(x.Type.Results)
			case *ast.FuncLit:
				recordFields(x.Type.Params)
				recordFields(x.Type.Results)
			case *ast.ValueSpec:
				for i, n := range x.Names {
					key := ""
					if x.Type != nil {
						key = keyOf(x.Type)
					} else if i < len(x.Values) {
						key = goLiteralTypeKey(x.Values[i], keyOf)
					}
					record(n.Name, key)
				}
			case *ast.AssignStmt:
				if x.Tok != token.DEFINE {
					return true
				}
				for i, lhs := range x.Lhs {
					id, ok := lhs.(*ast.Ident)
					if !ok {
						continue
					}
					key := ""
					if len(x.Lhs) == len(x.Rhs) {
						key = goLiteralTypeKey(x.Rhs[i], keyOf)
					}
					record(id.Name, key)
				}
			case *ast.RangeStmt:
				if x.Tok == token.DEFINE {
					for _, e := range []ast.Expr{x.Key, x.Value} {
						if id, ok := e.(*ast.Ident); ok {
							record(id.Name, "")
						}
					}
				}
			case *ast.TypeSwitchStmt:
				if a, ok := x.Assign.(*ast.AssignStmt); ok {
					for _, lhs := range a.Lhs {
						if id, ok := lhs.(*ast.Ident); ok {
							record(id.Name, "")
						}
					}
					return false
				}
			}
			return true
		})
		idx.vars[file] = vars
	}
	for key, list := range methods {
		if info := idx.types[key]; info != nil {
			for _, m := range list {
				info.Members[m] = true
			}
		}
	}
	return idx
}

var goHTTPLibrary = regexp.MustCompile(`(?:^|/)(?:gin-gonic/gin|labstack/echo|gofiber/fiber|go-resty/resty|gavv/httpexpect|valyala/fasthttp)(?:/|$)`)

// goHTTPImport reports whether an import path gives a package an HTTP layer:
// a server, recorder or client that produces or reads status codes.
func goHTTPImport(p string) bool {
	return p == "net/http" || strings.HasPrefix(p, "net/http/") || goHTTPLibrary.MatchString(p)
}

// DirectCallTest reports whether file is a parsed Go test file whose package
// has no HTTP layer. Its tests call Go functions directly and observe their
// returned values and errors, never an HTTP status code.
func (idx *GoMemberIndex) DirectCallTest(file string) bool {
	if idx == nil || !strings.HasSuffix(file, "_test.go") {
		return false
	}
	if _, parsed := idx.vars[file]; !parsed {
		return false
	}
	return !idx.httpDirs[path.Dir(file)]
}

func goFileImports(f *ast.File, modules []goModule) map[string]string {
	out := map[string]string{}
	for _, spec := range f.Imports {
		p, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		dir := ""
		for _, m := range modules {
			if p == m.path || strings.HasPrefix(p, m.path+"/") {
				dir = path.Join(m.root, strings.TrimPrefix(strings.TrimPrefix(p, m.path), "/"))
				break
			}
		}
		name := path.Base(p)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name == "_" || name == "." {
			continue
		}
		out[name] = dir
	}
	return out
}

// goTypeKey resolves a type expression to "dir#Name" for named types declared
// in a snapshot module; anything else (builtins, external packages, generics,
// slices, maps) yields "".
func goTypeKey(expr ast.Expr, dir string, imports map[string]string) string {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	switch t := expr.(type) {
	case *ast.Ident:
		if !isGoBuiltinType(t.Name) {
			return dir + "#" + t.Name
		}
	case *ast.SelectorExpr:
		pkg, ok := t.X.(*ast.Ident)
		if !ok {
			return ""
		}
		if d := imports[pkg.Name]; d != "" {
			return d + "#" + t.Sel.Name
		}
	}
	return ""
}

func goLiteralTypeKey(expr ast.Expr, keyOf func(ast.Expr) string) string {
	if u, ok := expr.(*ast.UnaryExpr); ok && u.Op == token.AND {
		expr = u.X
	}
	if lit, ok := expr.(*ast.CompositeLit); ok && lit.Type != nil {
		return keyOf(lit.Type)
	}
	return ""
}

func goBaseTypeName(expr ast.Expr) string {
	for {
		switch t := expr.(type) {
		case *ast.StarExpr:
			expr = t.X
		case *ast.IndexExpr:
			expr = t.X
		case *ast.IndexListExpr:
			expr = t.X
		case *ast.SelectorExpr:
			return t.Sel.Name
		case *ast.Ident:
			return t.Name
		default:
			return ""
		}
	}
}

func isGoBuiltinType(name string) bool {
	switch name {
	case "bool", "byte", "complex64", "complex128", "error", "float32", "float64",
		"int", "int8", "int16", "int32", "int64", "rune", "string",
		"uint", "uint8", "uint16", "uint32", "uint64", "uintptr", "any", "comparable":
		return true
	}
	return false
}

var (
	goMemberRef = regexp.MustCompile(`(?:^|[^A-Za-z0-9_.])([a-z_][A-Za-z0-9_]*)\.([A-Z][A-Za-z0-9_]*)\b`)
	goAddVerb   = regexp.MustCompile(`(?i)\b(?:add|adds|adding|added|introduce|introduces|introducing|extend|extends|extending|declare|declares|create|creates|new)\b`)
)

// goMemberIssues reports `var.Member` references in a plan for a Go file when
// every declaration of var in that file has the same snapshot struct type and
// that type has no such field or method. Plans that target the type's own
// package, or that say they add the member, are left alone.
func goMemberIssues(p FilePlan, idx *GoMemberIndex) []string {
	if idx == nil || (p.Action != domain.ActionModify && p.Action != domain.ActionAdd) || !strings.HasSuffix(p.File, ".go") {
		return nil
	}
	vars := idx.vars[p.File]
	if len(vars) == 0 {
		return nil
	}
	fields := append([]string{p.Summary, p.TargetBehavior, p.DesignRationale}, p.Steps...)
	fields = append(fields, p.ProposedChanges...)
	fields = append(fields, p.AcceptanceChecks...)
	text := strings.Join(fields, "\n")
	seen := map[string]bool{}
	var issues []string
	for _, m := range goMemberRef.FindAllStringSubmatch(text, -1) {
		name, member := m[1], m[2]
		key := vars[name]
		info := idx.types[key]
		if key == "" || info == nil || info.Open || info.Members[member] || info.Dir == path.Dir(p.File) || seen[name+"."+member] {
			continue
		}
		seen[name+"."+member] = true
		if proposesMember(text, member, info.Name) {
			continue
		}
		members := make([]string, 0, len(info.Members))
		for k := range info.Members {
			members = append(members, k)
		}
		sort.Strings(members)
		if len(members) > 30 {
			members = append(members[:30], "...")
		}
		issues = append(issues, fmt.Sprintf("Go member mismatch (%s): %s is %s.%s (declared in %s), which has no field or method %s. Existing members: %s. Rewrite every mention to use an existing member, or add an explicit step that adds %s to %s.", p.File, name, info.Package, info.Name, info.File, member, strings.Join(members, ", "), member, info.Name))
	}
	return issues
}

// proposesMember reports whether a sentence adds member to the type: it names
// the member, uses an add verb, and names the type or calls the member a
// field or method. "Add d.Reason to the UPDATE" only uses the member.
func proposesMember(text, member, typeName string) bool {
	word := regexp.MustCompile(`\b` + regexp.QuoteMeta(member) + `\b`)
	owner := regexp.MustCompile(`(?i)\b(?:` + regexp.QuoteMeta(typeName) + `|fields?|members?|methods?|propert(?:y|ies))\b`)
	for _, sentence := range planSentences(text) {
		if word.MatchString(sentence) && goAddVerb.MatchString(sentence) && owner.MatchString(sentence) {
			return true
		}
	}
	return false
}

// validatePlanGoMembers rejects a plan whose text uses a member that the
// variable's real Go type does not have.
func validatePlanGoMembers(p FilePlan, tools SourceTools) error {
	catalog, ok := tools.(GoMemberCatalog)
	if !ok {
		return nil
	}
	if issues := goMemberIssues(p, catalog.GoMemberIndex()); len(issues) > 0 {
		return fmt.Errorf("%w: %s", ErrAgentPlanIncomplete, strings.Join(issues, " "))
	}
	return nil
}
