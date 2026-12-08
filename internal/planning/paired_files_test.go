package planning

import (
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func pairedReport() domain.Report {
	ev := []domain.Evidence{{Type: "SOURCE", Location: "x:1", Excerpt: "func X() {}"}}
	return domain.Report{AnalysisID: "a", Changes: []domain.Change{{
		ChangeType: domain.AddTask, NewElement: &domain.Element{ID: "T1", Name: "Approve"},
		Impacts: []domain.Impact{
			{File: "web/form.tsx", Confidence: 0.9, Evidence: ev},
			{File: "app/service_test.go", Confidence: 0.8, Evidence: ev},
		},
		RelatedFiles: []domain.RelatedFile{
			{File: "app/caller.go", SeedFile: "app/service_test.go", Evidence: ev},
			{File: "web/other.test.tsx", SeedFile: "web/unranked.tsx", Origin: "paired-file", Evidence: ev},
			{File: "app/service.go", SeedFile: "app/service_test.go", Origin: "paired-file", Evidence: ev},
			{File: "web/form.test.tsx", SeedFile: "web/form.tsx", Origin: "paired-file", Evidence: ev},
			{File: "app/third.go", SeedFile: "app/service_test.go", Origin: "paired-file", Evidence: ev},
		},
	}}}
}

func TestPairedFilesJoinModesWithoutRelatedFiles(t *testing.T) {
	limits := Limits{CandidatesPerChange: 10, RelatedPerChange: -1, PairedPerChange: 2}
	got := buildEvidenceBundle(pairedReport(), limits, true).Changes[0].Candidates
	files := []string{}
	for _, c := range got {
		files = append(files, c.File)
	}
	want := []string{"web/form.tsx", "app/service_test.go", "app/service.go", "web/form.test.tsx"}
	if len(files) != len(want) {
		t.Fatalf("candidates %v, want %v (callers and pairs of unranked files stay out; cap 2)", files, want)
	}
	for i := range want {
		if files[i] != want[i] {
			t.Fatalf("candidates %v, want %v", files, want)
		}
	}
	if got[2].PairedWith != "app/service_test.go" || got[2].Origin != "paired-file" || got[2].SuggestedAction != domain.ActionVerify {
		t.Fatalf("paired candidate %+v", got[2])
	}
	if got[2].Evidence[0].ID != "CH01-R01-E01" || got[3].Evidence[0].ID != "CH01-R02-E01" {
		t.Fatalf("evidence IDs %s, %s", got[2].Evidence[0].ID, got[3].Evidence[0].ID)
	}
	off := buildEvidenceBundle(pairedReport(), Limits{CandidatesPerChange: 10, RelatedPerChange: -1}, true).Changes[0].Candidates
	if len(off) != 2 {
		t.Fatalf("without PairedPerChange the bundle changed: %d candidates", len(off))
	}
}

func TestPairedFilesAfterSeedPlacement(t *testing.T) {
	limits := Limits{CandidatesPerChange: 10, RelatedPerChange: -1, PairedPerChange: 2, PairedPlacement: PairedAfterSeed}
	got := buildEvidenceBundle(pairedReport(), limits, true).Changes[0].Candidates
	order := []string{"web/form.tsx", "web/form.test.tsx", "app/service_test.go", "app/service.go"}
	for i, c := range got {
		if c.File != order[i] {
			t.Fatalf("position %d = %s, want order %v", i, c.File, order)
		}
	}
}

func TestSupplementReadsThePairOfAnEditedFile(t *testing.T) {
	code := Candidate{File: "app/service.go", Layer: "application", Origin: "paired-file", PairedWith: "app/service_test.go"}
	test := Candidate{File: "app/service_test.go", Layer: "test"}
	form := Candidate{File: "web/form.tsx", Layer: "frontend"}
	formTest := Candidate{File: "web/form.test.tsx", Layer: "frontend", Origin: "paired-file", PairedWith: "web/form.tsx"}
	candidates := []Candidate{form, test, code, formTest}
	initial := []Candidate{form, test}
	reserve := []Candidate{code, formTest}
	// Only the test is edited: its code is read, the unedited form's test is not.
	plans := []FilePlan{{File: "app/service_test.go", Action: domain.ActionModify}}
	got := pairedReserve(candidates, initial, reserve, plans)
	if len(got) != 1 || got[0].File != "app/service.go" {
		t.Fatalf("paired reserve %v; want the code of the edited test only", got)
	}
	// The reverse pair: edited paired code brings its ranked test.
	got = pairedReserve(candidates, []Candidate{form}, []Candidate{test, formTest}, []FilePlan{{File: "app/service.go", Action: domain.ActionModify}})
	if len(got) != 1 || got[0].File != "app/service_test.go" {
		t.Fatalf("reverse pair %v; want the test of the edited code", got)
	}
	// Bundles without pairs keep the v7 supplement.
	plain := []Candidate{{File: "a.go", Layer: "application"}, {File: "b_test.go", Layer: "test"}}
	if got := pairedReserve(plain, plain[:1], plain[1:], []FilePlan{{File: "a.go", Action: domain.ActionModify}}); len(got) != 0 {
		t.Fatalf("pairs read without paired candidates: %v", got)
	}
}
