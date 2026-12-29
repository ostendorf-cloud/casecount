// SPDX-License-Identifier: Elastic-2.0
package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func commandFlags(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for node := range ast.Preorder(file) {
		sw, ok := node.(*ast.SwitchStmt)
		if !ok {
			continue
		}
		tag, ok := sw.Tag.(*ast.Ident)
		if !ok || tag.Name != "cmd" {
			continue
		}
		var flags []string
		for _, clause := range sw.Body.List {
			for _, expr := range clause.(*ast.CaseClause).List {
				literal, ok := expr.(*ast.BasicLit)
				if !ok {
					t.Fatalf("cannot read command at position %d", expr.Pos())
				}
				name, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Fatal(err)
				}
				if strings.HasPrefix(name, "-") {
					flags = append(flags, name)
				}
			}
		}
		slices.Sort(flags)
		return flags
	}
	t.Fatal("cannot find the command switch in main.go")
	return nil
}

func TestFlagReference(t *testing.T) {
	t.Parallel()
	want := commandFlags(t)
	for lang, dir := range map[string]string{"en": "../../docs/", "de": "../../docs/de/"} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			page, err := os.ReadFile(dir + "04.reference/1.commands.md")
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for line := range strings.SplitSeq(string(page), "\n") {
				cells := strings.Split(line, "|")
				if len(cells) != 7 {
					continue
				}
				for _, cell := range cells[1:3] {
					value := strings.Trim(strings.TrimSpace(cell), "`")
					if strings.HasPrefix(value, "-") && strings.Trim(value, "-") != "" {
						got = append(got, value)
					}
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("documented flags %q, CLI accepts %q", got, want)
			}
		})
	}
}
