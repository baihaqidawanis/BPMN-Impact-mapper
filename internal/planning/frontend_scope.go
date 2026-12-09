package planning

import (
	"fmt"
	"sort"
	"strings"
)

// ClientReachCatalog links client code to the server code its HTTP calls
// reach through the routes both name.
type ClientReachCatalog interface {
	// ClientReach lists, per Go production file, the functions and methods
	// the HTTP calls of a script file reach. Known is false for a file that
	// names no route the snapshot registers.
	ClientReach(file string) (map[string]map[string]bool, bool)
}

// ClientReachIndex is optionally implemented by SourceTools. It lists the
// script files of the snapshot whose HTTP calls reach a Go function.
type ClientReachIndex interface {
	ClientFilesReaching(goFile, name string) []string
}

const unconnectedClientRationale = "Route facts: the API routes this file calls reach none of the functions the plans edit (%s). "

// ConnectFrontendTargets applies the route facts to the Analyst's frontend
// targets once the Go production files are planned, before the frontend is
// planned. When the revision edits Go production code and some RELEVANT
// frontend file's HTTP calls reach a function those plans name (or, for a
// file whose plans name none, any of the file's functions), a RELEVANT
// frontend file whose calls reach none of them is demoted to WEAK: it calls
// other server code, so the planned behaviour does not pass through it. When
// no kept frontend file reaches them, the facts cannot tell whether the
// frontend or the server plans miss the process, and nothing changes, unless
// another script file of the snapshot reaches a function the plans name: then
// the server plans meet the client code that runs the step, and the kept
// files that reach none are demoted as above. Nothing changes for a frontend
// file without route facts or a revision that edits no Go code.
func (e FocusedEngine) ConnectFrontendTargets(b EvidenceBundle, decisions []CandidateDecision, plans []FilePlan) []CandidateDecision {
	clients, ok := e.Tools.(ClientReachCatalog)
	decls, ok2 := e.Tools.(GoDeclCatalog)
	if !ok || !ok2 {
		return decisions
	}
	plansOf := map[string][]FilePlan{}
	for _, p := range plans {
		if editAction(p.Action) && isGoSourcePath(p.File) && productionTarget(p.File, p.Module, p.Layer) {
			plansOf[p.File] = append(plansOf[p.File], p)
		}
	}
	if len(plansOf) == 0 {
		return decisions
	}
	files := make([]string, 0, len(plansOf))
	for f := range plansOf {
		files = append(files, f)
	}
	sort.Strings(files)
	targets := map[string]map[string]bool{} // edited Go file -> functions that change
	named := map[string]map[string]bool{}   // edited Go file -> functions its plans name
	var described []string
	for _, f := range files {
		declared := map[string]bool{}
		for _, name := range decls.GoFuncNames(f) {
			declared[name] = true
		}
		names := plannedGoFunctions(plansOf[f], declared)
		if len(names) > 0 {
			named[f] = names
		}
		label := f
		if len(names) == 0 {
			names = declared
		} else {
			list := make([]string, 0, len(names))
			for name := range names {
				list = append(list, name)
			}
			sort.Strings(list)
			label = strings.Join(list, ", ") + " in " + f
		}
		targets[f] = names
		described = append(described, label)
	}
	layers := map[string][2]string{}
	for _, ch := range b.Changes {
		for _, c := range ch.Candidates {
			if _, seen := layers[c.File]; !seen {
				layers[c.File] = [2]string{c.Module, c.Layer}
			}
		}
	}
	frontend := func(d CandidateDecision) bool {
		ml := layers[d.File]
		return d.Verdict == VerdictRelevant && productionTarget(d.File, ml[0], ml[1]) && lightFileRole(d.File, ml[0], ml[1]) == "frontend"
	}
	connected := map[string]bool{}
	known := map[string]bool{}
	anyConnected := false
	for _, d := range decisions {
		if _, seen := known[d.File]; seen || !frontend(d) {
			continue
		}
		reach, ok := clients.ClientReach(d.File)
		known[d.File] = ok
		for f, names := range targets {
			for name := range names {
				if reach[f][name] {
					connected[d.File] = true
				}
			}
		}
		anyConnected = anyConnected || connected[d.File]
	}
	// When no kept frontend file reaches the planned functions, the facts do
	// not tell whether the frontend or the server plans miss the process.
	if !anyConnected && !reachedElsewhere(e.Tools, named) {
		return decisions
	}
	out := append([]CandidateDecision(nil), decisions...)
	for i := range out {
		d := &out[i]
		if !frontend(*d) || !known[d.File] || connected[d.File] {
			continue
		}
		d.Verdict = VerdictWeak
		rationale := []rune(fmt.Sprintf(unconnectedClientRationale, strings.Join(described, "; ")) + d.Rationale)
		d.Rationale = string(rationale[:min(len(rationale), maxRationaleRunes)])
	}
	return out
}

// reachedElsewhere reports whether some script file of the snapshot reaches a
// function an edit plan names.
func reachedElsewhere(tools SourceTools, named map[string]map[string]bool) bool {
	index, ok := tools.(ClientReachIndex)
	if !ok {
		return false
	}
	for f, names := range named {
		for name := range names {
			if len(index.ClientFilesReaching(f, name)) > 0 {
				return true
			}
		}
	}
	return false
}
