// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package mlx5_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// Keep layout resolution in package initialization or control-plane code.
func TestPacketPathUsesResolvedFields(t *testing.T) {
	const packetFunctions = `
 Write receiveMetadata packetMatch packetMatchOuter rssHash refresh ingressMatch ingressMatchMetadata
 switchMatch forwardSwitchPacket deliverSwitchPacket dispatchReceive receive
 walkPacketFlowResult resolveTIR rtcMatchHashDirection copyMetadataToHeaders
 selectTagFormatLegacy selectHeaderTypes restoreIPv4Fields restoreIPv6Fields
 keyAllows keyRange keyTransfer receiveKeyRange receiveKeyWrite transfer Validate
 transferOwnedRegisteredMemory userKernelMTTWriteRange
 cqAvailable resumeCompletion notifyCQ armCQ ringSQ countOutOfBuffer
 run hairpinPeer processHairpin sourceGVMI`
	for dir, names := range map[string]string{
		"model":           packetFunctions,
		"shared/ethernet": "PacketMatch PacketMatchOuter RssHash",
	} {
		files, err := filepath.Glob(dir + "/*.go")
		if err != nil || len(files) == 0 {
			t.Fatalf("reading %s: %v", dir, err)
		}
		check := map[string]bool{}
		for _, name := range strings.Fields(names) {
			check[name] = true
		}
		fs := token.NewFileSet()
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			src, err := parser.ParseFile(fs, file, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			for _, decl := range src.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || !check[fn.Name.Name] || fn.Body == nil {
					continue
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					switch f := call.Fun.(type) {
					case *ast.Ident:
						switch f.Name {
						case "get", "get32", "set", "field", "field32", "section", "layoutSize":
							t.Errorf("%s: pre-resolve wire fields in %s", fs.Position(f.Pos()), fn.Name)
						}
					case *ast.SelectorExpr:
						pkg, ok := f.X.(*ast.Ident)
						if ok && (pkg.Name == "wire" || pkg.Name == "protocol") {
							switch f.Sel.Name {
							case "Get", "Get32", "Set", "Lookup", "Lookup32", "Section", "Size":
								t.Errorf("%s: pre-resolve wire fields in %s", fs.Position(f.Pos()), fn.Name)
							}
						}
					}
					return true
				})
			}
		}
	}
}
