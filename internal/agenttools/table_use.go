package agenttools

import "strings"

// SQLTableUse lists the tables of the migration schema whose names a source
// file of the snapshot spells as a whole word (case ignored), as its queries
// do. Known is false for a file the snapshot does not hold.
func (s *Snapshot) SQLTableUse(file string) (named map[string]bool, known bool) {
	if s == nil {
		return nil, false
	}
	content, ok := s.files[file]
	if !ok {
		return nil, false
	}
	tables := map[string]bool{}
	for _, t := range s.SchemaTables() {
		if t.Name != "" {
			tables[t.Name] = true
		}
	}
	named = map[string]bool{}
	for _, word := range strings.FieldsFunc(strings.ToLower(content), func(r rune) bool {
		return !(r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		if tables[word] {
			named[word] = true
		}
	}
	return named, true
}
