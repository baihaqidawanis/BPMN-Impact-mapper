package planning

import (
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// A versioned client retry learns about a stale version only from the
// server's 409, so a step that compares versions on the client and withholds
// the request is rejected; manual-retry and no-auto-POST wording still pass.
func TestClientRetryRejectsClientSideStalenessPrecheck(t *testing.T) {
	pc := tauProcessContext(t, "redo-pr-submit")
	plan := FilePlan{
		File:   "frontend/features/purchasing/purchase-request-panel.tsx",
		Layer:  "frontend",
		Action: domain.ActionModify,
		ProposedChanges: []string{
			"If the version is stale (submitted_version < current_version), return a specific error object and do not call the API.",
		},
	}
	err := validateClientRetryLoopRouting(pc, plan)
	if err == nil || !strings.Contains(err.Error(), "409") {
		t.Fatalf("client-side staleness precheck accepted: %v", err)
	}

	plan.ProposedChanges = []string{
		"Send the existing submit request with the loaded version; on HTTP 409 reload the list and find the same PR by ID.",
		"A stale version conflict must not automatically trigger a new POST; wait for the user to submit manually.",
		"HTTP 403 does not offer a retry.",
	}
	if err := validateClientRetryLoopRouting(pc, plan); err != nil {
		t.Fatalf("valid client retry plan rejected: %v", err)
	}
}
