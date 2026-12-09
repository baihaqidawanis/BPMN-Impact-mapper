package agenttools

import (
	"encoding/json"
	"path"
	"regexp"
	"sort"
	"strings"
)

// scriptIndex holds the static import graph of the snapshot's JavaScript and
// TypeScript files: relative specifiers and the path aliases of the nearest
// tsconfig.json or jsconfig.json. A bare package name (react, vitest) lies
// outside the snapshot and is not followed, and nothing is executed.
type scriptIndex struct {
	imports map[string][]string // script file -> imported script files of the snapshot
}

var scriptExtensions = []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts"}

// scriptImport matches static import and re-export declarations; the
// specifier is the quoted string after "from", or the only string of a
// side-effect import. scriptCallImport matches import("x") and require("x").
var (
	scriptImport     = regexp.MustCompile(`(?m)(?:^|[;}])\s*(?:import|export)\s+(?:type\s+)?(?:[\w*{}\s,$]+?\s+from\s+)?["']([^"'\n]+)["']`)
	scriptCallImport = regexp.MustCompile(`\b(?:import|require)\s*\(\s*["']([^"'\n]+)["']\s*\)`)
)

func isScriptFile(file string) bool {
	if strings.Contains("/"+file, "/node_modules/") {
		return false
	}
	ext := strings.ToLower(path.Ext(file))
	for _, e := range scriptExtensions {
		if ext == e {
			return true
		}
	}
	return false
}

// isScriptTestFile reports a JavaScript or TypeScript test: a .test. or .spec.
// file, or a script under a tests or __tests__ directory.
func isScriptTestFile(file string) bool {
	if !isScriptFile(file) {
		return false
	}
	lf := strings.ToLower(file)
	base := path.Base(lf)
	return strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") ||
		strings.Contains("/"+lf, "/tests/") || strings.Contains("/"+lf, "/__tests__/")
}

// scriptAlias is one compilerOptions.paths entry: a specifier that starts
// with prefix (and, with a wildcard, ends with suffix) maps to targets, where
// "*" is replaced by the matched part.
type scriptAlias struct {
	prefix, suffix string
	wildcard       bool
	targets        []string // snapshot-relative, may hold one "*"
}

type scriptConfig struct {
	aliases []scriptAlias
	baseURL string // snapshot-relative directory for bare specifiers, "" when unset
	hasBase bool
}

func (s *Snapshot) scripts() *scriptIndex {
	s.scriptOnce.Do(func() {
		idx := &scriptIndex{imports: map[string][]string{}}
		configs := map[string]*scriptConfig{} // directory -> parsed config (nil: none there)
		configFor := func(dir string) *scriptConfig {
			for d := dir; ; d = path.Dir(d) {
				cfg, seen := configs[d]
				if !seen {
					cfg = nil
					for _, name := range []string{"tsconfig.json", "jsconfig.json"} {
						file := path.Join(d, name)
						if d == "." {
							file = name
						}
						if content, ok := s.files[file]; ok {
							cfg = parseScriptConfig(d, content)
							break
						}
					}
					configs[d] = cfg
				}
				if cfg != nil {
					return cfg
				}
				if d == "." || d == "/" || d == "" {
					return nil
				}
			}
		}
		resolve := func(candidate string) string {
			candidate = path.Clean(candidate)
			if strings.HasPrefix(candidate, "../") || candidate == ".." {
				return ""
			}
			if _, ok := s.files[candidate]; ok && isScriptFile(candidate) {
				return candidate
			}
			bases := []string{candidate}
			if ext := path.Ext(candidate); ext == ".js" || ext == ".jsx" || ext == ".mjs" || ext == ".cjs" {
				// TypeScript sources imported with their emitted extension.
				bases = append(bases, strings.TrimSuffix(candidate, ext))
			}
			for _, base := range bases {
				for _, ext := range scriptExtensions {
					if _, ok := s.files[base+ext]; ok {
						return base + ext
					}
				}
			}
			for _, ext := range scriptExtensions {
				index := path.Join(candidate, "index"+ext)
				if _, ok := s.files[index]; ok {
					return index
				}
			}
			return ""
		}
		files := make([]string, 0, len(s.files))
		for file := range s.files {
			if isScriptFile(file) {
				files = append(files, file)
			}
		}
		sort.Strings(files)
		for _, file := range files {
			content := s.files[file]
			var specs []string
			for _, m := range scriptImport.FindAllStringSubmatch(content, -1) {
				specs = append(specs, m[1])
			}
			for _, m := range scriptCallImport.FindAllStringSubmatch(content, -1) {
				specs = append(specs, m[1])
			}
			seen := map[string]bool{}
			dir := path.Dir(file)
			for _, spec := range specs {
				target := ""
				switch {
				case strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../"):
					target = resolve(path.Join(dir, spec))
				default:
					cfg := configFor(dir)
					if cfg == nil {
						continue
					}
					for _, alias := range cfg.aliases {
						rest, ok := alias.match(spec)
						if !ok {
							continue
						}
						for _, t := range alias.targets {
							if target = resolve(strings.Replace(t, "*", rest, 1)); target != "" {
								break
							}
						}
						if target != "" {
							break
						}
					}
					if target == "" && cfg.hasBase {
						target = resolve(path.Join(cfg.baseURL, spec))
					}
				}
				if target != "" && target != file && !seen[target] {
					seen[target] = true
					idx.imports[file] = append(idx.imports[file], target)
				}
			}
		}
		s.scriptIdx = idx
	})
	return s.scriptIdx
}

