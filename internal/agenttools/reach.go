package agenttools

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/planning"
)

// reachIndex holds the Go import graph of the snapshot: which package each
// .go file belongs to, which packages of the snapshot's modules it imports,
// and which packages the program's entry points (package main) reach through
// production imports. Imports are exact language facts, unlike call
// relations, which miss wiring through function values and interfaces. Files
// in other languages get no reach facts.
type reachIndex struct {
	dir       map[string]string          // .go file -> package directory
	module    map[string]string          // .go file -> module root directory
	imports   map[string]map[string]bool // .go file -> imported package directories in the snapshot
	prodFiles map[string][]string        // package directory -> production .go files
	hasMain   map[string]bool            // module root -> holds a package main
	reached   map[string]bool            // package directory -> reached from an entry point
	support   map[string]bool            // package directory -> test infrastructure no entry point reaches
}

type goModule struct{ root, path string }

func isGoTestFile(file string) bool { return strings.HasSuffix(file, "_test.go") }

func (s *Snapshot) reach() *reachIndex {
	s.reachOnce.Do(func() {
		r := &reachIndex{
			dir:       map[string]string{},
			module:    map[string]string{},
			imports:   map[string]map[string]bool{},
			prodFiles: map[string][]string{},
			hasMain:   map[string]bool{},
			reached:   map[string]bool{},
			support:   map[string]bool{},
		}
		var modules []goModule
		for file, content := range s.files {
			if path.Base(file) != "go.mod" {
				continue
			}
			for _, line := range strings.Split(content, "\n") {
				fields := strings.Fields(line)
				if len(fields) == 2 && fields[0] == "module" {
					modules = append(modules, goModule{root: path.Dir(file), path: strings.Trim(fields[1], `"`)})
					break
				}
			}
		}
		byRoot := append([]goModule(nil), modules...)
		sort.Slice(byRoot, func(i, j int) bool { return len(byRoot[i].root) > len(byRoot[j].root) })
		byPath := append([]goModule(nil), modules...)
		sort.Slice(byPath, func(i, j int) bool { return len(byPath[i].path) > len(byPath[j].path) })
		moduleOf := func(file string) (string, bool) {
			for _, m := range byRoot {
				if m.root == "." || strings.HasPrefix(file, m.root+"/") {
					return m.root, true
				}
			}
			return "", false
		}
		// An import path of any module in the snapshot names a directory.
		dirOf := func(ip string) (string, bool) {
			for _, m := range byPath {
				if ip == m.path || strings.HasPrefix(ip, m.path+"/") {
					return path.Join(m.root, strings.TrimPrefix(strings.TrimPrefix(ip, m.path), "/")), true
				}
			}
			return "", false
		}
		files := make([]string, 0, len(s.files))
		for file := range s.files {
			if strings.HasSuffix(file, ".go") {
				files = append(files, file)
			}
		}
		sort.Strings(files)
		fset := token.NewFileSet()
		var mains []string
		for _, file := range files {
			root, ok := moduleOf(file)
			if !ok {
				continue
			}
			parsed, err := parser.ParseFile(fset, file, s.files[file], parser.ImportsOnly)
			if err != nil {
				continue
			}
			dir := path.Dir(file)
			r.dir[file] = dir
			r.module[file] = root
			if !isGoTestFile(file) {
				r.prodFiles[dir] = append(r.prodFiles[dir], file)
				if parsed.Name.Name == "main" {
					r.hasMain[root] = true
					mains = append(mains, dir)
				}
			}
			local := map[string]bool{}
			for _, spec := range parsed.Imports {
				ip, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					continue
				}
				if target, ok := dirOf(ip); ok && target != dir {
					local[target] = true
				}
			}
			r.imports[file] = local
		}
		// Reach from the entry points through production imports only.
		queue := append([]string(nil), mains...)
		for _, dir := range queue {
			r.reached[dir] = true
		}
		for len(queue) > 0 {
			dir := queue[0]
			queue = queue[1:]
			for _, f := range r.prodFiles[dir] {
				for target := range r.imports[f] {
					if !r.reached[target] {
						r.reached[target] = true
						queue = append(queue, target)
					}
				}
			}
		}
		// Tests are the second root of the graph. A package no entry point
		// reaches but a test of another package imports, directly or through
		// production imports, is test infrastructure (fakes, mocks, fixtures):
		// a change to the code it stands in for may have to reach it. Imports
		// never hold the importer's own directory, so a package exercised only
		// by its own tests stays unreached.
		queue = queue[:0]
		for file, targets := range r.imports {
			if !isGoTestFile(file) {
				continue
			}
			for target := range targets {
				if !r.reached[target] && !r.support[target] {
					r.support[target] = true
					queue = append(queue, target)
				}
			}
		}
		for len(queue) > 0 {
			dir := queue[0]
			queue = queue[1:]
			for _, f := range r.prodFiles[dir] {
				for target := range r.imports[f] {
					if !r.reached[target] && !r.support[target] {
						r.support[target] = true
						queue = append(queue, target)
					}
				}
			}
		}
		s.reachIdx = r
	})
	return s.reachIdx
}

