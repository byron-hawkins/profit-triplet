package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
)

func collectBuildCollections(pkg *buildPackage) ([]buildCollection, map[*buildFile][]buildProblem) {
	used := make(map[string]bool)
	for _, file := range pkg.files {
		ast.Inspect(file.ast, func(n ast.Node) bool {
			if ident, ok := n.(*ast.Ident); ok {
				used[ident.Name] = true
			}
			return true
		})
	}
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
			if _, ok := decl.Specs[0].(*ast.TypeSpec); !ok {
				problems[file] = append(problems[file], buildProblem{line, "NYI: collection declaration is not attached to a type specification"})
				continue
			}
			for _, declaration := range annotation.value.Collections {
				variable := ""
				for i := 0; ; i++ {
					variable = fmt.Sprintf("__metaCollection%d", i)
					if !used[variable] && pkg.pkg.Scope().Lookup(variable) == nil {
						used[variable] = true
						break
					}
				}
				var elementType types.Type
				evaluated, err := types.Eval(pkg.fset, pkg.pkg, annotation.comment.Pos(), declaration.Type)
				if err == nil && evaluated.IsType() {
					elementType = evaluated.Type
				}
				collections = append(collections, buildCollection{
					name:        declaration.Name,
					typeSrc:     declaration.Type,
					variable:    variable,
					elementType: elementType,
					file:        file,
					line:        line,
				})
			}
		}
	}
	return collections, problems
}

func buildCollectionStateProbe(pkg *buildPackage, file *buildFile, state state, pos token.Pos) (string, error) {
	var match *buildCollection
	for i := range pkg.collections {
		if pkg.collections[i].name != state.Collection {
			continue
		}
		if match != nil {
			return "", fmt.Errorf("NYI: collection %q resolves to multiple declarations", state.Collection)
		}
		match = &pkg.collections[i]
	}
	if match == nil {
		return "", fmt.Errorf("NYI: no abstract collection named %q", state.Collection)
	}
	if match.elementType == nil {
		return "", fmt.Errorf("NYI: cannot resolve element type %q for collection %q", match.typeSrc, state.Collection)
	}
	expression, err := parser.ParseExpr(state.Operand)
	if err != nil {
		return "", fmt.Errorf("NYI: cannot parse state operand %q: %w", state.Operand, err)
	}
	operandType, err := buildStateOperandType(pkg, file, expression, pos)
	if err != nil {
		return "", fmt.Errorf("state operand %q: %w", state.Operand, err)
	}
	operand := state.Operand
	if types.AssignableTo(operandType, match.elementType) {
		return "append(" + match.variable + ", " + operand + ")", nil
	}
	switch types.Unalias(operandType).Underlying().(type) {
	case *types.Slice:
		return "append(" + match.variable + ", " + operand + "...)", nil
	case *types.Array:
		return "append(" + match.variable + ", (" + operand + ")[:]...)", nil
	default:
		return "append(" + match.variable + ", " + operand + ")", nil
	}
}

func buildStateOperandType(pkg *buildPackage, file *buildFile, expression ast.Expr, pos token.Pos) (types.Type, error) {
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

func (collection buildCollection) declaration() string {
	return "var " + collection.variable + " []" + collection.typeSrc + "\n"
}
