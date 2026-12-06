package planning

import "testing"

// Real plan lines (qwen3.5 Switch run 3ef8f741) that state the switched
// branch is NOT a 409 were rejected as "treats the branch as a 409 abort".
func TestSwitchAbortIgnoresNegated409Phrasing(t *testing.T) {
	c := switchContract{ConditionPatterns: []string{`inactive\s+products?`}}
	notAbort := []string{
		"The BPMN change introduces a new branch for inactive products during approval that must result in a REJECTED status with an automatic reason, distinct from a 409 conflict",
		"approving a PR with inactive products results in REJECTED status with reason 'Product(s) inactive', returning success without 409 conflict.",
		"approving a PR with inactive products transitions to REJECTED as opposed to a 409 conflict.",
	}
	for _, line := range notAbort {
		if hasSwitchAbortOnCondition(line, c) {
			t.Errorf("negated 409 phrasing flagged as abort: %q", line)
		}
	}
	abort := []string{
		"If inactive products are found, return 409 conflict and do not change state.",
		"When inactive products are found the store aborts without commit.",
	}
	for _, line := range abort {
		if !hasSwitchAbortOnCondition(line, c) {
			t.Errorf("real abort phrasing not flagged: %q", line)
		}
	}
}
