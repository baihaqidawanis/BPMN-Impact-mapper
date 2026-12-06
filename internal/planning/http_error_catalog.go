package planning

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// HTTPErrorContract is an error class that a source HTTP client throws when a
// request fails. Callers of such a client never see the transport response:
// they catch the thrown error and read its status member. The contract is
// parsed from the snapshot, never from evaluation material.
type HTTPErrorContract struct {
	File        string   `json:"file"`
	Class       string   `json:"class"`
	StatusField string   `json:"status_field"`
	Throwers    []string `json:"throwers,omitempty"`
	Importers   []string `json:"importers,omitempty"`
	// DirectTransport lists importers that also call a transport (fetch,
	// axios, XMLHttpRequest) themselves, so a response object can exist there.
	DirectTransport []string `json:"direct_transport,omitempty"`
}

// HTTPErrorCatalog is optionally implemented by SourceTools.
type HTTPErrorCatalog interface {
	HTTPErrorContracts() []HTTPErrorContract
}

const maxHTTPErrorContracts = 3

var (
	jsErrorClass   = regexp.MustCompile(`(?m)^[ \t]*export\s+(?:default\s+)?class\s+([A-Za-z_$][\w$]*)\s+extends\s+[\w$.]*Error\b`)
	jsStatusMember = regexp.MustCompile(`(?m)\b(?:public|readonly|private|protected)\s+(?:readonly\s+)?(status|statusCode)\s*[:?,)]|\bthis\.(status|statusCode)\s*=|^[ \t]*(?:readonly\s+)?(status|statusCode)\s*[:!?]`)
	jsExportedName = regexp.MustCompile(`(?m)^[ \t]*export\s+(?:async\s+)?function\s*\*?\s*([A-Za-z_$][\w$]*)|^[ \t]*export\s+const\s+([A-Za-z_$][\w$]*)\s*=`)
	jsImportSpec   = regexp.MustCompile(`\bfrom\s+["']([^"']+)["']|\bimport\s*\(\s*["']([^"']+)["']\s*\)|\brequire\s*\(\s*["']([^"']+)["']\s*\)`)
)

func jsSourceFile(file string) bool {
	lower := strings.ToLower(strings.ReplaceAll(file, "\\", "/"))
	for _, skip := range []string{"node_modules/", "/dist/", "/build/", "/.next/", "/vendor/", "/coverage/"} {
		if strings.Contains("/"+lower, skip) {
			return false
		}
	}
	if strings.HasSuffix(lower, ".d.ts") {
		return false
	}
	switch path.Ext(lower) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		return true
	}
	return false
}

// classBody returns the text between the first "{" after start and its
// matching "}".
func classBody(src string, start int) string {
	open := strings.IndexByte(src[start:], '{')
	if open < 0 {
		return ""
	}
	depth := 0
	for i := start + open; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[start+open : i+1]
			}
		}
	}
	return src[start+open:]
}

// ParseHTTPErrorContracts finds exported error classes with a status member
// that some exported function of the same module throws, and the source files
// that import that module.
func ParseHTTPErrorContracts(files map[string]string) []HTTPErrorContract {
	var out []HTTPErrorContract
	for file, src := range files {
		if !jsSourceFile(file) {
			continue
		}
		for _, m := range jsErrorClass.FindAllStringSubmatchIndex(src, -1) {
			class := src[m[2]:m[3]]
			sm := jsStatusMember.FindStringSubmatch(classBody(src, m[1]))
			if sm == nil || !strings.Contains(src, "throw new "+class+"(") {
				continue
			}
			field := sm[1] + sm[2] + sm[3]
			var throwers []string
			for _, e := range jsExportedName.FindAllStringSubmatch(src, -1) {
				if name := e[1] + e[2]; name != "" && name != class {
					throwers = append(throwers, name)
				}
			}
			if len(throwers) == 0 {
				continue
			}
			out = append(out, HTTPErrorContract{File: filepathSlash(file), Class: class, StatusField: field, Throwers: throwers})
		}
	}
	for i := range out {
		for file, src := range files {
			if jsSourceFile(file) && filepathSlash(file) != out[i].File && importsModule(filepathSlash(file), src, out[i].File) {
				out[i].Importers = append(out[i].Importers, filepathSlash(file))
				if jsDirectTransport.MatchString(src) {
					out[i].DirectTransport = append(out[i].DirectTransport, filepathSlash(file))
				}
			}
		}
		sort.Strings(out[i].Importers)
		sort.Strings(out[i].DirectTransport)
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].Importers) != len(out[j].Importers) {
			return len(out[i].Importers) > len(out[j].Importers)
		}
		return out[i].File+out[i].Class < out[j].File+out[j].Class
	})
	return out
}

func filepathSlash(file string) string { return strings.ReplaceAll(file, "\\", "/") }

