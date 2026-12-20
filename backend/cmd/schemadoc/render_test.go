package main

import (
	"slices"
	"strings"
	"testing"
)

// sample covers every kind of constraint and each shape of foreign key.
func sample() []table {
	return []table{
		{
			Name: "person", Comment: "人員 <系統>\n第二行",
			Columns: []column{
				{Name: "id", Type: "bigint", Default: "GENERATED ALWAYS AS IDENTITY", Comment: "識別碼"},
				{Name: "note", Type: "text", Nullable: true, Comment: "a|b"},
				{Name: "guide_id", Type: "bigint", Nullable: true, Comment: "帶領者"},
			},
			Constraints: []constraint{
				{Name: "person_pkey", Type: "p", Definition: "PRIMARY KEY (id)", Columns: []string{"id"}},
				{Name: "person_guide_fkey", Type: "f", Definition: "FOREIGN KEY (guide_id) REFERENCES person(id)", Columns: []string{"guide_id"}, References: "person"},
				{Name: "person_note_key", Type: "u", Definition: "UNIQUE (note)", Columns: []string{"note"}},
				{Name: "person_no_overlap", Type: "x", Definition: "EXCLUDE USING gist (id WITH =)", Columns: []string{"id"}},
				{Name: "person_note_check", Type: "c", Definition: "CHECK (note ~ 'a|b`c')", Columns: []string{"note"}},
			},
			Indexes:    []string{"CREATE INDEX person_note_idx ON public.person USING btree (note)"},
			UniqueKeys: [][]string{{"id"}, {"note"}},
		},
		{
			Name: "visit", Comment: "造訪",
			Columns: []column{
				{Name: "person_id", Type: "bigint", Comment: "人員"},
				{Name: "day", Type: "date", Comment: "日期"},
				{Name: "badge_id", Type: "bigint", Comment: "識別證"},
			},
			Constraints: []constraint{
				{Name: "visit_badge_fkey", Type: "f", Definition: "FOREIGN KEY (badge_id) REFERENCES person(id)", Columns: []string{"badge_id"}, References: "person"},
				{Name: "visit_person_fkey", Type: "f", Definition: "FOREIGN KEY (person_id) REFERENCES person(id)", Columns: []string{"person_id"}, References: "person"},
			},
			UniqueKeys: [][]string{{"person_id", "day"}, {"badge_id"}},
		},
	}
}

// body drops the generated-file header, which must come first.
func body(t *testing.T, title, doc string) string {
	t.Helper()
	rest, ok := strings.CutPrefix(doc, header(title))
	if !ok || !strings.Contains(header(title), "請勿手動修改") {
		t.Fatalf("document does not start with the generated-file header:\n%s", doc)
	}
	return rest
}

func TestTablesDocument(t *testing.T) {
	want := "主鍵、唯一與排除限制自帶的索引不另外列出。資料表之間的關聯見 [ER 圖](er-diagram.md)。\n" + `
## person

人員 &lt;系統><br>第二行

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| 'id' | 'bigint' | 否 | 'GENERATED ALWAYS AS IDENTITY' | 識別碼 |
| 'note' | 'text' | 是 |  | a\|b |
| 'guide_id' | 'bigint' | 是 |  | 帶領者 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| 'person_pkey' | 主鍵 | 'PRIMARY KEY (id)' |
| 'person_guide_fkey' | 外鍵 | 'FOREIGN KEY (guide_id) REFERENCES person(id)' |
| 'person_note_key' | 唯一 | 'UNIQUE (note)' |
| 'person_no_overlap' | 排除 | 'EXCLUDE USING gist (id WITH =)' |
| 'person_note_check' | CHECK | '' CHECK (note ~ "a\|b'c") '' |

索引：

- 'CREATE INDEX person_note_idx ON public.person USING btree (note)'
`
	// The raw string cannot hold backticks: ' stands for them, " for '.
	want = strings.NewReplacer("'", "`", `"`, "'").Replace(want)
	if got := body(t, "資料表說明", tablesDocument(sample()[:1])); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestERDocument(t *testing.T) {
	_, got, _ := strings.Cut(body(t, "ER 圖", erDocument(sample())), "```mermaid\n")
	want := `erDiagram
    person
    visit
    person |o--o{ person : "guide_id"
    person ||--o| visit : "badge_id"
    person ||--o{ visit : "person_id"
` + "```\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestMissingComments(t *testing.T) {
	tables := sample()
	if got := missingComments(tables); len(got) != 0 {
		t.Errorf("complete sample: missing %v, want none", got)
	}
	tables[0].Comment, tables[1].Columns[1].Comment = "", " "
	if got, want := missingComments(tables), []string{"person", "visit.day"}; !slices.Equal(got, want) {
		t.Errorf("missing %v, want %v", got, want)
	}
}