// ProductionReach reports whether an entry point of the program (a package
// main) reaches the package of a Go production file through production
// imports. Known is false for files the Go import graph does not hold, for
// test files, for test infrastructure (a package no entry point reaches that
// tests of other packages import), and for a package no entry point reaches
// in a module that has none: a library is reached from outside the snapshot.
func (s *Snapshot) ProductionReach(file string) (reached, known bool) {
	if s == nil || isGoTestFile(file) {
		return false, false
	}
	r := s.reach()
	dir, ok := r.dir[file]
	if !ok {
		return false, false
	}
	if r.reached[dir] {
		return true, true
	}
	if r.support[dir] || !r.hasMain[r.module[file]] {
		return false, false
	}
	return false, true
}

// TestReach lists the production files a test can reach. For a Go test: the
// files of its own package and of every package of the snapshot it imports,
// directly or through the imports of production packages. For a JavaScript or
// TypeScript test: the non-test scripts it imports, directly or transitively,
// through relative specifiers and tsconfig path aliases. Known is false for
// files no import graph holds and for tests that reach no file of the snapshot.
func (s *Snapshot) TestReach(file string) (map[string]bool, bool) {
	if s == nil {
		return nil, false
	}
	if isScriptTestFile(file) {
		return s.scriptTestReach(file)
	}
	if !isGoTestFile(file) {
		return nil, false
	}
	r := s.reach()
	own, ok := r.dir[file]
	if !ok {
		return nil, false
	}
	seen := map[string]bool{own: true}
	queue := []string{own}
	for target := range r.imports[file] {
		if !seen[target] {
			seen[target] = true
			queue = append(queue, target)
		}
	}
	reached := map[string]bool{}
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		for _, f := range r.prodFiles[dir] {
			reached[f] = true
			for target := range r.imports[f] {
				if !seen[target] {
					seen[target] = true
					queue = append(queue, target)
				}
			}
		}
	}
	if len(reached) == 0 {
		// A test that reaches no package of the snapshot checks the program
		// from outside (files, HTTP, a database); imports say nothing about it.
		return nil, false
	}
	return reached, true
}

// TestsReaching lists, in path order, the tests whose static import reach
// holds a production file (TestReach), with the facts a planner ranks them
// by: whether the test belongs to the file's package or imports it directly
// (a script test: imports the file itself), how many production files it
// reaches, and which functions and methods declared in the file a Go test
// calls by name.
func (s *Snapshot) TestsReaching(file string) []planning.ReachingTest {
	if s == nil || file == "" || isGoTestFile(file) || isScriptTestFile(file) {
		return nil
	}
	r := s.reach()
	var tests []string
	for f := range r.dir {
		if isGoTestFile(f) {
			tests = append(tests, f)
		}
	}
	if isScriptFile(file) {
		// A script under a tests directory that other tests import is a
		// helper, not a test of its own.
		helpers := map[string]bool{}
		for f, targets := range s.scripts().imports {
			if isScriptTestFile(f) {
				for _, target := range targets {
					helpers[target] = true
				}
			}
		}
		for f := range s.files {
			if isScriptTestFile(f) && !helpers[f] {
				tests = append(tests, f)
			}
		}
	}
	sort.Strings(tests)
	where := map[string][2]string{}
	for _, a := range s.artifacts {
		if _, seen := where[a.File]; !seen && a.Module != "" {
			where[a.File] = [2]string{a.Module, a.Layer}
		}
	}
	var out []planning.ReachingTest
	for _, t := range tests {
		reached, known := s.TestReach(t)
		if !known || !reached[file] {
			continue
		}
		fact := planning.ReachingTest{File: t, Module: where[t][0], Layer: where[t][1], Reach: len(reached)}
		if isGoTestFile(t) {
			dir := r.dir[file]
			fact.Direct = r.dir[t] == dir || r.imports[t][dir]
			fact.Calls = s.goTestCalls(t, file)
			fact.Through = s.goTestThrough(t, file, reached, fact.Calls)
		} else {
			for _, target := range s.scripts().imports[t] {
				if target == file {
					fact.Direct = true
				}
			}
		}
		out = append(out, fact)
	}
	return out
}

