package wiring

import (
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/fusion"
)

func TestRRFKFromEnvironment(t *testing.T) {
	t.Setenv(RRFKEnvironment, "")
	if k, err := RRFKFromEnvironment(); err != nil || k != fusion.DefaultRRFK {
		t.Fatalf("unset: k=%d err=%v", k, err)
	}
	t.Setenv(RRFKEnvironment, " 20 ")
	if k, err := RRFKFromEnvironment(); err != nil || k != 20 {
		t.Fatalf("20: k=%d err=%v", k, err)
	}
	for _, bad := range []string{"0", "-5", "abc", "1001"} {
		t.Setenv(RRFKEnvironment, bad)
		if _, err := RRFKFromEnvironment(); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestFusionIdentityRecordsRRFK(t *testing.T) {
	if string(fusionIdentity("fusion", 20, []byte(`{}`))) == string(fusionIdentity("fusion", 60, []byte(`{}`))) {
		t.Fatal("identity must change with k")
	}
}
