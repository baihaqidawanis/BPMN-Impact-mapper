package relationprobe

import (
	"path"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// PairedFilePolicy names the PairedFiles rule in analysis metadata.
const PairedFilePolicy = "test-implementation-pair-top5-cap2-v1"

const (
	pairSeeds    = 5
	pairsPerSeed = 2
	pairsPerList = 2
)

// PairedFiles returns the test of a top ranked implementation file and the
// implementation of a top ranked test file, when the repository has them and
// they are not ranked already. A change to code usually changes its test and
// a change found through a test usually changes the code it tests, while the
// pair's words can differ enough for retrieval to miss one of them. The pairs
// follow common naming conventions only (Go, JavaScript/TypeScript, Python,
// Java/Kotlin, C#); no repository-specific path is used.
func PairedFiles(change domain.Change, artifacts []domain.Artifact) []domain.RelatedFile {
	if len(change.Impacts) == 0 {
		return nil
	}
	byFile := map[string]domain.Artifact{}
	for _, a := range artifacts {
		if _, ok := byFile[a.File]; !ok {
			byFile[a.File] = a
		}
	}
	ranked := map[string]int{}
	var seeds []string
	for i, impact := range change.Impacts {
		if ranked[impact.File] == 0 {
			ranked[impact.File] = i + 1
			if len(seeds) < pairSeeds {
				seeds = append(seeds, impact.File)
			}
		}
	}
	var out []domain.RelatedFile
	added := map[string]bool{}
	for _, seed := range seeds {
		found := 0
		for _, candidate := range pairNames(seed) {
			a, ok := byFile[candidate]
			if !ok || ranked[candidate] != 0 || added[candidate] || found == pairsPerSeed {
				continue
			}
			relation := "test of"
			if pairTest(candidate) == pairTest(seed) {
				continue
			}
			if !pairTest(candidate) {
				relation = "code tested by"
			}
			added[candidate] = true
			found++
			out = append(out, domain.RelatedFile{
				File: candidate, Module: a.Module, Layer: a.Layer, SeedFile: seed, Origin: "paired-file",
				Evidence: []domain.Evidence{{Type: "PAIRED_FILE", Location: candidate, Excerpt: candidate + " is the " + relation + " " + seed + ", ranked #" + itoa(ranked[seed])}},
			})
			if len(out) == pairsPerList {
				return out
			}
		}
	}
	return out
}

// pairNames lists the conventional partner names of a file.
func pairNames(file string) []string {
	dir, base := path.Split(file)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	var names []string
	switch ext {
	case ".go":
		if strings.HasSuffix(stem, "_test") {
			names = append(names, dir+strings.TrimSuffix(stem, "_test")+".go")
		} else {
			names = append(names, dir+stem+"_test.go")
		}
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".vue", ".svelte":
		for _, marker := range []string{".test", ".spec"} {
			if strings.HasSuffix(stem, marker) {
				inner := strings.TrimSuffix(stem, marker)
				for _, e := range []string{".ts", ".tsx", ".js", ".jsx", ".vue", ".svelte"} {
					names = append(names, dir+inner+e)
					if strings.HasSuffix(strings.TrimSuffix(dir, "/"), "__tests__") {
						names = append(names, path.Dir(strings.TrimSuffix(dir, "/"))+"/"+inner+e)
					}
				}
				return names
			}
		}
		for _, marker := range []string{".test", ".spec"} {
			for _, e := range []string{ext, ".ts", ".tsx", ".js", ".jsx"} {
				names = append(names, dir+stem+marker+e, dir+"__tests__/"+stem+marker+e)
			}
		}
	case ".py":
		switch {
		case strings.HasPrefix(stem, "test_"):
			names = append(names, dir+strings.TrimPrefix(stem, "test_")+".py")
		case strings.HasSuffix(stem, "_test"):
			names = append(names, dir+strings.TrimSuffix(stem, "_test")+".py")
		default:
			names = append(names, dir+"test_"+stem+".py", dir+stem+"_test.py", dir+"tests/test_"+stem+".py")
		}
	case ".java", ".kt", ".cs":
		mirror := func(d, from, to string) string { return strings.Replace(d, from, to, 1) }
		for _, suffix := range []string{"Test", "Tests"} {
			if strings.HasSuffix(stem, suffix) {
				inner := strings.TrimSuffix(stem, suffix)
				names = append(names, dir+inner+ext, mirror(dir, "/test/", "/main/")+inner+ext)
				return names
			}
		}
		for _, suffix := range []string{"Test", "Tests"} {
			names = append(names, dir+stem+suffix+ext, mirror(dir, "/main/", "/test/")+stem+suffix+ext)
		}
	}
	return names
}

// pairTest recognises test files by the conventions pairNames uses.
func pairTest(file string) bool {
	base := path.Base(file)
	stem := strings.TrimSuffix(base, path.Ext(base))
	return testFile(file) || strings.HasPrefix(stem, "test_") || strings.HasSuffix(stem, "_test") ||
		strings.HasSuffix(stem, "Test") || strings.HasSuffix(stem, "Tests")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
