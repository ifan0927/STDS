package main

import (
	"cmp"
	"slices"
	"strings"
)

// missingComments names every table and column without a comment.
func missingComments(tables []table) []string {
	var missing []string
	for _, t := range tables {
		if strings.TrimSpace(t.Comment) == "" {
			missing = append(missing, t.Name)
		}
		for _, c := range t.Columns {
			if strings.TrimSpace(c.Comment) == "" {
				missing = append(missing, t.Name+"."+c.Name)
			}
		}
	}
	return missing
}

func header(title string) string {
	return "# " + title + "\n\n> 本檔由 `make generate` 產生，請勿手動修改。來源：執行所有 migration 後的資料庫結構。\n\n"
}

var constraintTypes = map[string]string{"p": "主鍵", "f": "外鍵", "u": "唯一", "x": "排除", "c": "CHECK"}

func tablesDocument(tables []table) string {
	var b strings.Builder
	b.WriteString(header("資料表說明") + "主鍵、唯一與排除限制自帶的索引不另外列出。資料表之間的關聯見 [ER 圖](er-diagram.md)。\n")
	for _, t := range tables {
		b.WriteString("\n## " + t.Name + "\n\n" + text(t.Comment) + "\n\n")
		row(&b, "欄位", "型別", "可為空", "預設值", "說明")
		row(&b, "---", "---", "---", "---", "---")
		for _, c := range t.Columns {
			nullable := "否"
			if c.Nullable {
				nullable = "是"
			}
			row(&b, code(c.Name), code(c.Type), nullable, code(c.Default), text(c.Comment))
		}
		b.WriteString("\n")
		row(&b, "限制", "種類", "定義")
		row(&b, "---", "---", "---")
		for _, k := range t.Constraints {
			row(&b, code(k.Name), cmp.Or(constraintTypes[k.Type], k.Type), code(k.Definition))
		}
		if len(t.Indexes) != 0 {
			b.WriteString("\n索引：\n\n")
			for _, def := range t.Indexes {
				b.WriteString("- " + code(def) + "\n")
			}
		}
	}
	return b.String()
}

// erDocument draws every table and one line per foreign key, from the
// referenced table to the one holding the key.
func erDocument(tables []table) string {
	var b strings.Builder
	b.WriteString(header("ER 圖") + "每條線是一個外鍵，線上的文字是外鍵欄位。欄位細節見[資料表說明](tables.md)。\n\n```mermaid\nerDiagram\n")
	for _, t := range tables {
		b.WriteString("    " + t.Name + "\n")
	}
	for _, t := range tables {
		for _, k := range t.Constraints {
			if k.Type == "f" {
				b.WriteString("    " + k.References + " " + cardinality(t, k) + " " + t.Name + ` : "` + strings.Join(k.Columns, ", ") + "\"\n")
			}
		}
	}
	b.WriteString("```\n")
	return b.String()
}

// cardinality is the Mermaid line for foreign key k of t: the referenced
// row is optional when a key column may be null, and is referenced at most
// once when the key columns contain a unique key of t.
func cardinality(t table, k constraint) string {
	one, many := "||", "o{"
	for _, c := range t.Columns {
		if c.Nullable && slices.Contains(k.Columns, c.Name) {
			one = "|o"
		}
	}
	for _, key := range t.UniqueKeys {
		if !slices.ContainsFunc(key, func(c string) bool { return !slices.Contains(k.Columns, c) }) {
			many = "o|"
		}
	}
	return one + "--" + many
}

// row writes one Markdown table row; the cells hold no newlines.
func row(b *strings.Builder, cells ...string) {
	for _, c := range cells {
		b.WriteString("| " + strings.ReplaceAll(c, "|", `\|`) + " ")
	}
	b.WriteString("|\n")
}

// text renders a comment on one line, keeping <...> from becoming HTML.
func text(s string) string {
	return strings.NewReplacer("<", "&lt;", "\n", "<br>").Replace(s)
}

// code renders SQL on one line as a code span, or nothing when empty.
func code(s string) string {
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\n", " ")
	if strings.Contains(s, "`") {
		return "`` " + s + " ``"
	}
	return "`" + s + "`"
}
