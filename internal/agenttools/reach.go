package agenttools

import (
	"go/parser"
	"go/token"
	"path"
	"sort"
	"strconv"
	"strings"
)

// reachIndex holds the Go import graph of the snapshot: which package each
// .go file belongs to and which module-local packages it imports. Imports are
// exact language facts, unlike call relations, which miss wiring through
// function values and interfaces. Files in other languages get no reach facts.
type reachIndex struct {
	dir        map[string]string          // .go file -> package directory
	main       map[string]bool            // package directory -> package main
	imports    map[string]map[string]bool // .go file -> imported local package directories
	prodFiles  map[string][]string        // package directory -> production .go files
	prodImport map[string]int             // package directory -> production files outside it that import it
	testReach  map[string]int             // package directory -> test files in it or importing it
}

func isGoTestFile(file string) bool { return strings.HasSuffix(file, "_test.go") }

func (s *Snapshot) reach() *reachIndex {
	s.reachOnce.Do(func() {
		r := &reachIndex{
			dir:        map[string]string{},
			main:       map[string]bool{},
			imports:    map[string]map[string]bool{},
			prodFiles:  map[string][]string{},
			prodImport: map[string]int{},
			testReach:  map[string]int{},
		}
		// module root directory -> module path, from every go.mod.
		modules := map[string]string{}
		for file, content := range s.files {
			if path.Base(file) != "go.mod" {
				continue
			}
			for _, line := range strings.Split(content, "\n") {
				fields := strings.Fields(line)
				if len(fields) == 2 && fields[0] == "module" {
					modules[path.Dir(file)] = strings.Trim(fields[1], `"`)
					break
				}
			}
		}
		roots := make([]string, 0, len(modules))
		for root := range modules {
			roots = append(roots, root)
		}
		// Longest root first, so a nested module wins.
		sort.Slice(roots, func(i, j int) bool { return len(roots[i]) > len(roots[j]) })
		moduleOf := func(file string) (string, string, bool) {
			for _, root := range roots {
				if root == "." || strings.HasPrefix(file, root+"/") {
					return root, modules[root], true
				}
			}
			return "", "", false
		}
		files := make([]string, 0, len(s.files))
		for file := range s.files {
			if strings.HasSuffix(file, ".go") {
				files = append(files, file)
			}
		}
		sort.Strings(files)
		fset := token.NewFileSet()
		for _, file := range files {
			root, module, ok := moduleOf(file)
			if !ok {
				continue
			}
			parsed, err := parser.ParseFile(fset, file, s.files[file], parser.ImportsOnly)
			if err != nil {
				continue
			}
			dir := path.Dir(file)
			r.dir[file] = dir
			if !isGoTestFile(file) {
				r.prodFiles[dir] = append(r.prodFiles[dir], file)
				if parsed.Name.Name == "main" {
					r.main[dir] = true
				}
			}
			local := map[string]bool{}
			for _, spec := range parsed.Imports {
				ip, err := strconv.Unquote(spec.Path.Value)
				if err != nil || (ip != module && !strings.HasPrefix(ip, module+"/")) {
					continue
				}
				target := path.Join(root, strings.TrimPrefix(strings.TrimPrefix(ip, module), "/"))
				if target != dir {
					local[target] = true
				}
			}
			r.imports[file] = local
		}
		for file, local := range r.imports {
			dir := r.dir[file]
			if isGoTestFile(file) {
				r.testReach[dir]++
				for target := range local {
					r.testReach[target]++
				}
				continue
			}
			for target := range local {
				r.prodImport[target]++
			}
		}
		s.reachIdx = r
	})
	return s.reachIdx
}

// FileCallers counts, for a Go file, the production files outside its package
// that import the package and the test files that sit in or import it. A
// package main is an entry point and counts as reached by production. Known
// is false for files the Go import graph does not hold.
func (s *Snapshot) FileCallers(file string) (production, test int, known bool) {
	if s == nil {
		return 0, 0, false
	}
	r := s.reach()
	dir, ok := r.dir[file]
	if !ok || isGoTestFile(file) {
		return 0, 0, false
	}
	production = r.prodImport[dir]
	if r.main[dir] {
		production++
	}
	return production, r.testReach[dir], true
}

// TestReach lists the production Go files a Go test can reach: the files of
// its own package and of every module-local package it imports, directly or
// through the imports of production packages. Known is false for files the Go
// import graph does not hold and for tests that import no package of their
// module.
func (s *Snapshot) TestReach(file string) (map[string]bool, bool) {
	if s == nil || !isGoTestFile(file) {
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
		// A test that reaches no package of its module checks the program
		// from outside (files, HTTP, a database); imports say nothing about it.
		return nil, false
	}
	return reached, true
}
