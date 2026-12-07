package planning

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// hostSchemaPrerequisites adds the forward-migration step a plan needs when it
// writes a value that a CHECK constraint from the migrations rejects and no
// plan in the draft creates that migration yet. The step is built from the
// schema facts alone: the table, the column, the constraint's migration and
// the next unused migration number. relatedFor gives the schema contracts a
// plan is checked against, as in the post-batch polish.
func hostSchemaPrerequisites(bundle EvidenceBundle, draft []FilePlan, relatedFor func(FilePlan) []ProposalContract) []FilePlan {
	introduced := introducedProcessUpperTokens(bundle.ProcessContext)
	if len(introduced) == 0 || len(draft) == 0 {
		return draft
	}
	tokens := make([]string, 0, len(introduced))
	for tok := range introduced {
		tokens = append(tokens, tok)
	}
	sort.Strings(tokens)
	out := append([]FilePlan(nil), draft...)
	used := 0
	for i := range out {
		p := out[i]
		if isConsolidatedPointer(p) {
			continue
		}
		related := relatedFor(p)
		constraints := extractSQLCheckConstraintsWithRelated(bundle, related)
		if len(constraints) == 0 {
			continue
		}
		maxNum, width, _ := maxExistingMigrationNumber(bundle, related)
		if used < maxNum {
			used = maxNum
		}
		for _, c := range constraints {
			if !constraintAppliesToPlan(bundle.ProcessContext, c, p) || mutatesHistoricalMigrationInPlan(p, c.File) {
				continue
			}
			for _, tok := range tokens {
				if c.Allowed[tok] || !writesEnumValue(p, c.Column, tok) || hasForwardMigrationFor(out, c, tok) {
					continue
				}
				step := schemaPrerequisiteStep(c, tok, used, width)
				if used > 0 {
					used++
				}
				out[i].Steps = append(append([]string(nil), out[i].Steps...), step)
				p = out[i]
			}
		}
	}
	return out
}

// schemaPrerequisiteStep words the forward migration for one rejected value.
// highest is the highest migration number seen (0 when none is known).
func schemaPrerequisiteStep(c sqlCheckConstraint, value string, highest, width int) string {
	table := "the table it constrains"
	stem := "allow_" + strings.ToLower(value)
	if c.Table != "" {
		table = "table " + c.Table
		stem += "_in_" + strings.ToLower(c.Table)
	}
	target := "a new forward migration with the next unused number"
	if highest > 0 {
		name := fmt.Sprintf("%0*d_%s.up.sql", width, highest+1, stem)
		if dir := path.Dir(c.File); dir != "." && dir != "" {
			name = dir + "/" + name
		}
		target = "a new forward migration " + name
	}
	return fmt.Sprintf("Prerequisite (from the schema facts): create %s that replaces the CHECK constraint on %s, column %s, defined in %s, so it also allows '%s'; keep %s unchanged. Add the matching .down.sql: it blocks the rollback while existing rows still hold %s = '%s', and restores the previous CHECK constraint only when none remain.", target, table, c.Column, c.File, value, c.File, c.Column, value)
}