// importsModule reports whether src (at importer) imports module. Relative
// specifiers are resolved exactly; alias specifiers such as "@/lib/api" match
// a module whose extension-less path ends with the specifier without its
// alias prefix.
func importsModule(importer, src, module string) bool {
	target := strings.TrimSuffix(module, path.Ext(module))
	for _, m := range jsImportSpec.FindAllStringSubmatch(src, -1) {
		spec := m[1] + m[2] + m[3]
		if spec == "" {
			continue
		}
		spec = strings.TrimSuffix(spec, path.Ext(spec))
		if strings.HasPrefix(spec, ".") {
			resolved := path.Join(path.Dir(importer), spec)
			if resolved == target || resolved+"/index" == target {
				return true
			}
			continue
		}
		for _, alias := range []string{"@/", "~/", "#/", "src/"} {
			spec = strings.TrimPrefix(spec, alias)
		}
		if strings.Count(spec, "/") >= 1 && (target == spec || strings.HasSuffix(target, "/"+spec)) {
			return true
		}
	}
	return false
}

// HTTPErrorContextPlans renders the contracts of clients that a batch's
// candidate files import as read-only facts for the planner and reviewer.
func HTTPErrorContextPlans(bundle EvidenceBundle, contracts []HTTPErrorContract) []FilePlan {
	if len(contracts) == 0 {
		return nil
	}
	candidates := map[string]bool{}
	for _, ch := range bundle.Changes {
		for _, c := range ch.Candidates {
			candidates[filepathSlash(c.File)] = true
		}
	}
	var out []FilePlan
	for _, c := range contracts {
		var callers []string
		for _, imp := range c.Importers {
			if candidates[imp] {
				callers = append(callers, imp)
			}
		}
		if len(callers) == 0 {
			continue
		}
		out = append(out, FilePlan{
			File:           c.File,
			Action:         domain.ActionNoAction,
			TargetBehavior: "CURRENT HTTP CLIENT ERROR CONTRACT (read-only fact parsed from source; not a planning target). Code that calls this client handles a failed request by catching the thrown error and reading its status member; it never receives a transport response object.",
			Assumptions: []string{fmt.Sprintf("`%s` exports %s, which throw `%s` when a request fails; the failure status is the `%s` member of the caught `%s`. Candidate files importing this module: %s.",
				c.File, quotedList(c.Throwers), c.Class, c.StatusField, c.Class, quotedList(callers))},
		})
		if len(out) == maxHTTPErrorContracts {
			break
		}
	}
	return out
}

var (
	jsDirectTransport  = regexp.MustCompile(`\bfetch\s*\(|\baxios\b|\bXMLHttpRequest\b|\$\.ajax\b`)
	transportStatusRef = regexp.MustCompile(`\b(?:response|res|resp)\.(?:status|statusCode|ok)\b`)
)

// httpErrorIssues reports plan text that reads a transport response status in
// a file whose only HTTP client throws an error class instead of returning the
// response. A sentence that names the error class or a thrower describes the
// client itself and is left alone.
func httpErrorIssues(p FilePlan, contracts []HTTPErrorContract) []string {
	if p.Action != domain.ActionModify && p.Action != domain.ActionAdd {
		return nil
	}
	file := filepathSlash(p.File)
	fields := append([]string{p.Summary, p.TargetBehavior, p.DesignRationale}, p.Steps...)
	fields = append(fields, p.ProposedChanges...)
	fields = append(fields, p.AcceptanceChecks...)
	text := strings.Join(fields, "\n")
	for _, c := range contracts {
		if !containsString(c.Importers, file) || containsString(c.DirectTransport, file) {
			continue
		}
		for _, sentence := range planSentences(text) {
			ref := transportStatusRef.FindString(sentence)
			if ref == "" || strings.Contains(sentence, c.Class) || namesAny(sentence, c.Throwers) {
				continue
			}
			return []string{fmt.Sprintf("HTTP error contract mismatch (%s): this file imports %s from `%s`, which throw `%s` when a request fails, so no transport response reaches this code. Replace `%s` with the `%s` member of the caught `%s` (for example `err instanceof %s && err.%s === 409`).",
				p.File, quotedList(c.Throwers), c.File, c.Class, ref, c.StatusField, c.Class, c.Class, c.StatusField)}
		}
	}
	return nil
}

func namesAny(sentence string, names []string) bool {
	for _, n := range names {
		if regexp.MustCompile(`(?:^|[^\w$])` + regexp.QuoteMeta(n) + `\s*(?:<[^>]*>)?\s*\(`).MatchString(sentence) {
			return true
		}
	}
	return false
}

// validatePlanHTTPErrors rejects a plan that reads a transport response status
// where the source HTTP client throws instead.
func validatePlanHTTPErrors(p FilePlan, tools SourceTools) error {
	catalog, ok := tools.(HTTPErrorCatalog)
	if !ok {
		return nil
	}
	if issues := httpErrorIssues(p, catalog.HTTPErrorContracts()); len(issues) > 0 {
		return fmt.Errorf("%w: %s", ErrAgentPlanIncomplete, strings.Join(issues, " "))
	}
	return nil
}

func quotedList(items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = "`" + s + "`"
	}
	return strings.Join(q, ", ")
}