// goTestCalls lists the functions and methods declared in a Go production
// file that a Go test calls by name, leaving out the wiring an entry point
// (package main) also calls, such as a constructor or route registration:
// calling those alone shows no behaviour of the file under test. Names are
// not resolved to types, so a method of another type with the same name also
// counts.
func (s *Snapshot) goTestCalls(test, file string) []string {
	s.goCalls()
	s.goDecls()
	called := s.callNames[test]
	seen := map[string]bool{}
	var out []string
	for _, name := range s.declNames[file] {
		if called[name] && !s.wiringNames[name] && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// goCalls parses the Go files once for the names each test file calls and the
// names a package main calls (wiring).
func (s *Snapshot) goCalls() {
	s.callOnce.Do(func() {
		s.callNames = map[string]map[string]bool{}
		s.wiringNames = map[string]bool{}
		fset := token.NewFileSet()
		for f, content := range s.files {
			if !strings.HasSuffix(f, ".go") {
				continue
			}
			tree, err := parser.ParseFile(fset, f, content, parser.SkipObjectResolution)
			if err != nil {
				continue
			}
			switch {
			case isGoTestFile(f):
				s.callNames[f] = goCallNames(tree)
			case tree.Name.Name == "main":
				for name := range goCallNames(tree) {
					s.wiringNames[name] = true
				}
			}
		}
	})
}

// goFuncCalls is one production declaration of a function or method name and
// the names its body calls.
type goFuncCalls struct {
	file  string
	calls map[string]bool
}

// goDecls parses the Go production files once: the functions and methods each
// declares, and the names each declaration's body calls.
func (s *Snapshot) goDecls() {
	s.declOnce.Do(func() {
		s.declNames = map[string][]string{}
		s.funcCalls = map[string][]goFuncCalls{}
		files := make([]string, 0, len(s.files))
		for f := range s.files {
			if strings.HasSuffix(f, ".go") && !isGoTestFile(f) {
				files = append(files, f)
			}
		}
		sort.Strings(files)
		fset := token.NewFileSet()
		for _, f := range files {
			tree, err := parser.ParseFile(fset, f, s.files[f], parser.SkipObjectResolution)
			if err != nil {
				continue
			}
			for _, d := range tree.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Name.Name == "_" || fn.Name.Name == "init" {
					continue
				}
				s.declNames[f] = append(s.declNames[f], fn.Name.Name)
				calls := map[string]bool{}
				if fn.Body != nil {
					calls = goCallNames(fn.Body)
				}
				s.funcCalls[fn.Name.Name] = append(s.funcCalls[fn.Name.Name], goFuncCalls{file: f, calls: calls})
			}
		}
	})
}

// GoFuncNames lists, sorted, the functions and methods declared in a Go
// production file of the snapshot.
func (s *Snapshot) GoFuncNames(file string) []string {
	if s == nil || !strings.HasSuffix(file, ".go") || isGoTestFile(file) {
		return nil
	}
	s.goDecls()
	seen := map[string]bool{}
	var out []string
	for _, name := range s.declNames[file] {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// GoFuncFiles lists the Go production files that declare a function or
// method of this name (receivers are not told apart).
func (s *Snapshot) GoFuncFiles(name string) []string {
	if s == nil || name == "" {
		return nil
	}
	s.goDecls()
	seen := map[string]bool{}
	var out []string
	for _, d := range s.funcCalls[name] {
		if !seen[d.file] {
			seen[d.file] = true
			out = append(out, d.file)
		}
	}
	sort.Strings(out)
	return out
}

// goTestThrough lists the functions and methods declared in a Go production
// file that a Go test reaches through one production function it calls by
// name: an integration test that calls a service method which calls the
// store method of another name. Only declarations inside the test's static
// reach count, the wiring an entry point also calls is left out on both
// steps, and names the test calls directly are not repeated. Names are not
// resolved to types.
func (s *Snapshot) goTestThrough(test, file string, reached map[string]bool, direct []string) []string {
	s.goCalls()
	s.goDecls()
	declared := map[string]bool{}
	for _, name := range s.declNames[file] {
		declared[name] = true
	}
	skip := map[string]bool{}
	for _, name := range direct {
		skip[name] = true
	}
	found := map[string]bool{}
	for name := range s.callNames[test] {
		if s.wiringNames[name] {
			continue
		}
		for _, decl := range s.funcCalls[name] {
			if !reached[decl.file] {
				continue
			}
			for callee := range decl.calls {
				if declared[callee] && !skip[callee] && !s.wiringNames[callee] {
					found[callee] = true
				}
			}
		}
	}
	out := make([]string, 0, len(found))
	for name := range found {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// goCallNames lists the names a Go syntax tree calls: plain functions,
// selected functions and methods, and generic instantiations.
func goCallNames(tree ast.Node) map[string]bool {
	names := map[string]bool{}
	ast.Inspect(tree, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			switch fn := call.Fun.(type) {
			case *ast.Ident:
				names[fn.Name] = true
			case *ast.SelectorExpr:
				names[fn.Sel.Name] = true
			case *ast.IndexExpr:
				if id, ok := fn.X.(*ast.Ident); ok {
					names[id.Name] = true
				}
			}
		}
		return true
	})
	return names
}
