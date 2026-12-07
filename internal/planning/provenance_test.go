package planning

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func TestBuildRunProvenanceRevisionDetectorsAndDirtyState(t *testing.T) {
	wantSHA := strings.Repeat("ab", 20)
	bundle := EvidenceBundle{
		Repository:     domain.Repository{Name: "Simple-ERP", Revision: "unspecified"},
		ProcessContext: fixtureServerSwitchProcessContext(),
	}
	prov := BuildRunProvenance(MapperBuild{Commit: "c0ffee", Source: MapperBuildHeadFallback}, wantSHA, bundle, "ultra-light", nil)
	if prov.RepositoryRevision != wantSHA || prov.ReviewMode != "ultra-light" || prov.PlanningProtocol == "" {
		t.Fatalf("unexpected RunProvenance: %+v", prov)
	}
	if !reflect.DeepEqual(prov.ActiveDetectors, []string{"switch_invisible_branch"}) {
		t.Fatalf("expected active_detectors=[switch_invisible_branch], got %+v", prov.ActiveDetectors)
	}
	// A HEAD fallback (e.g. `go run`) must never look like a clean build.
	if prov.MapperDirty != MapperDirtyUnknown || prov.MapperBuildSource != MapperBuildHeadFallback {
		t.Fatalf("unstamped build must record dirty=unknown, got %+v", prov)
	}
	encoded, _ := json.Marshal(prov)
	if !strings.Contains(string(encoded), `"mapper_dirty":"unknown"`) {
		t.Fatalf("mapper_dirty must be serialized explicitly: %s", encoded)
	}

	// A revision already recorded by the analysis wins over the detector.
	bundle.Repository.Revision = "recorded"
	stamped := BuildRunProvenance(MapperBuild{Commit: "c0ffee", Dirty: MapperDirtyFalse, Source: MapperBuildStamped}, wantSHA, bundle, "focused", nil)
	if stamped.RepositoryRevision != "recorded" || stamped.MapperDirty != MapperDirtyFalse {
		t.Fatalf("unexpected stamped provenance: %+v", stamped)
	}

	// Zero-value build (no injection) is explicit, not empty.
	none := BuildRunProvenance(MapperBuild{}, "", bundle, "focused", nil)
	if none.MapperDirty != MapperDirtyUnknown || none.MapperBuildSource != MapperBuildUnidentified {
		t.Fatalf("zero build must be unknown/unidentified, got %+v", none)
	}
}

func TestStampedMapperBuildNeverReportsCleanWithoutStamp(t *testing.T) {
	build := StampedMapperBuild()
	if build.Commit == "" && (build.Dirty != MapperDirtyUnknown || build.Source != MapperBuildUnidentified) {
		t.Fatalf("unstamped test binary must be unknown/unidentified, got %+v", build)
	}
}
