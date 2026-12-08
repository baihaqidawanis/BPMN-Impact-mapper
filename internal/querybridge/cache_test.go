package querybridge

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func TestDirCacheRoundTripAndRejectsForeignKeys(t *testing.T) {
	cache := DirCache{Root: filepath.Join(t.TempDir(), "bridge")}
	key := strings.Repeat("ab", 32)
	if _, ok := cache.Load(key); ok {
		t.Fatal("empty cache hit")
	}
	want := map[string][]string{"Setujui permintaan cuti": {"review", "leave"}}
	if err := cache.Save(key, want); err != nil {
		t.Fatal(err)
	}
	got, ok := cache.Load(key)
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("load = %v, %v", got, ok)
	}
	for _, bad := range []string{"../escape", "ABC", "", strings.Repeat("a", 63)} {
		if err := cache.Save(bad, want); err == nil {
			t.Fatalf("saved under key %q", bad)
		}
	}
	entries, _ := os.ReadDir(cache.Root)
	if len(entries) != 1 {
		t.Fatalf("%d entries; temp files must not remain", len(entries))
	}
}

// A restarted server reuses the first answer instead of asking the model
// again, so every run of a case retrieves with the same words.
func TestBridgeReusesStoredAnswerAfterRestart(t *testing.T) {
	store := DirCache{Root: t.TempDir()}
	change := domain.Change{ChangeType: domain.ModifySequenceFlow, NewElement: &domain.Element{ID: "Flow_1", Name: "Setujui permintaan cuti"}}
	first := &fakeGenerator{answer: `{"labels":[{"index":1,"words":["review","leave"]}]}`}
	changes := []domain.Change{change}
	_, metadata := (&Bridge{Generator: first, Store: store}).Annotate(context.Background(), changes, leaveArtifacts())
	// The model would now answer differently; the stored answer wins.
	second := &fakeGenerator{answer: `{"labels":[{"index":1,"words":["submit"]}]}`}
	again := []domain.Change{change}
	_, metadataAgain := (&Bridge{Generator: second, Store: store}).Annotate(context.Background(), again, leaveArtifacts())
	if first.calls != 1 || second.calls != 0 {
		t.Fatalf("calls = %d, %d; want the restarted bridge to read the store", first.calls, second.calls)
	}
	if !reflect.DeepEqual(again[0].BridgeTerms, changes[0].BridgeTerms) || metadata["query_bridge_terms"] != metadataAgain["query_bridge_terms"] {
		t.Fatalf("terms %v vs %v, digests %q vs %q", changes[0].BridgeTerms, again[0].BridgeTerms, metadata["query_bridge_terms"], metadataAgain["query_bridge_terms"])
	}
}

type seededGenerator struct {
	fakeGenerator
	seed string
}

func (g *seededGenerator) CacheIdentity() string { return "fake-model|seed=" + g.seed }

func TestBridgeCacheKeyIncludesGenerationOptions(t *testing.T) {
	store := DirCache{Root: t.TempDir()}
	change := domain.Change{ChangeType: domain.ModifySequenceFlow, NewElement: &domain.Element{ID: "Flow_1", Name: "Setujui permintaan cuti"}}
	a := &seededGenerator{fakeGenerator: fakeGenerator{answer: `{"labels":[{"index":1,"words":["review"]}]}`}, seed: "42"}
	(&Bridge{Generator: a, Store: store}).Annotate(context.Background(), []domain.Change{change}, leaveArtifacts())
	b := &seededGenerator{fakeGenerator: fakeGenerator{answer: `{"labels":[{"index":1,"words":["submit"]}]}`}, seed: "7"}
	changes := []domain.Change{change}
	_, metadata := (&Bridge{Generator: b, Store: store}).Annotate(context.Background(), changes, leaveArtifacts())
	if b.calls != 1 || !reflect.DeepEqual(changes[0].BridgeTerms, []string{"submit"}) {
		t.Fatalf("another seed reused a cached answer: calls %d, terms %v", b.calls, changes[0].BridgeTerms)
	}
	if metadata["query_bridge_terms"] == "" {
		t.Fatal("no terms digest in the metadata")
	}
}
