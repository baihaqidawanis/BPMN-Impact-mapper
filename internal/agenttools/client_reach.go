package agenttools

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// goRoute is an HTTP route a Go production file registers: a call whose
// first argument is a path literal and whose last argument names the handler
// function or method, as in r.Post("/orders/{id}/cancel", h.cancel) or
// mux.HandleFunc("POST /orders", h.create). Parameters are empty segments.
type goRoute struct {
	segments []string
	handler  string
	dir      string
}

// routeHops bounds how deep the calls of a handler are followed.
const routeHops = 3

var (
	scriptQuoted   = regexp.MustCompile(`["'](/[^"'\s]*)["']`)
	scriptTemplate = regexp.MustCompile("`([^`]*)`")
	scriptHole     = regexp.MustCompile(`\$\{[^}]*\}`)
	routeMethod    = regexp.MustCompile(`^[A-Z]+\s+`)
	routeLiteral   = regexp.MustCompile(`^[A-Za-z0-9_.~-]+$`)
)

// routeSegments splits a route path into segments; a parameter, a template
// hole or anything that is not a plain path word is an empty segment, which
// matches any segment. ok is false for a path without a word segment.
func routeSegments(p string) ([]string, bool) {
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	var out []string
	word := false
	for _, part := range strings.Split(p, "/") {
		if part == "" {
			continue
		}
		if !routeLiteral.MatchString(part) || strings.HasPrefix(part, ":") {
			out = append(out, "")
			continue
		}
		out = append(out, part)
		if strings.IndexFunc(part, func(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }) >= 0 {
			word = true
		}
	}
	return out, word
}

// routeMatch aligns a client path and a server route at their last segments
// (either may carry a prefix the other leaves to a base URL or a route group)
// and requires every aligned word to agree, with at least one word on both.
func routeMatch(client, server []string) bool {
	n := min(len(client), len(server))
	if n == 0 {
		return false
	}
	a, b := client[len(client)-n:], server[len(server)-n:]
	word := false
	for i := range n {
		if a[i] == "" || b[i] == "" {
			continue
		}
		if a[i] != b[i] {
			return false
		}
		word = true
	}
	return word
}

// goRoutes lists the HTTP routes the Go production files register. A route
// registered inside a group function literal, r.Route("/orders", func(r) {
// r.Post("/{id}/cancel", h.cancel) }), carries the group's path; one mounted
// through a router function, r.Mount("/master-data", h.Routes()), carries the
// mount path (functions are matched by name).
func (s *Snapshot) goRoutes() []goRoute {
	s.routeOnce.Do(func() {
		files := make([]string, 0, len(s.files))
		for f := range s.files {
			if strings.HasSuffix(f, ".go") && !isGoTestFile(f) {
				files = append(files, f)
			}
		}
		sort.Strings(files)
		type owned struct {
			route goRoute
			owner string // function whose body registers the route
		}
		type mount struct {
			prefix []string
			target string // router function the path prefixes
		}
		var routes []owned
		var mounts []mount
		fset := token.NewFileSet()
		for _, f := range files {
			tree, err := parser.ParseFile(fset, f, s.files[f], parser.SkipObjectResolution)
			if err != nil {
				continue
			}
			dir := path.Dir(f)
			var walk func(n ast.Node, prefix []string, owner string)
			walk = func(n ast.Node, prefix []string, owner string) {
				ast.Inspect(n, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok || len(call.Args) < 2 {
						return true
					}
					if _, ok := call.Fun.(*ast.SelectorExpr); !ok {
						return true
					}
					lit, ok := call.Args[0].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						return true
					}
					value, err := strconv.Unquote(lit.Value)
					if err != nil {
						return true
					}
					value = routeMethod.ReplaceAllString(value, "")
					if !strings.HasPrefix(value, "/") {
						return true
					}
					segments, _ := routeSegments(value)
					full := append(append([]string(nil), prefix...), segments...)
					last := call.Args[len(call.Args)-1]
					if group, ok := last.(*ast.FuncLit); ok {
						walk(group.Body, full, owner)
						return false
					}
					if handler := goHandlerName(last); handler != "" {
						routes = append(routes, owned{goRoute{segments: full, handler: handler, dir: dir}, owner})
					} else if target := goMountTarget(last); target != "" {
						mounts = append(mounts, mount{full, target})
					}
					return true
				})
			}
			for _, d := range tree.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
					walk(fn.Body, nil, fn.Name.Name)
				}
			}
		}
		add := func(r goRoute) {
			for _, segment := range r.segments {
				if segment != "" {
					s.routeIdx = append(s.routeIdx, r)
					return
				}
			}
		}
		for _, r := range routes {
			add(r.route)
		}
		for _, m := range mounts {
			for _, r := range routes {
				if r.owner == m.target {
					add(goRoute{segments: append(append([]string(nil), m.prefix...), r.route.segments...), handler: r.route.handler, dir: r.route.dir})
				}
			}
		}
	})
	return s.routeIdx
}

