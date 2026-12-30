// SPDX-License-Identifier: Elastic-2.0
package config_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/casecount/internal/config"
)

type setting struct {
	command, fallback string
	secret            bool
}

// Load reads migration settings inside its early return branch. Value supplies
// defaults and ReadSecret accepts exactly one of two environment variables.
func loaderSettings(t *testing.T) map[string]setting {
	t.Helper()
	src, err := os.ReadFile("config.go")
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "config.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]setting{}
	var migration *ast.BlockStmt
	ast.Inspect(file.Scope.Objects["Load"].Decl.(*ast.FuncDecl).Body, func(node ast.Node) bool {
		if branch, ok := node.(*ast.IfStmt); ok {
			if id, ok := branch.Cond.(*ast.Ident); ok && id.Name == "migrate" {
				migration = branch.Body
			}
		}
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn, ok := call.Fun.(*ast.Ident)
		if !ok || (fn.Name != "Value" && fn.Name != "ReadSecret") {
			return true
		}
		key := "CASECOUNT_" + strings.Trim(call.Args[0].(*ast.BasicLit).Value, "\"")
		entry := setting{command: "serve", fallback: "-", secret: fn.Name == "ReadSecret"}
		if migration != nil && migration.Pos() < call.Pos() && call.End() < migration.End() {
			entry.command = "migrate"
		}
		if entry.secret {
			out[key+"_FILE"] = entry
		} else {
			arg := call.Args[1]
			if value := strings.Trim(string(src[arg.Pos()-1:arg.End()-1]), "\""); value != "" {
				entry.fallback = value
			}
		}
		out[key] = entry
		return true
	})
	return out
}

func TestSettingsReference(t *testing.T) {
	expected := loaderSettings(t)
	for _, lang := range []string{"en", "de"} {
		t.Run(lang, func(t *testing.T) {
			path := "../../docs/"
			if lang == "de" {
				path += "de/"
			}
			data, err := os.ReadFile(path + "04.reference/2.settings.md")
			if err != nil {
				t.Fatal(err)
			}
			seen := map[string]bool{}
			flags := map[string]string{}
			command := ""
			for _, line := range strings.Split(string(data), "\n") {
				if strings.HasPrefix(line, "## ") {
					command = line[3:]
				}
				if !strings.HasPrefix(line, "| `") {
					continue
				}
				cols := strings.Split(line, "|")
				key := strings.Trim(cols[1], " `")
				want, ok := expected[key]
				if !ok {
					t.Errorf("%s unexpected setting", key)
					continue
				}
				if seen[key] {
					t.Errorf("%s duplicate setting", key)
				}
				seen[key] = true
				if len(cols) != 7 {
					t.Fatalf("%s malformed row", key)
				}
				if command != want.command || strings.Trim(cols[3], " `") != want.fallback {
					t.Errorf("%s expected %s default %s", key, want.command, want.fallback)
				}
				flags[key] = strings.TrimSpace(cols[2])
				example := strings.Trim(cols[4], " `")
				if strings.HasSuffix(key, "_FILE") {
					example = ""
				}
				t.Setenv(key, example)
			}
			for key := range expected {
				if !seen[key] {
					t.Errorf("%s missing setting", key)
				}
			}
			if t.Failed() {
				return
			}
			for _, migrate := range []bool{false, true} {
				if _, err := config.Load(migrate); err != nil {
					t.Fatalf("invalid examples: %v", err)
				}
			}
			// Required fields have no declarative tag. Ask the loader with one
			// value removed from the documented working example.
			for key, entry := range expected {
				flag := "one"
				if !entry.secret {
					value := os.Getenv(key)
					t.Setenv(key, "")
					_, err := config.Load(entry.command == "migrate")
					t.Setenv(key, value)
					flag = "optional"
					if err != nil {
						flag = "required"
					}
				}
				if strings.HasPrefix(key, "CASECOUNT_SOLOBILL") {
					flag = "optional"
				}
				if flags[key] != flag {
					t.Errorf("%s expected %s, got %s", key, flag, flags[key])
				}
			}
		})
	}
}
