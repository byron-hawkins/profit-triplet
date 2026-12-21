package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
)

func collectBuildCollections(pkg *buildPackage) ([]buildCollection, map[*buildFile][]buildProblem) {
	var collections []buildCollection
	problems := make(map[*buildFile][]buildProblem)
	for _, file := range pkg.files {
		for _, annotation := range file.annotations {
			if annotation.value.Kind != "collection" {
				continue
			}
			line := pkg.fset.PositionFor(annotation.comment.Pos(), false).Line
			target := nextBuildTarget(file.ast, annotation.comment.End())
			decl, ok := target.(*ast.GenDecl)
			if !ok || decl.Tok != token.TYPE || len(decl.Specs) != 1 {
				problems[file] = append(problems[file], buildProblem{line, "NYI: collection declaration is not attached to one Go type"})
				continue
			}
			spec, ok := decl.Specs[0].(*ast.TypeSpec)
			if !ok {
				problems[file] = append(problems[file], buildProblem{line, "NYI: collection declaration is not attached to a type specification"})
				continue
			}
			structure, ok := spec.Type.(*ast.StructType)
			if !ok || spec.Assign.IsValid() {
				problems[file] = append(problems[file], buildProblem{line, "NYI: abstract collections on non-struct types"})
				continue
			}
			owner := pkg.typesInfo.Defs[spec.Name].Type()
			for _, declaration := range annotation.value.Collections {
				if object, _, _ := types.LookupFieldOrMethod(owner, true, pkg.pkg, declaration.Name); object != nil {
					problems[file] = append(problems[file], buildProblem{line, fmt.Sprintf("abstract collection %q collides with a member of %s", declaration.Name, spec.Name.Name)})
					continue
				}
				var elementType types.Type
				evaluated, err := types.Eval(pkg.fset, pkg.pkg, annotation.comment.Pos(), declaration.Type)
				if err == nil && evaluated.IsType() {
					elementType = evaluated.Type
				}
				collections = append(collections, buildCollection{
					name:        declaration.Name,
					kind:        declaration.Kind,
					typeSrc:     declaration.Type,
					elementType: elementType,
					owner:       owner,
					ownerPkg:    pkg.info.ImportPath,
					ownerName:   spec.Name.Name,
					structure:   structure,
					file:        file,
					line:        line,
				})
			}
		}
	}
	return collections, problems
}

func buildCollectionStateProbe(pkg *buildPackage, file *buildFile, state state, pos token.Pos) (string, error) {
	target, err := parser.ParseExpr(state.Collection)
	if err != nil {
		return "", fmt.Errorf("invalid collection selector %q: %w", state.Collection, err)
	}
	selector, ok := target.(*ast.SelectorExpr)
	if !ok {
		return "", fmt.Errorf("invalid collection selector %q", state.Collection)
	}
	stem := state.Collection[:int(selector.X.End())-1]
	resolved, err := types.Eval(pkg.fset, pkg.pkg, pos, stem)
	if err != nil {
		return "", fmt.Errorf("collection selector %q: %w", state.Collection, err)
	}
	owner := types.Unalias(resolved.Type)
	if pointer, ok := owner.(*types.Pointer); ok {
		owner = types.Unalias(pointer.Elem())
	}
	var match *buildCollection
	for i := range pkg.collections {
		if pkg.collections[i].name != selector.Sel.Name || !types.Identical(types.Unalias(pkg.collections[i].owner), owner) {
			continue
		}
		if match != nil {
			return "", fmt.Errorf("collection %q resolves to multiple declarations", state.Collection)
		}
		match = &pkg.collections[i]
	}
	if match == nil {
		if named, ok := owner.(*types.Named); ok {
			if named.Obj().Pkg() != nil && named.Obj().Pkg().Path() != pkg.info.ImportPath {
				return "", fmt.Errorf("NYI: cross-package collection state target %q", state.Collection)
			}
			if named.TypeArgs() != nil && named.TypeArgs().Len() != 0 {
				return "", fmt.Errorf("NYI: generic collection state target %q", state.Collection)
			}
		}
		return "", fmt.Errorf("no abstract collection for %q", state.Collection)
	}
	if match.elementType == nil {
		return "", fmt.Errorf("NYI: cannot resolve element type %q for collection %q", match.typeSrc, state.Collection)
	}
	expression, err := parser.ParseExpr(state.Operand)
	if err != nil {
		return "", fmt.Errorf("NYI: cannot parse state operand %q: %w", state.Operand, err)
	}
	operandType, err := buildStateOperandType(pkg, file, expression, state.Operand, pos)
	if err != nil {
		return "", fmt.Errorf("state operand %q: %w", state.Operand, err)
	}
	operand := state.Operand
	if types.AssignableTo(operandType, match.elementType) {
		if match.kind == "set" {
			return "_ = " + state.Collection + "[" + operand + "]", nil
		}
		return "_ = append(" + state.Collection + ", " + operand + ")", nil
	}
	switch types.Unalias(operandType).Underlying().(type) {
	case *types.Slice, *types.Array:
		if match.kind == "set" {
			name := "__metaElement"
			for i := 0; strings.Contains(string(file.source), name); i++ {
				name = fmt.Sprintf("__metaElement%d", i)
			}
			return "for _, " + name + " := range " + operand + " { _ = " + state.Collection + "[" + name + "] }", nil
		}
		if _, ok := types.Unalias(operandType).Underlying().(*types.Array); ok {
			operand = "(" + operand + ")[:]"
		}
		return "_ = append(" + state.Collection + ", " + operand + "...)", nil
	default:
		if match.kind == "set" {
			return "_ = " + state.Collection + "[" + operand + "]", nil
		}
		return "_ = append(" + state.Collection + ", " + operand + ")", nil
	}
}

func buildStateOperandType(pkg *buildPackage, file *buildFile, expression ast.Expr, source string, pos token.Pos) (types.Type, error) {
	if value, err := types.Eval(pkg.fset, pkg.pkg, pos, source); err == nil && value.Type != nil {
		return value.Type, nil
	}
	if ident, ok := expression.(*ast.Ident); ok {
		switch ident.Name {
		case "nil":
			return types.Typ[types.UntypedNil], nil
		case "true", "false":
			return types.Typ[types.UntypedBool], nil
		}
		if object := types.Universe.Lookup(ident.Name); object != nil {
			return object.Type(), nil
		}
	}
	return buildExpressionType(pkg, file, expression, pos)
}
