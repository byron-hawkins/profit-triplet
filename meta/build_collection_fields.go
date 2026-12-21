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

func checkBuildCollectionLiterals(pkg *buildPackage, uses map[buildCollectionUse]bool) error {
	for _, file := range pkg.files {
		var problem error
		ast.Inspect(file.ast, func(node ast.Node) bool {
			literal, ok := node.(*ast.CompositeLit)
			if !ok || len(literal.Elts) == 0 {
				return true
			}
			if _, keyed := literal.Elts[0].(*ast.KeyValueExpr); keyed {
				return true
			}
			value := pkg.typesInfo.Types[literal]
			if value.Type == nil {
				return true
			}
			for _, collection := range pkg.collections {
				key := buildCollectionUse{pkg.info.ImportPath, collection.ownerName, collection.name}
				if uses[key] && types.Identical(types.Unalias(value.Type), types.Unalias(collection.owner)) {
					line := pkg.fset.PositionFor(literal.Pos(), false).Line
					problem = fmt.Errorf("meta build: NYI: synthetic collection field on %s conflicts with unkeyed struct literal at %s:%d", collection.ownerName, file.path, line)
					return false
				}
			}
			return true
		})
		if problem != nil {
			return problem
		}
	}
	return nil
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

func injectBuildCollectionFields(fset *token.FileSet, file *buildFile, source []byte, collections []buildCollection, uses map[buildCollectionUse]bool) []byte {
	fields := make(map[int]string)
	for _, collection := range collections {
		if collection.file != file || !uses[buildCollectionUse{
			pkg: collection.ownerPkg, owner: collection.ownerName, name: collection.name,
		}] {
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

func lowerBuildCollectionOperations(pkg *buildPackage, file *buildFile, source string, pos token.Pos) (string, []buildCollectionOperationHelper, error) {
	expression, err := parser.ParseExpr(source)
	if err != nil {
		return "", nil, fmt.Errorf("NYI: cannot parse expression for collection operation lowering: %w", err)
	}
	type replacement struct {
		start, end int
		text       string
	}
	var replacements []replacement
	var generated []buildCollectionOperationHelper
	var problem error
	ast.Inspect(expression, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		method, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || (method.Sel.Name != "containsEquivalent" && method.Sel.Name != "sequence") {
			return true
		}
		receiver, ok := method.X.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		start := int(receiver.X.Pos()) - 1
		end := int(receiver.X.End()) - 1
		value, err := types.Eval(pkg.fset, pkg.pkg, pos, source[start:end])
		if err != nil || value.Type == nil {
			return true
		}
		owner := types.Unalias(value.Type)
		if pointer, ok := owner.(*types.Pointer); ok {
			owner = types.Unalias(pointer.Elem())
		}
		var collection *buildCollection
		for i := range pkg.collections {
			candidate := &pkg.collections[i]
			if candidate.name == receiver.Sel.Name && types.Identical(types.Unalias(candidate.owner), owner) {
				collection = candidate
				break
			}
		}
		if collection == nil {
			return true
		}
		if _, err := types.Eval(pkg.fset, pkg.pkg, pos, collection.typeSrc); err != nil {
			problem = fmt.Errorf("NYI: collection element type %q is not in scope for operation lowering", collection.typeSrc)
			return false
		}
		if call.Ellipsis.IsValid() {
			problem = fmt.Errorf("NYI: variadic abstract collection operation")
			return false
		}
		helper, isNew := collectionOperationHelper(pkg, file, *collection, method.Sel.Name)
		if isNew {
			generated = append(generated, helper)
		}
		callStart, callEnd := int(call.Pos())-1, int(call.End())-1
		var args []string
		args = append(args, source[int(receiver.Pos())-1:int(receiver.End())-1])
		for _, arg := range call.Args {
			args = append(args, source[int(arg.Pos())-1:int(arg.End())-1])
		}
		replacements = append(replacements, replacement{callStart, callEnd, helper.name + "(" + strings.Join(args, ", ") + ")"})
		return true
	})
	if problem != nil {
		return "", nil, problem
	}
	sort.Slice(replacements, func(i, j int) bool { return replacements[i].start > replacements[j].start })
	for _, item := range replacements {
		source = source[:item.start] + item.text + source[item.end:]
	}
	return source, generated, nil
}

func collectionOperationHelper(pkg *buildPackage, file *buildFile, collection buildCollection, operation string) (buildCollectionOperationHelper, bool) {
	for _, helper := range pkg.collectionHelpers {
		if helper.kind == collection.kind && helper.operation == operation &&
			helper.file == file && types.Identical(helper.elementType, collection.elementType) {
			return helper, false
		}
	}
	name := uniqueBuildName(pkg, "__metaAC_"+collection.kind+"_"+operation)
	element := collection.typeSrc
	container := "[]" + element
	if collection.kind == "set" {
		container = "map[" + element + "]struct{}"
	}
	helper := buildCollectionOperationHelper{
		kind: collection.kind, operation: operation, name: name,
		elementType: collection.elementType, file: file,
	}
	switch operation {
	case "containsEquivalent":
		if collection.kind == "set" {
			helper.declaration = fmt.Sprintf("func %s(t %s, e %s, equivalence func(%s, %s) int) bool { for key := range t { if equivalence(key, e) == 0 { return true } }; return false }", name, container, element, element, element)
		} else {
			helper.declaration = fmt.Sprintf("func %s(t %s, e %s, equivalence func(%s, %s) int) bool { for _, item := range t { if equivalence(item, e) == 0 { return true } }; return false }", name, container, element, element, element)
		}
	case "sequence":
		slicesAlias := uniqueBuildName(pkg, "__metaSlices")
		helper.imports = append(helper.imports, slicesAlias+" \"slices\"")
		if collection.kind == "set" {
			mapsAlias := uniqueBuildName(pkg, "__metaMaps")
			helper.imports = append(helper.imports, mapsAlias+" \"maps\"")
			helper.declaration = fmt.Sprintf("func %s(t %s, comparator func(%s, %s) int) []%s { return %s.SortedFunc(%s.Keys(t), comparator) }", name, container, element, element, element, slicesAlias, mapsAlias)
		} else {
			helper.declaration = fmt.Sprintf("func %s(t %s, comparator func(%s, %s) int) []%s { return %s.SortedFunc(%s.Values(t), comparator) }", name, container, element, element, element, slicesAlias, slicesAlias)
		}
	}
	pkg.collectionHelpers = append(pkg.collectionHelpers, helper)
	return helper, true
}

func uniqueBuildName(pkg *buildPackage, prefix string) string {
	for i := 0; ; i++ {
		name := fmt.Sprintf("%s%d", prefix, i)
		if pkg.pkg.Scope().Lookup(name) != nil {
			continue
		}
		found := false
		for _, file := range pkg.files {
			ast.Inspect(file.ast, func(node ast.Node) bool {
				if ident, ok := node.(*ast.Ident); ok && ident.Name == name {
					found = true
					return false
				}
				return !found
			})
			if found {
				break
			}
		}
		for _, helper := range pkg.collectionHelpers {
			found = found || helper.name == name
			for _, imported := range helper.imports {
				found = found || strings.HasPrefix(imported, name+" ")
			}
		}
		if !found {
			return name
		}
	}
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
					if hasUnkeyedLiteralFor(fileAST, spec.Name.Name) {
						return nil, fmt.Errorf("meta build: NYI: synthetic collection field on %s conflicts with an unkeyed struct literal in %s", spec.Name.Name, path)
					}
					collections = append(collections, buildCollection{name: item.Name, kind: item.Kind, typeSrc: item.Type, ownerPkg: info.ImportPath, ownerName: spec.Name.Name, structure: structure, file: file})
				}
			}
		}
		if len(collections) != 0 {
			generated = append(generated, generatedDependency{path, injectBuildCollectionFields(fset, file, source, collections, uses)})
		}
	}
	return generated, nil
}

func hasUnkeyedLiteralFor(file *ast.File, typeName string) bool {
	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		literal, ok := node.(*ast.CompositeLit)
		if !ok || len(literal.Elts) == 0 {
			return true
		}
		if _, keyed := literal.Elts[0].(*ast.KeyValueExpr); keyed {
			return true
		}
		base := literal.Type
		for {
			switch typ := base.(type) {
			case *ast.IndexExpr:
				base = typ.X
			case *ast.IndexListExpr:
				base = typ.X
			case *ast.ParenExpr:
				base = typ.X
			default:
				if ident, ok := base.(*ast.Ident); ok && ident.Name == typeName {
					found = true
				}
				return !found
			}
		}
	})
	return found
}

type generatedDependency struct {
	path   string
	source []byte
}