func (a scriptAlias) match(spec string) (string, bool) {
	if !a.wildcard {
		return "", spec == a.prefix
	}
	if len(spec) < len(a.prefix)+len(a.suffix) || !strings.HasPrefix(spec, a.prefix) || !strings.HasSuffix(spec, a.suffix) {
		return "", false
	}
	return spec[len(a.prefix) : len(spec)-len(a.suffix)], true
}

// parseScriptConfig reads compilerOptions.baseUrl and paths of a tsconfig.json
// or jsconfig.json in dir. Comments and trailing commas (JSONC) are allowed;
// an unreadable file yields a config without aliases.
func parseScriptConfig(dir, content string) *scriptConfig {
	var raw struct {
		CompilerOptions struct {
			BaseURL *string             `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
		} `json:"compilerOptions"`
	}
	cfg := &scriptConfig{}
	if err := json.Unmarshal([]byte(stripJSONC(content)), &raw); err != nil {
		return cfg
	}
	join := func(rel string) string {
		if dir == "." || dir == "" {
			return path.Clean(rel)
		}
		return path.Clean(path.Join(dir, rel))
	}
	// Without baseUrl, paths resolve from the config's own directory.
	root := join(".")
	if raw.CompilerOptions.BaseURL != nil {
		cfg.baseURL, cfg.hasBase = join(*raw.CompilerOptions.BaseURL), true
		root = cfg.baseURL
	}
	keys := make([]string, 0, len(raw.CompilerOptions.Paths))
	for key := range raw.CompilerOptions.Paths {
		keys = append(keys, key)
	}
	// The longest prefix wins, as in the TypeScript resolver.
	sort.Slice(keys, func(i, j int) bool {
		pi, pj := strings.Split(keys[i], "*")[0], strings.Split(keys[j], "*")[0]
		if len(pi) != len(pj) {
			return len(pi) > len(pj)
		}
		return keys[i] < keys[j]
	})
	for _, key := range keys {
		if strings.Count(key, "*") > 1 {
			continue
		}
		alias := scriptAlias{prefix: key}
		if before, after, ok := strings.Cut(key, "*"); ok {
			alias = scriptAlias{prefix: before, suffix: after, wildcard: true}
		}
		for _, t := range raw.CompilerOptions.Paths[key] {
			if strings.Count(t, "*") > 1 || (alias.wildcard != strings.Contains(t, "*")) {
				continue
			}
			alias.targets = append(alias.targets, path.Join(root, t))
		}
		if len(alias.targets) > 0 {
			cfg.aliases = append(cfg.aliases, alias)
		}
	}
	return cfg
}

// stripJSONC removes // and /* */ comments outside strings and commas before
// a closing bracket or brace, so tsconfig files parse as JSON.
func stripJSONC(src string) string {
	var b strings.Builder
	inString, escaped := false, false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inString {
			b.WriteByte(c)
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		switch {
		case c == '"':
			inString = true
			b.WriteByte(c)
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			if i < len(src) {
				b.WriteByte('\n')
			}
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			i += 2
			for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			i++
		case c == ',':
			j := i + 1
			for j < len(src) && (src[j] == ' ' || src[j] == '\t' || src[j] == '\n' || src[j] == '\r') {
				j++
			}
			if j < len(src) && (src[j] == '}' || src[j] == ']') {
				continue
			}
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// scriptTestReach lists the non-test script files a script test reaches
// through static imports, directly or transitively (test helpers are followed
// but not listed).
func (s *Snapshot) scriptTestReach(file string) (map[string]bool, bool) {
	idx := s.scripts()
	seen := map[string]bool{file: true}
	queue := []string{file}
	reached := map[string]bool{}
	for len(queue) > 0 {
		f := queue[0]
		queue = queue[1:]
		for _, target := range idx.imports[f] {
			if seen[target] {
				continue
			}
			seen[target] = true
			queue = append(queue, target)
			if !isScriptTestFile(target) {
				reached[target] = true
			}
		}
	}
	if len(reached) == 0 {
		// A test that imports no script of the snapshot (an end-to-end test
		// driving a browser, for instance) checks the program from outside.
		return nil, false
	}
	return reached, true
}
