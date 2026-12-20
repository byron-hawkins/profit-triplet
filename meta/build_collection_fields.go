package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type buildCollectionUse struct {
	pkg, owner, name string
}

func collectBuildCollectionUses(pkg *buildPackage, uses map[buildCollectionUse]bool) {
	for _, file := range pkg.files {
		lines := strings.SplitAfter(string(stripBuildComments(pkg.fset, file)), "\n")
		for _, annotation := range file.annotations {
			target := nextBuildTarget(file.ast, annotation.comment.End())
			add := func(expression, role string) {
				_, pos, reason := buildInsertionPoint(pkg, file, annotation.comment, target, role, annotation.value.Labels, lines)
				if reason != "" {
					return
				}
				source := rewriteExtensions(expression)
				expr, err := parser.ParseExpr(source)
				if err != nil {
					return
				}
				ast.Inspect(expr, func(node ast.Node) bool {
					selector, ok := node.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					start, end := int(selector.X.Pos())-1, int(selector.X.End())-1
					value, err := types.Eval(pkg.fset, pkg.pkg, pos, source[start:end])
					if err != nil || value.Type == nil {
						return true
					}
					owner := types.Unalias(value.Type)
					if pointer, ok := owner.(*types.Pointer); ok {
						owner = types.Unalias(pointer.Elem())
					}
					named, ok := owner.(*types.Named)
					if ok && named.Obj().Pkg() != nil {
						uses[buildCollectionUse{named.Obj().Pkg().Path(), named.Obj().Name(), selector.Sel.Name}] = true
					}
					return true
				})
			}
			for _, condition := range annotation.value.Invariants {
				if condition.Transition == nil {
					add(condition.Expression, condition.Role)
				}
			}
			for _, state := range annotation.value.States {
				role := "post-condition"
				if _, ok := target.(*ast.ReturnStmt); ok {
					role = "pre-condition"
				}
				add(state.Collection, role)
				add(state.Operand, role)
			}
		}
	}
}

func injectBuildCollectionFields(fset *token.FileSet, file *buildFile, source []byte, collections []buildCollection) []byte {
	fields := make(map[int]string)
	for _, collection := range collections {
		if collection.file != file {
			continue
		}
		offset := fset.PositionFor(collection.structure.Fields.Closing, false).Offset
		typ := "[]" + collection.typeSrc
		if collection.kind == "set" {
			typ = "map[" + collection.typeSrc + "]struct{}"
		}
		if fields[offset] == "" && len(collection.structure.Fields.List) != 0 {
			previous := strings.TrimRight(string(source[:offset]), " \t\r\n")
			trailing := string(source[len(previous):offset])
			if !strings.HasSuffix(previous, ";") && !strings.Contains(trailing, "\n") {
				fields[offset] = "; "
			}
		}
		fields[offset] += collection.name + " " + typ + "; "
	}
	var offsets []int
	for offset := range fields {
		offsets = append(offsets, offset)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(offsets)))
	for _, offset := range offsets {
		source = append(append(append([]byte(nil), source[:offset]...), fields[offset]...), source[offset:]...)
	}
	return source
}

// Dependency annotations provide field declarations without checking their probes.
func dependencyCollectionFiles(info packageInfo, uses map[buildCollectionUse]bool) ([]generatedDependency, error) {
	var generated []generatedDependency
	needed := false
	for use := range uses {
		if use.pkg == info.ImportPath {
			needed = true
			break
		}
	}
	if !needed {
		return nil, nil
	}
	for _, name := range info.GoFiles {
		path := filepath.Join(info.Dir, name)
		source, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("meta build: reading dependency %s: %w", path, err)
		}
		if !bytes.Contains(source, []byte("/* @={")) && !bytes.Contains(source, []byte("/* @=[")) {
			continue
		}
		fset := token.NewFileSet()
		fileAST, err := parser.ParseFile(fset, path, source, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("meta build: parsing dependency %s: %w", path, err)
		}
		file := &buildFile{path: path, source: source, ast: fileAST}
		var collections []buildCollection
		for _, group := range fileAST.Comments {
			for _, comment := range group.List {
				if !strings.HasPrefix(comment.Text, "/* @={") && !strings.HasPrefix(comment.Text, "/* @=[") {
					continue
				}
				decl, ok := nextBuildTarget(fileAST, comment.End()).(*ast.GenDecl)
				if !ok || decl.Tok != token.TYPE || len(decl.Specs) != 1 {
					continue
				}
				spec, ok := decl.Specs[0].(*ast.TypeSpec)
				if !ok {
					continue
				}
				var ownerNeeded bool
				for use := range uses {
					if use.pkg == info.ImportPath && use.owner == spec.Name.Name {
						ownerNeeded = true
						break
					}
				}
				if !ownerNeeded {
					continue
				}
				a, err := parseAnnotation(comment.Text)
				if err != nil {
					return nil, fmt.Errorf("meta build: parsing collection metadata in %s:%d: %w", path, fset.Position(comment.Pos()).Line, err)
				}
				structure, ok := spec.Type.(*ast.StructType)
				if !ok || spec.Assign.IsValid() {
					return nil, fmt.Errorf("meta build: NYI: dependency collections on non-struct types in %s:%d", path, fset.Position(comment.Pos()).Line)
				}
				for _, item := range a.Collections {
					if !uses[buildCollectionUse{info.ImportPath, spec.Name.Name, item.Name}] {
						continue
					}
					collections = append(collections, buildCollection{name: item.Name, kind: item.Kind, typeSrc: item.Type, structure: structure, file: file})
				}
			}
		}
		if len(collections) != 0 {
			generated = append(generated, generatedDependency{path, injectBuildCollectionFields(fset, file, source, collections)})
		}
	}
	return generated, nil
}

type generatedDependency struct {
	path   string
	source []byte
}
