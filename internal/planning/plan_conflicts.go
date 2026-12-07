package planning

// combinedPlanConflictIssues detects deterministic cross-proposal contradictions
// and missing schema prerequisites across the assembled focused plan. It never
// drops proposals; callers attach these issues so the exported draft remains
// honestly marked NEEDS_REVIEW.
func combinedPlanConflictIssues(bundle EvidenceBundle, plans []FilePlan) []string {
	if len(plans) == 0 {
		return nil
	}
	var issues []string
	issues = append(issues, migrationPrerequisiteIssues(bundle, plans)...)

	changes := make(map[string]ChangeInput, len(bundle.Changes))
	for _, c := range bundle.Changes {
		changes[planKey(c.ChangeType, c.ElementID, "", "")] = c
	}
	for _, p := range plans {
		if err := validateRoutingPlanWithContext(bundle.ProcessContext, changes[planKey(p.ChangeType, p.ElementID, "", "")], p); err != nil {
			issues = append(issues, err.Error())
		}
	}

	return cleanStrings(issues)
}
