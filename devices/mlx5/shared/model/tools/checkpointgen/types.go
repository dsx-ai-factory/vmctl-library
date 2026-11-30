// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	out := map[string]any{}
	files, err := filepath.Glob(os.Args[1] + "/*.go")
	if err != nil {
		panic(err)
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") || strings.HasPrefix(filepath.Base(path), "checkpoint") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			panic(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			t, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			b := new(bytes.Buffer)
			if err := format.Node(b, token.NewFileSet(), t.Type); err != nil {
				panic(err)
			}
			rec := map[string]any{"type": b.String()}
			if st, ok := t.Type.(*ast.StructType); ok {
				fields := []map[string]string{}
				for _, field := range st.Fields.List {
					b := new(bytes.Buffer)
					if err := format.Node(b, token.NewFileSet(), field.Type); err != nil {
						panic(err)
					}
					names := field.Names
					if len(names) == 0 {
						switch typ := field.Type.(type) {
						case *ast.Ident:
							names = []*ast.Ident{ast.NewIdent(typ.Name)}
						case *ast.SelectorExpr:
							names = []*ast.Ident{ast.NewIdent(typ.Sel.Name)}
						}
					}
					for _, name := range names {
						fields = append(fields, map[string]string{"name": name.Name, "type": b.String()})
					}
				}
				rec["fields"] = fields
			}
			out[t.Name.Name] = rec
			return false
		})
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		panic(err)
	}
}