// goHandlerName names the function a route argument refers to: h.cancel,
// cancel, or a conversion or wrapper around one, such as
// http.HandlerFunc(h.cancel).
func goHandlerName(expr ast.Expr) string {
	switch x := expr.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return x.Sel.Name
	case *ast.CallExpr:
		if len(x.Args) == 1 {
			return goHandlerName(x.Args[0])
		}
	}
	return ""
}

// goMountTarget names the router function a mount argument calls, through
// middleware wrappers: h.Routes() in auth.RequireAuth(h.Routes()).
func goMountTarget(expr ast.Expr) string {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return ""
	}
	if len(call.Args) == 0 {
		switch fn := call.Fun.(type) {
		case *ast.Ident:
			return fn.Name
		case *ast.SelectorExpr:
			return fn.Sel.Name
		}
		return ""
	}
	return goMountTarget(call.Args[len(call.Args)-1])
}

// ClientReach lists the Go functions and methods, per production file, that
// the HTTP calls of a script file reach: the path literals it holds (template
// holes match any segment) select the routes the snapshot registers, and from
// each route's handler the calls are followed by name for three steps,
// without the wiring an entry point also calls. Known is false for a file
// that is not a production script or names no registered route. Names are not
// resolved to types, so the reach is an upper bound.
func (s *Snapshot) ClientReach(file string) (map[string]map[string]bool, bool) {
	if s == nil || !isScriptFile(file) || isScriptTestFile(file) {
		return nil, false
	}
	content, ok := s.files[file]
	if !ok {
		return nil, false
	}
	var paths [][]string
	for _, m := range scriptQuoted.FindAllStringSubmatch(content, -1) {
		if segments, word := routeSegments(m[1]); word {
			paths = append(paths, segments)
		}
	}
	for _, m := range scriptTemplate.FindAllStringSubmatch(content, -1) {
		// A template path starts with "/" or with one hole (a base or
		// resource prefix) followed by "/".
		p := scriptHole.ReplaceAllString(m[1], "{}")
		if !strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "{}/") || strings.ContainsAny(p, " \t\n") {
			continue
		}
		if segments, word := routeSegments(p); word {
			paths = append(paths, segments)
		}
	}
	if len(paths) == 0 {
		return nil, false
	}
	s.goCalls()
	s.goDecls()
	type decl struct{ file, name string }
	reach := map[string]map[string]bool{}
	var frontier []decl
	visit := func(d decl) {
		if reach[d.file][d.name] {
			return
		}
		if reach[d.file] == nil {
			reach[d.file] = map[string]bool{}
		}
		reach[d.file][d.name] = true
		frontier = append(frontier, d)
	}
	for _, route := range s.goRoutes() {
		matched := false
		for _, p := range paths {
			if routeMatch(p, route.segments) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		local := false
		for _, d := range s.funcCalls[route.handler] {
			if path.Dir(d.file) == route.dir {
				local = true
				visit(decl{d.file, route.handler})
			}
		}
		if !local {
			for _, d := range s.funcCalls[route.handler] {
				visit(decl{d.file, route.handler})
			}
		}
	}
	if len(reach) == 0 {
		return nil, false
	}
	for hop := 0; hop < routeHops && len(frontier) > 0; hop++ {
		current := frontier
		frontier = nil
		for _, d := range current {
			for _, decls := range s.funcCalls[d.name] {
				if decls.file != d.file {
					continue
				}
				for callee := range decls.calls {
					if s.wiringNames[callee] {
						continue
					}
					for _, target := range s.funcCalls[callee] {
						visit(decl{target.file, callee})
					}
				}
			}
		}
	}
	return reach, true
}

// ClientFilesReaching lists the script files (tests excluded) of the snapshot
// whose HTTP calls reach the named function or method of a Go file.
func (s *Snapshot) ClientFilesReaching(goFile, name string) []string {
	if s == nil {
		return nil
	}
	s.clientIndexOnce.Do(func() {
		s.clientIndex = map[string]map[string][]string{}
		files := make([]string, 0, len(s.files))
		for f := range s.files {
			if isScriptFile(f) && !isScriptTestFile(f) {
				files = append(files, f)
			}
		}
		sort.Strings(files)
		for _, f := range files {
			reach, ok := s.ClientReach(f)
			if !ok {
				continue
			}
			for g, names := range reach {
				if s.clientIndex[g] == nil {
					s.clientIndex[g] = map[string][]string{}
				}
				for n := range names {
					s.clientIndex[g][n] = append(s.clientIndex[g][n], f)
				}
			}
		}
	})
	return s.clientIndex[goFile][name]
}
