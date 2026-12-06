package planning

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// SchemaColumn is one column of the schema reconstructed from approved
// forward migrations. References names the table of an inline or table-level
// foreign key when one is declared.
type SchemaColumn struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	References string `json:"references,omitempty"`
}

// SchemaTable is the latest known shape of one table after replaying every
// approved .up.sql migration in file order.
type SchemaTable struct {
	Name    string         `json:"name"`
	File    string         `json:"file"`
	Columns []SchemaColumn `json:"columns"`
}

func (t SchemaTable) column(name string) (SchemaColumn, bool) {
	for _, c := range t.Columns {
		if c.Name == name {
			return c, true
		}
	}
	return SchemaColumn{}, false
}

// SchemaTableCatalog is optionally implemented by SourceTools. It exposes the
// reconstructed schema so the planner receives exact column names and plans
// that reference missing columns are rejected before review.
type SchemaTableCatalog interface {
	SchemaTables() []SchemaTable
}

// SourceIdentifierCatalog is optionally implemented by SourceTools. It reports
// whether an identifier occurs in non-documentation source of the snapshot.
type SourceIdentifierCatalog interface {
	ContainsSourceIdentifier(name string) bool
}

var (
	sqlLineComment   = regexp.MustCompile(`--[^\n]*`)
	sqlBlockComment  = regexp.MustCompile(`(?s)/\*.*?\*/`)
	sqlDollarQuoted  = regexp.MustCompile(`(?s)\$([A-Za-z_]*)\$.*?\$([A-Za-z_]*)\$`)
	sqlCreateTable   = regexp.MustCompile(`(?is)^CREATE\s+(?:UNLOGGED\s+|TEMP(?:ORARY)?\s+)?TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?([A-Za-z0-9_."]+)\s*\(`)
	sqlAlterTable    = regexp.MustCompile(`(?is)^ALTER\s+TABLE\s+(?:IF\s+EXISTS\s+)?(?:ONLY\s+)?([A-Za-z0-9_."]+)\s+(.*)$`)
	sqlDropTable     = regexp.MustCompile(`(?is)^DROP\s+TABLE\s+(?:IF\s+EXISTS\s+)?(.+?)(?:\s+CASCADE|\s+RESTRICT)?$`)
	sqlReferences    = regexp.MustCompile(`(?i)\bREFERENCES\s+([A-Za-z0-9_."]+)`)
	sqlForeignKey    = regexp.MustCompile(`(?i)FOREIGN\s+KEY\s*\(([^)]*)\)\s*REFERENCES\s+([A-Za-z0-9_."]+)`)
	sqlIdentifierRun = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

var (
	flywayVersioned = regexp.MustCompile(`^v(\d+(?:[._]\d+)*)__.+\.sql$`)
	flywayRepeat    = regexp.MustCompile(`^r__.+\.sql$`)
	flywayUndo      = regexp.MustCompile(`^u\d`)
	numberedSQL     = regexp.MustCompile(`^(\d+)[^/]*\.sql$`)
	versionNumber   = regexp.MustCompile(`\d+`)
	sqlDownSection  = regexp.MustCompile(`(?im)^\s*--\s*(?:\+goose\s+down|migrate:down)\b`)
	schemaDirNames  = map[string]bool{"migrations": true, "migration": true, "migrate": true, "schema": true, "sql": true, "db": true, "database": true, "ddl": true}
)

type schemaSource struct {
	file    string
	order   int // 0 full dump, 1 versioned migration, 2 repeatable
	dir     string
	version []int64
}

// schemaSourceFiles selects the SQL files that define the forward schema and
// orders them: a full dump (schema.sql, structure.sql) first, then versioned
// migrations per directory by numeric version (golang-migrate *.up.sql,
// Flyway V1__x.sql, numbered goose/dbmate/sqlx files in a migration
// directory), then Flyway repeatables. Down, undo, rollback, seed, fixture and
// test files are skipped, as are ad-hoc .sql files outside schema folders.
func schemaSourceFiles(files map[string]string) []string {
	var sources []schemaSource
	for file := range files {
		lower := strings.ToLower(strings.ReplaceAll(file, "\\", "/"))
		base := path.Base(lower)
		dir := path.Dir(lower)
		if !strings.HasSuffix(base, ".sql") || isNonForwardSQL(lower, base) {
			continue
		}
		src := schemaSource{file: file, dir: dir}
		switch {
		case base == "schema.sql" || base == "structure.sql":
			src.order = 0
		case strings.HasSuffix(base, ".up.sql"):
			src.order, src.version = 1, leadingVersion(base)
		case flywayVersioned.MatchString(base):
			src.order, src.version = 1, leadingVersion(flywayVersioned.FindStringSubmatch(base)[1])
		case flywayRepeat.MatchString(base):
			src.order = 2
		case numberedSQL.MatchString(base) && schemaDirNames[path.Base(dir)]:
			src.order, src.version = 1, leadingVersion(base)
		default:
			continue
		}
		sources = append(sources, src)
	}
	sort.Slice(sources, func(i, j int) bool {
		a, b := sources[i], sources[j]
		if a.order != b.order {
			return a.order < b.order
		}
		if a.dir != b.dir {
			return a.dir < b.dir
		}
		for k := 0; k < len(a.version) && k < len(b.version); k++ {
			if a.version[k] != b.version[k] {
				return a.version[k] < b.version[k]
			}
		}
		if len(a.version) != len(b.version) {
			return len(a.version) < len(b.version)
		}
		return a.file < b.file
	})
	out := make([]string, len(sources))
	for i, src := range sources {
		out[i] = src.file
	}
	return out
}

func isNonForwardSQL(lower, base string) bool {
	if strings.HasSuffix(base, ".down.sql") || strings.Contains(base, "_down.") || strings.Contains(base, "-down.") || flywayUndo.MatchString(base) || strings.HasPrefix(base, "seed") || strings.Contains(base, "rollback") {
		return true
	}
	for _, part := range []string{"/down/", "/rollback/", "/seeds/", "/seed/", "/fixtures/", "/testdata/", "/test/", "/tests/"} {
		if strings.Contains("/"+lower, part) {
			return true
		}
	}
	return false
}

// leadingVersion parses the leading version of a migration name: 000005,
// 20240101120000 or Flyway 1_2 / 1.2 become integer sequences.
func leadingVersion(name string) []int64 {
	end := 0
	for end < len(name) && (name[end] >= '0' && name[end] <= '9' || ((name[end] == '_' || name[end] == '.') && end+1 < len(name) && name[end+1] >= '0' && name[end+1] <= '9')) {
		end++
	}
	var out []int64
	for _, digits := range versionNumber.FindAllString(name[:end], -1) {
		var n int64
		for _, d := range digits {
			if n > (1<<62)/10 {
				break
			}
			n = n*10 + int64(d-'0')
		}
		out = append(out, n)
	}
	return out
}

// forwardSQL drops the down section of single-file goose or dbmate
// migrations so a rollback never removes the columns the up section adds.
func forwardSQL(text string) string {
	if loc := sqlDownSection.FindStringIndex(text); loc != nil {
		return text[:loc[0]]
	}
	return text
}

// ParseSchemaTables replays CREATE/ALTER/DROP TABLE statements from the
// forward-schema SQL files chosen by schemaSourceFiles, in schema order. The
// parser is deliberately conservative: statements it cannot interpret are
// ignored rather than guessed.
func ParseSchemaTables(files map[string]string) []SchemaTable {
	names := schemaSourceFiles(files)
	tables := map[string]*SchemaTable{}
	for _, file := range names {
		text := sqlBlockComment.ReplaceAllString(forwardSQL(files[file]), " ")
		text = sqlLineComment.ReplaceAllString(text, " ")
		text = sqlDollarQuoted.ReplaceAllString(text, " ")
		for _, raw := range strings.Split(text, ";") {
			stmt := strings.TrimSpace(strings.Join(strings.Fields(raw), " "))
			if stmt == "" {
				continue
			}
			if m := sqlCreateTable.FindStringSubmatchIndex(stmt); m != nil {
				name := normalizeSQLName(stmt[m[2]:m[3]])
				body, ok := parenthesized(stmt, m[1]-1)
				if !ok || name == "" {
					continue
				}
				t := &SchemaTable{Name: name, File: file}
				for _, item := range splitTopLevel(body) {
					applyColumnDefinition(t, item, true)
				}
				tables[name] = t
				continue
			}
			if m := sqlAlterTable.FindStringSubmatch(stmt); m != nil {
				name := normalizeSQLName(m[1])
				t := tables[name]
				if t == nil {
					continue
				}
				for _, action := range splitTopLevel(m[2]) {
					if renamed := applyAlterAction(t, action); renamed != "" {
						delete(tables, name)
						t.Name = renamed
						tables[renamed] = t
						name = renamed
					}
				}
				continue
			}
			if m := sqlDropTable.FindStringSubmatch(stmt); m != nil {
				for _, n := range strings.Split(m[1], ",") {
					delete(tables, normalizeSQLName(n))
				}
			}
		}
	}
	out := make([]SchemaTable, 0, len(tables))
	for _, t := range tables {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func normalizeSQLName(value string) string {
	value = strings.ToLower(strings.Trim(strings.TrimSpace(value), `"`))
	if i := strings.LastIndex(value, "."); i >= 0 {
		value = value[i+1:]
	}
	value = strings.Trim(value, `"`)
	if !sqlIdentifierRun.MatchString(value) {
		return ""
	}
	return value
}

// parenthesized returns the content between the '(' at open and its matching ')'.
func parenthesized(s string, open int) (string, bool) {
	if open < 0 || open >= len(s) || s[open] != '(' {
		return "", false
	}
	depth := 0
	inQuote := false
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '\'':
			inQuote = !inQuote
		case '(':
			if !inQuote {
				depth++
			}
		case ')':
			if !inQuote {
				depth--
				if depth == 0 {
					return s[open+1 : i], true
				}
			}
		}
	}
	return "", false
}

func splitTopLevel(s string) []string {
	var out []string
	depth, start := 0, 0
	inQuote := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			inQuote = !inQuote
		case '(':
			if !inQuote {
				depth++
			}
		case ')':
			if !inQuote {
				depth--
			}
		case ',':
			if !inQuote && depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if rest := strings.TrimSpace(s[start:]); rest != "" {
		out = append(out, rest)
	}
	return out
}

var columnTypeStop = map[string]bool{"NOT": true, "NULL": true, "DEFAULT": true, "REFERENCES": true, "PRIMARY": true, "UNIQUE": true, "CHECK": true, "GENERATED": true, "CONSTRAINT": true, "COLLATE": true}

// applyColumnDefinition handles one CREATE TABLE item. Table-level constraints
// only contribute foreign-key references.
func applyColumnDefinition(t *SchemaTable, item string, create bool) {
	fields := strings.Fields(item)
	if len(fields) == 0 {
		return
	}
	head := strings.ToUpper(fields[0])
	switch head {
	case "CONSTRAINT", "PRIMARY", "UNIQUE", "CHECK", "FOREIGN", "EXCLUDE", "LIKE":
		if m := sqlForeignKey.FindStringSubmatch(item); m != nil {
			ref := normalizeSQLName(m[2])
			for _, col := range strings.Split(m[1], ",") {
				name := normalizeSQLName(col)
				for i := range t.Columns {
					if t.Columns[i].Name == name && ref != "" {
						t.Columns[i].References = ref
					}
				}
			}
		}
		return
	}
	name := normalizeSQLName(fields[0])
	if name == "" || len(fields) < 2 {
		return
	}
	var typeParts []string
	for _, f := range fields[1:] {
		upper := strings.ToUpper(f)
		if columnTypeStop[upper] || strings.HasPrefix(upper, "CHECK(") || strings.HasPrefix(upper, "REFERENCES") || strings.HasPrefix(upper, "DEFAULT") {
			break
		}
		typeParts = append(typeParts, f)
	}
	col := SchemaColumn{Name: name, Type: strings.ToLower(strings.Join(typeParts, " "))}
	if m := sqlReferences.FindStringSubmatch(item); m != nil {
		col.References = normalizeSQLName(m[1])
	}
	for i := range t.Columns {
		if t.Columns[i].Name == name {
			t.Columns[i] = col
			return
		}
	}
	t.Columns = append(t.Columns, col)
}

var (
	alterAddColumn    = regexp.MustCompile(`(?is)^ADD\s+(?:COLUMN\s+)?(?:IF\s+NOT\s+EXISTS\s+)?(.+)$`)
	alterDropColumn   = regexp.MustCompile(`(?is)^DROP\s+(?:COLUMN\s+)?(?:IF\s+EXISTS\s+)?([A-Za-z0-9_"]+)`)
	alterRenameColumn = regexp.MustCompile(`(?is)^RENAME\s+(?:COLUMN\s+)?([A-Za-z0-9_"]+)\s+TO\s+([A-Za-z0-9_"]+)$`)
	alterRenameTable  = regexp.MustCompile(`(?is)^RENAME\s+TO\s+([A-Za-z0-9_."]+)$`)
	alterColumnType   = regexp.MustCompile(`(?is)^ALTER\s+(?:COLUMN\s+)?([A-Za-z0-9_"]+)\s+(?:SET\s+DATA\s+)?TYPE\s+(.+?)(?:\s+USING\s+.*)?$`)
)

// applyAlterAction applies one ALTER TABLE action and returns a new table name
// when the action renames the table.
func applyAlterAction(t *SchemaTable, action string) string {
	action = strings.TrimSpace(action)
	if m := alterRenameTable.FindStringSubmatch(action); m != nil {
		return normalizeSQLName(m[1])
	}
	if m := alterRenameColumn.FindStringSubmatch(action); m != nil {
		from, to := normalizeSQLName(m[1]), normalizeSQLName(m[2])
		for i := range t.Columns {
			if t.Columns[i].Name == from && to != "" {
				t.Columns[i].Name = to
			}
		}
		return ""
	}
	if m := alterColumnType.FindStringSubmatch(action); m != nil {
		name := normalizeSQLName(m[1])
		for i := range t.Columns {
			if t.Columns[i].Name == name {
				t.Columns[i].Type = strings.ToLower(strings.TrimSpace(m[2]))
			}
		}
		return ""
	}
	if m := alterDropColumn.FindStringSubmatch(action); m != nil {
		upper := strings.ToUpper(action)
		if strings.HasPrefix(upper, "DROP CONSTRAINT") || strings.HasPrefix(upper, "DROP DEFAULT") || strings.HasPrefix(upper, "DROP NOT") {
			return ""
		}
		name := normalizeSQLName(m[1])
		kept := t.Columns[:0]
		for _, c := range t.Columns {
			if c.Name != name {
				kept = append(kept, c)
			}
		}
		t.Columns = kept
		return ""
	}
	if m := alterAddColumn.FindStringSubmatch(action); m != nil {
		applyColumnDefinition(t, m[1], false)
	}
	return ""
}

const maxSchemaContextTables = 10

// hubReferrerTables is the number of distinct referencing tables from which a
// referenced table counts as a hub and is not added by FK expansion alone.
const hubReferrerTables = 3

func mentionsIdentifier(text, ident string) bool {
	if ident == "" {
		return false
	}
	lower := strings.ToLower(text)
	for start := 0; ; {
		i := strings.Index(lower[start:], ident)
		if i < 0 {
			return false
		}
		i += start
		before := i == 0 || !isIdentByte(lower[i-1])
		after := i+len(ident) >= len(lower) || !isIdentByte(lower[i+len(ident)])
		if before && after {
			return true
		}
		start = i + 1
	}
}

func isIdentByte(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// schemaTablesForBundle selects the tables a batch can touch: tables named in
// candidate evidence, their child tables (which reference them) and the tables
// those reference. The selection depends only on the bundle and the schema,
// never on evaluation material.
func schemaTablesForBundle(bundle EvidenceBundle, tables []SchemaTable) []SchemaTable {
	if len(tables) == 0 {
		return nil
	}
	var text strings.Builder
	for _, ch := range bundle.Changes {
		for _, c := range ch.Candidates {
			for _, ev := range c.Evidence {
				text.WriteString(ev.Excerpt)
				text.WriteByte('\n')
			}
		}
	}
	corpus := text.String()
	byName := make(map[string]SchemaTable, len(tables))
	for _, t := range tables {
		byName[t.Name] = t
	}
	type scored struct {
		name  string
		count int
	}
	var seeds []scored
	for _, t := range tables {
		if n := strings.Count(strings.ToLower(corpus), t.Name); n > 0 && mentionsIdentifier(corpus, t.Name) {
			seeds = append(seeds, scored{t.Name, n})
		}
	}
	sort.SliceStable(seeds, func(i, j int) bool {
		if seeds[i].count != seeds[j].count {
			return seeds[i].count > seeds[j].count
		}
		return seeds[i].name < seeds[j].name
	})
	selected := map[string]bool{}
	var order []string
	add := func(name string) {
		if name == "" || selected[name] || len(order) >= maxSchemaContextTables {
			return
		}
		if _, ok := byName[name]; !ok {
			return
		}
		selected[name] = true
		order = append(order, name)
	}
	for _, s := range seeds {
		add(s.name)
	}
	// Child tables such as purchase_request_lines carry the rows a rule is
	// evaluated on; the tables they reference carry the attributes.
	base := append([]string(nil), order...)
	for _, parent := range base {
		for _, t := range tables {
			for _, c := range t.Columns {
				if c.References == parent && strings.HasPrefix(t.Name, strings.TrimSuffix(parent, "s")) {
					add(t.Name)
				}
			}
		}
	}
	// Tables referenced by many others (actor/user or tenant tables) add
	// little to one rule and would crowd out the tables the rule reads.
	referrers := map[string]map[string]bool{}
	for _, t := range tables {
		for _, c := range t.Columns {
			if c.References != "" && c.References != t.Name {
				if referrers[c.References] == nil {
					referrers[c.References] = map[string]bool{}
				}
				referrers[c.References][t.Name] = true
			}
		}
	}
	hubTables := map[string]bool{}
	for name, from := range referrers {
		if len(from) >= hubReferrerTables && !selected[name] {
			hubTables[name] = true
		}
	}
	expanded := append([]string(nil), order...)
	for _, name := range expanded {
		for _, c := range byName[name].Columns {
			if c.References != "" && !hubTables[c.References] {
				add(c.References)
			}
		}
	}
	out := make([]SchemaTable, 0, len(order))
	for _, name := range order {
		out = append(out, byName[name])
	}
	return out
}

// schemaFactLine renders one table compactly: name(col type, col type -> ref).
func schemaFactLine(t SchemaTable) string {
	parts := make([]string, 0, len(t.Columns))
	for _, c := range t.Columns {
		item := c.Name
		if c.Type != "" {
			item += " " + c.Type
		}
		if c.References != "" {
			item += " -> " + c.References
		}
		parts = append(parts, item)
	}
	return t.Name + "(" + strings.Join(parts, ", ") + ")"
}

// SchemaContextPlans renders the selected tables as read-only coordination
// context for the planner and reviewer. They are never planning targets.
func SchemaContextPlans(bundle EvidenceBundle, tables []SchemaTable) []FilePlan {
	selected := schemaTablesForBundle(bundle, tables)
	if len(selected) == 0 {
		return nil
	}
	byFile := map[string][]string{}
	var files []string
	for _, t := range selected {
		if _, ok := byFile[t.File]; !ok {
			files = append(files, t.File)
		}
		byFile[t.File] = append(byFile[t.File], schemaFactLine(t))
	}
	out := make([]FilePlan, 0, len(files))
	for _, file := range files {
		out = append(out, FilePlan{
			File:           file,
			Action:         domain.ActionNoAction,
			TargetBehavior: "CURRENT DATABASE SCHEMA (read-only fact reconstructed from approved migrations; not a planning target). Reference tables and columns exactly as listed. A boolean column is compared as true/false, not as a status string. A column absent here does not exist and needs a forward migration before use.",
			Assumptions:    byFile[file],
		})
	}
	return out
}

var (
	sqlDottedRef      = regexp.MustCompile(`\b([a-z][a-z0-9_]*)\.([a-z][a-z0-9_]*)\b`)
	sqlUpdateSet      = regexp.MustCompile(`(?i)\bUPDATE\s+([a-z][a-z0-9_]*)\s+SET\s+(.+?)(?:\s+WHERE\b|$|` + "`" + `|"|\n)`)
	sqlInsertCols     = regexp.MustCompile(`(?i)\bINSERT\s+INTO\s+([a-z][a-z0-9_]*)\s*\(([^)]*)\)`)
	sqlSelectFrom     = regexp.MustCompile(`(?i)\bSELECT\s+(.+?)\s+FROM\s+([a-z][a-z0-9_]*)((?:\s+(?:AS\s+)?[a-z][a-z0-9_]*)?(?:\s+(?:INNER\s+|LEFT\s+)?JOIN\s+[a-z][a-z0-9_]*(?:\s+(?:AS\s+)?[a-z][a-z0-9_]*)?(?:\s+ON\s+[^` + "`" + `"\n]*?)?)*)`)
	sqlJoinTable      = regexp.MustCompile(`(?i)\bJOIN\s+([a-z][a-z0-9_]*)`)
	sqlAssignment     = regexp.MustCompile(`(?i)(?:^|,)\s*([a-z][a-z0-9_]*)\s*=`)
	backtickIdent     = regexp.MustCompile("`([a-z][a-z0-9]*(?:_[a-z0-9]+)+)`")
	snakeIdentAllowed = regexp.MustCompile(`^[a-z][a-z0-9]*(?:_[a-z0-9]+)+$`)
)

var sqlNonColumnWords = map[string]bool{"distinct": true, "count": true, "sum": true, "coalesce": true, "exists": true, "case": true, "when": true, "then": true, "else": true, "end": true, "as": true, "and": true, "or": true, "not": true, "null": true, "true": true, "false": true, "now": true, "max": true, "min": true, "bool_and": true, "bool_or": true, "every": true, "select": true, "from": true, "where": true, "in": true, "is": true, "on": true, "lower": true, "upper": true, "nullif": true}

// schemaReferenceIssues reports column references in plan text that the
// reconstructed schema does not contain. It checks dotted table.column
// references, UPDATE ... SET, INSERT INTO (...) and SELECT ... FROM lists,
// backticked snake_case identifiers absent from schema and source, and
// "<entity> <column> is '<literal>'" comparisons against a column the entity
// table lacks. Each issue names the table's real columns.
func schemaReferenceIssues(p FilePlan, tables []SchemaTable, known func(string) bool) []string {
	if len(tables) == 0 || p.Layer == "documentation" {
		return nil
	}
	byName := make(map[string]SchemaTable, len(tables))
	allColumns := map[string]bool{}
	for _, t := range tables {
		byName[t.Name] = t
		for _, c := range t.Columns {
			allColumns[c.Name] = true
		}
	}
	fields := append([]string{p.Summary, p.TargetBehavior, p.DesignRationale}, p.Steps...)
	fields = append(fields, p.ProposedChanges...)
	fields = append(fields, p.AcceptanceChecks...)
	text := strings.Join(fields, "\n")
	seen := map[string]bool{}
	var issues []string
	report := func(table, column string) {
		key := table + "." + column
		if seen[key] {
			return
		}
		seen[key] = true
		t := byName[table]
		issues = append(issues, fmt.Sprintf("Schema mismatch (%s): table %s has no column %q. Existing columns: %s. Rewrite every mention to use an existing column, or add an explicit forward migration step that creates it.", p.File, table, column, describeColumns(t)))
	}
	hasColumn := func(tables []string, column string) bool {
		for _, name := range tables {
			if _, ok := byName[name].column(column); ok {
				return true
			}
		}
		return false
	}
	createsColumn := func(column string) bool {
		lower := strings.ToLower(text)
		return strings.Contains(lower, "add column "+column) || strings.Contains(lower, "add column if not exists "+column)
	}
	lowerText := strings.ToLower(text)
	for _, loc := range sqlDottedRef.FindAllStringSubmatchIndex(lowerText, -1) {
		table, column := lowerText[loc[2]:loc[3]], lowerText[loc[4]:loc[5]]
		t, ok := byName[table]
		if !ok || fileExtensionWords[column] {
			continue
		}
		// products.go, pkg/products.Store or products.List(...) are paths and
		// code selectors, not table.column references.
		if (loc[0] > 0 && (lowerText[loc[0]-1] == '/' || lowerText[loc[0]-1] == '\\')) || (loc[1] < len(lowerText) && (lowerText[loc[1]] == '(' || lowerText[loc[1]] == '/')) {
			continue
		}
		if _, has := t.column(column); !has && !createsColumn(column) {
			report(table, column)
		}
	}
	for _, m := range sqlUpdateSet.FindAllStringSubmatch(text, -1) {
		table := strings.ToLower(m[1])
		if _, ok := byName[table]; !ok {
			continue
		}
		for _, a := range sqlAssignment.FindAllStringSubmatch(m[2], -1) {
			col := strings.ToLower(a[1])
			if !hasColumn([]string{table}, col) && !createsColumn(col) {
				report(table, col)
			}
		}
	}
	for _, m := range sqlInsertCols.FindAllStringSubmatch(text, -1) {
		table := strings.ToLower(m[1])
		if _, ok := byName[table]; !ok {
			continue
		}
		for _, raw := range strings.Split(m[2], ",") {
			col := strings.ToLower(strings.TrimSpace(raw))
			if snakeOrWord(col) && !hasColumn([]string{table}, col) && !createsColumn(col) {
				report(table, col)
			}
		}
	}
	for _, m := range sqlSelectFrom.FindAllStringSubmatch(text, -1) {
		from := strings.ToLower(m[2])
		if _, ok := byName[from]; !ok {
			continue
		}
		scope := []string{from}
		for _, j := range sqlJoinTable.FindAllStringSubmatch(m[3], -1) {
			scope = append(scope, strings.ToLower(j[1]))
		}
		for _, raw := range splitTopLevel(m[1]) {
			col := strings.ToLower(strings.TrimSpace(raw))
			if i := strings.LastIndex(col, "."); i >= 0 {
				continue // dotted references are checked above
			}
			if !snakeOrWord(col) || sqlNonColumnWords[col] || col == "*" {
				continue
			}
			if !hasColumn(scope, col) && !createsColumn(col) {
				report(scope[len(scope)-1], col)
			}
		}
	}
	for _, t := range tables {
		singular := strings.TrimSuffix(t.Name, "s")
		pattern := regexp.MustCompile(`(?i)\b(?:` + regexp.QuoteMeta(t.Name) + `|` + regexp.QuoteMeta(singular) + `)(?:'s)?\s+([a-z][a-z0-9_]*)\s+(?:is\s+(?:not\s+)?|=|==|!=|<>)\s*['"]`)
		for _, m := range pattern.FindAllStringSubmatch(text, -1) {
			col := strings.ToLower(m[1])
			if allColumns[col] && !hasColumn([]string{t.Name}, col) && !createsColumn(col) {
				report(t.Name, col)
			}
		}
	}
	for _, sentence := range planSentences(strings.NewReplacer("e.g.", "eg", "i.e.", "ie").Replace(text)) {
		lower := strings.ToLower(sentence)
		if !strings.Contains(lower, "'") {
			continue
		}
		var named []string
		for _, t := range tables {
			if tableNamedAsCode(lower, t.Name) {
				named = append(named, t.Name)
			}
		}
		if len(named) != 1 {
			continue
		}
		for _, m := range sqlBareComparison.FindAllStringSubmatch(lower, -1) {
			col := m[2]
			if strings.TrimSpace(m[1]) == "set" || !allColumns[col] || hasColumn(named, col) || createsColumn(col) || namesOtherOwner(lower, col, tables) {
				continue
			}
			report(named[0], col)
		}
	}
	if known != nil {
		for _, m := range backtickIdent.FindAllStringSubmatch(text, -1) {
			ident := m[1]
			if seen["?."+ident] || allColumns[ident] {
				continue
			}
			if _, isTable := byName[ident]; isTable || known(ident) || createsColumn(ident) || !nearColumn(ident, allColumns) {
				continue
			}
			seen["?."+ident] = true
			issues = append(issues, fmt.Sprintf("Unknown identifier (%s): `%s` is neither a column in the migrations nor an identifier in the source snapshot. Use the real column or field name from the schema or cited source, or state the forward migration that introduces it.", p.File, ident))
		}
	}
	sort.Strings(issues)
	return issues
}

// sqlBareComparison matches column = 'literal' without a table qualifier;
// group 1 is the preceding word so assignments (SET col = ...) are skipped.
var sqlBareComparison = regexp.MustCompile("(?:^|([a-z]+)\\s+|[^a-z0-9_.\\s])`?([a-z][a-z0-9_]*)`?\\s*(?:=|==|!=|<>)\\s*'")

// namesOtherOwner reports whether a sentence also refers, even in plain words,
// to a table that has the column: "keep the request status = 'SUBMITTED'" or
// "the PR status" next to a named products table is then ambiguous and left to
// the reviewer. Word forms come from the table name itself: the name, its
// singular, its last segment and the initials of a multi-segment name.
func namesOtherOwner(lower, column string, tables []SchemaTable) bool {
	for _, t := range tables {
		if _, ok := t.column(column); !ok {
			continue
		}
		for _, form := range tableWordForms(t.Name) {
			if strings.Contains(lower, form) && regexp.MustCompile(`\b`+regexp.QuoteMeta(form)+`\b`).MatchString(lower) {
				return true
			}
		}
	}
	return false
}

func tableWordForms(name string) []string {
	singular := strings.TrimSuffix(name, "s")
	segments := strings.Split(singular, "_")
	forms := []string{name, singular, strings.ReplaceAll(singular, "_", " "), segments[len(segments)-1]}
	if len(segments) > 1 {
		initials := ""
		for _, s := range segments {
			if s != "" {
				initials += s[:1]
			}
		}
		forms = append(forms, initials)
	}
	return forms
}

// tableNamedAsCode reports whether a sentence names a table as code: in
// backticks, as "<name> table" / "table <name>", or after FROM/JOIN. A plain
// English word such as "products" alone does not count.
func tableNamedAsCode(lower, table string) bool {
	if !strings.Contains(lower, table) {
		return false
	}
	q := regexp.QuoteMeta(table)
	return regexp.MustCompile("`" + q + "`" + `|\b` + q + `\s+table\b|\btable\s+` + q + `\b|\b(?:from|join)\s+` + q + `\b`).MatchString(lower)
}

var fileExtensionWords = map[string]bool{"go": true, "ts": true, "tsx": true, "js": true, "jsx": true, "sql": true, "md": true, "json": true, "yaml": true, "yml": true, "py": true, "txt": true, "html": true, "css": true}

// nearColumn reports whether an unknown snake_case identifier looks like a
// variant of an existing column (review_reason vs reason, product_status vs
// status). The generic id suffix and identifiers unrelated to any column are
// left to the reviewer.
func nearColumn(ident string, columns map[string]bool) bool {
	for column := range columns {
		if column != "id" && strings.HasSuffix(ident, "_"+column) {
			return true
		}
	}
	return false
}

func snakeOrWord(value string) bool {
	return sqlIdentifierRun.MatchString(value) && (snakeIdentAllowed.MatchString(value) || strings.ToLower(value) == value)
}

func describeColumns(t SchemaTable) string {
	parts := make([]string, 0, len(t.Columns))
	for _, c := range t.Columns {
		if c.Type != "" {
			parts = append(parts, c.Name+" ("+c.Type+")")
		} else {
			parts = append(parts, c.Name)
		}
	}
	return strings.Join(parts, ", ")
}

// validatePlanSchema rejects a plan that references schema elements absent
// from the approved snapshot. Tools without a schema catalog skip the check.
// Identifiers present in the evidence bundle (BPMN element IDs, cited source)
// are never reported as unknown.
func validatePlanSchema(p FilePlan, tools SourceTools, bundleText string) error {
	if p.Action != domain.ActionModify && p.Action != domain.ActionAdd {
		return nil
	}
	catalog, ok := tools.(SchemaTableCatalog)
	if !ok {
		return nil
	}
	var known func(string) bool
	if ids, ok := tools.(SourceIdentifierCatalog); ok {
		known = func(ident string) bool {
			return ids.ContainsSourceIdentifier(ident) || mentionsIdentifier(bundleText, ident)
		}
	}
	if issues := schemaReferenceIssues(p, catalog.SchemaTables(), known); len(issues) > 0 {
		return fmt.Errorf("%w: %s", ErrAgentPlanIncomplete, strings.Join(issues, " "))
	}
	return nil
}
