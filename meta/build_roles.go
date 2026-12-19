package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

type buildRoleSet struct {
	reference  bool
	keyType    types.Type
	keyTypeSrc string
	enumName   string
	mapName    string
	names      []string
	file       *buildFile
	line       int
}

func collectBuildRoleSets(pkg *buildPackage) ([]buildRoleSet, map[*buildFile][]buildProblem) {
	used := make(map[string]bool)
	for _, file := range pkg.files {
		ast.Inspect(file.ast, func(n ast.Node) bool {
			if ident, ok := n.(*ast.Ident); ok {
				used[ident.Name] = true
			}
			return true
		})
	}
	var sets []buildRoleSet
	problems := make(map[*buildFile][]buildProblem)
	for _, file := range pkg.files {
		for _, annotation := range file.annotations {
			roles := annotation.value.Roles
			if roles == nil {
				continue
			}
			line := pkg.fset.PositionFor(annotation.comment.Pos(), false).Line
			var keyType types.Type
			var keyTypeSrc string
			reference := roles.ReferenceType != ""
			if reference {
				value, err := types.Eval(pkg.fset, pkg.pkg, annotation.comment.Pos(), roles.ReferenceType)
				if err != nil || !value.IsType() {
					problems[file] = append(problems[file], buildProblem{line, fmt.Sprintf("NYI: cannot resolve reference role type %q", roles.ReferenceType)})
					continue
				}
				keyType = types.NewPointer(value.Type)
				keyTypeSrc = "*" + roles.ReferenceType
			} else {
				target := nextBuildTarget(file.ast, annotation.comment.End())
				decl, ok := target.(*ast.GenDecl)
				if !ok || decl.Tok != token.TYPE || len(decl.Specs) != 1 {
					problems[file] = append(problems[file], buildProblem{line, "NYI: type-style role declaration is not attached to one type declaration"})
					continue
				}
				spec, ok := decl.Specs[0].(*ast.TypeSpec)
				if !ok || pkg.typesInfo.Defs[spec.Name] == nil {
					problems[file] = append(problems[file], buildProblem{line, "NYI: cannot resolve type-style role declaration"})
					continue
				}
				if spec.TypeParams != nil && spec.TypeParams.NumFields() != 0 {
					problems[file] = append(problems[file], buildProblem{line, "NYI: role declaration on a generic type"})
					continue
				}
				keyType = pkg.typesInfo.Defs[spec.Name].Type()
				keyTypeSrc = spec.Name.Name
				if _, ok := types.Unalias(keyType).Underlying().(*types.Interface); !ok {
					keyType = types.NewPointer(keyType)
					keyTypeSrc = "*" + keyTypeSrc
				}
			}
			prefix := "__metaTypeRoleSet"
			if reference {
				prefix = "__metaReferenceRoleSet"
			}
			var enumName, mapName string
			for i := 0; ; i++ {
				enumName = fmt.Sprintf("%s%d", prefix, i)
				mapName = enumName + "Map"
				if !used[enumName] && !used[mapName] {
					break
				}
			}
			used[enumName], used[mapName] = true, true
			names := []string{"undefined", "zombie"}
			seen := map[string]bool{"undefined": true, "zombie": true}
			for _, name := range roles.Names {
				if !seen[name] {
					seen[name] = true
					names = append(names, name)
				}
			}
			for _, name := range names {
				used[enumName+"_"+name] = true
			}
			sets = append(sets, buildRoleSet{
				reference:  reference,
				keyType:    keyType,
				keyTypeSrc: keyTypeSrc,
				enumName:   enumName,
				mapName:    mapName,
				names:      names,
				file:       file,
				line:       line,
			})
		}
	}
	return sets, problems
}

func (roles buildRoleSet) constant(name string) string {
	return roles.enumName + "_" + name
}

func (roles buildRoleSet) declaration() string {
	var out strings.Builder
	fmt.Fprintf(&out, "type %s int\nconst (\n", roles.enumName)
	for _, name := range roles.names {
		fmt.Fprintf(&out, "%s_%s %s = iota\n", roles.enumName, name, roles.enumName)
	}
	fmt.Fprintf(&out, ")\nvar %s = map[%s]%s{}\n", roles.mapName, roles.keyTypeSrc, roles.enumName)
	return out.String()
}

func packageDeclarationInsertionPoint(pkg *buildPackage, file *buildFile, lines []string) (int, error) {
	end := file.ast.Name.End()
	for _, declaration := range file.ast.Decls {
		general, ok := declaration.(*ast.GenDecl)
		if !ok || general.Tok != token.IMPORT {
			continue
		}
		if general.End() > end {
			end = general.End()
		}
	}
	position := pkg.fset.PositionFor(end, false)
	if position.Line > len(lines) || position.Column < 1 || position.Column-1 > len(lines[position.Line-1]) ||
		strings.TrimSpace(lines[position.Line-1][position.Column-1:]) != "" {
		return 0, fmt.Errorf("NYI: package or import declaration does not end on its own line")
	}
	return position.Line + 1, nil
}

func buildRoleTransitionProbe(pkg *buildPackage, file *buildFile, transition roleTransition, pos token.Pos) (string, error) {
	expression, err := parser.ParseExpr(transition.Variable)
	if err != nil {
		return "", fmt.Errorf("role variable %q: %w", transition.Variable, err)
	}
	valueType, err := buildExpressionType(pkg, file, expression, pos)
	if err != nil {
		return "", err
	}
	keyType := valueType
	key := transition.Variable
	if transition.TypeCondition != "" {
		condition, err := types.Eval(pkg.fset, pkg.pkg, pos, transition.TypeCondition)
		if err != nil || !condition.IsType() {
			return "", fmt.Errorf("role transition type condition %q cannot be resolved", transition.TypeCondition)
		}
		keyType = condition.Type
		key = "(" + key + ").(" + transition.TypeCondition + ")"
	}
	var candidates []buildRoleSet
	for _, roles := range pkg.roleSets {
		if roles.reference != transition.Reference {
			continue
		}
		if types.AssignableTo(keyType, roles.keyType) || types.ConvertibleTo(keyType, roles.keyType) {
			candidates = append(candidates, roles)
		}
	}
	if len(candidates) != 1 {
		return "", fmt.Errorf("NYI: role transition variable %q matches %d role declarations", transition.Variable, len(candidates))
	}
	roles := candidates[0]
	if transition.TypeCondition != "" {
		key = "(" + transition.Variable + ").(" + transition.TypeCondition + ")"
	}
	if !types.Identical(keyType, roles.keyType) {
		key = roles.keyTypeSrc + "(" + key + ")"
	}
	roleConstant := roles.constant(transition.Role)
	if transition.Verb == "becomes" {
		return roles.mapName + "[" + key + "] = " + roleConstant, nil
	}
	return "_ = (" + roles.mapName + "[" + key + "] == " + roleConstant + ")", nil
}

func buildExpressionType(pkg *buildPackage, file *buildFile, expression ast.Expr, pos token.Pos) (types.Type, error) {
	switch expression := expression.(type) {
	case *ast.Ident:
		if scope := buildScopeAt(pkg, pos); scope != nil {
			_, object := scope.LookupParent(expression.Name, pos)
			if object != nil {
				return object.Type(), nil
			}
		}
		return nil, fmt.Errorf("role variable %q is not in scope", expression.Name)
	case *ast.SelectorExpr:
		if qualifier, ok := expression.X.(*ast.Ident); ok {
			for _, importSpec := range file.ast.Imports {
				importPath, err := strconv.Unquote(importSpec.Path.Value)
				if err != nil {
					continue
				}
				for _, imported := range pkg.pkg.Imports() {
					if imported.Path() != importPath {
						continue
					}
					alias := imported.Name()
					if importSpec.Name != nil {
						alias = importSpec.Name.Name
					}
					if qualifier.Name == alias {
						if object := imported.Scope().Lookup(expression.Sel.Name); object != nil {
							return object.Type(), nil
						}
					}
				}
			}
		}
		receiver, err := buildExpressionType(pkg, file, expression.X, pos)
		if err != nil {
			return nil, err
		}
		object, _, _ := types.LookupFieldOrMethod(receiver, true, pkg.pkg, expression.Sel.Name)
		if object == nil {
			return nil, fmt.Errorf("role variable selector %q does not resolve", expression.Sel.Name)
		}
		return object.Type(), nil
	case *ast.ParenExpr:
		return buildExpressionType(pkg, file, expression.X, pos)
	default:
		return nil, fmt.Errorf("NYI: unsupported role variable expression %T", expression)
	}
}

func buildScopeAt(pkg *buildPackage, pos token.Pos) *types.Scope {
	var best *types.Scope
	var bestWidth token.Pos
	for _, scope := range pkg.typesInfo.Scopes {
		if scope.Contains(pos) {
			width := scope.End() - scope.Pos()
			if best == nil || width < bestWidth {
				best, bestWidth = scope, width
			}
		}
	}
	return best
}

func roleTransitionInsertionPoint(pkg *buildPackage, file *buildFile, target ast.Node, transition roleTransition, lines []string) (int, token.Pos, error) {
	if target == nil {
		return 0, token.NoPos, fmt.Errorf("NYI: role annotation has no following Go target")
	}
	insertInBlock := func(block *ast.BlockStmt) (int, token.Pos, error) {
		start := pkg.fset.PositionFor(block.Lbrace, false)
		if start.Line > len(lines) || start.Column < 1 || start.Column-1 > len(lines[start.Line-1]) ||
			strings.TrimSpace(lines[start.Line-1][start.Column:]) != "" {
			return 0, token.NoPos, fmt.Errorf("NYI: role target block does not start on its own line")
		}
		return start.Line + 1, block.Lbrace + 1, nil
	}
	switch node := target.(type) {
	case *ast.FuncDecl:
		if node.Body == nil {
			return 0, token.NoPos, fmt.Errorf("NYI: role annotation targets a function without a body")
		}
		return insertInBlock(node.Body)
	case *ast.ForStmt:
		return insertInBlock(node.Body)
	case *ast.RangeStmt:
		return insertInBlock(node.Body)
	case *ast.IfStmt:
		if transitionVariableDeclaredIn(node.Init, transition.Variable) {
			return insertInBlock(node.Body)
		}
		end := pkg.fset.PositionFor(node.End(), false)
		if end.Line > len(lines) || end.Column < 1 || end.Column-1 > len(lines[end.Line-1]) ||
			strings.TrimSpace(lines[end.Line-1][end.Column-1:]) != "" {
			return 0, token.NoPos, fmt.Errorf("NYI: role target if statement does not end on its own line")
		}
		return end.Line + 1, node.End() + 1, nil
	case ast.Stmt:
		switch node.(type) {
		case *ast.AssignStmt, *ast.DeclStmt:
			end := pkg.fset.PositionFor(node.End(), false)
			if end.Line > len(lines) || end.Column < 1 || end.Column-1 > len(lines[end.Line-1]) ||
				strings.TrimSpace(lines[end.Line-1][end.Column-1:]) != "" {
				return 0, token.NoPos, fmt.Errorf("NYI: role target statement does not end on its own line")
			}
			return end.Line + 1, node.End() + 1, nil
		}
		start := pkg.fset.PositionFor(node.Pos(), false)
		if start.Line > len(lines) || strings.TrimSpace(lines[start.Line-1][:start.Column-1]) != "" {
			return 0, token.NoPos, fmt.Errorf("NYI: role target statement does not start on its own line")
		}
		return start.Line, node.Pos(), nil
	}
	return 0, token.NoPos, fmt.Errorf("NYI: unsupported role annotation target %T", target)
}

func transitionVariableDeclaredIn(statement ast.Stmt, variable string) bool {
	ident, ok := astVariableIdent(variable)
	if !ok {
		return false
	}
	declared := false
	switch statement := statement.(type) {
	case *ast.AssignStmt:
		for _, expression := range statement.Lhs {
			if id, ok := expression.(*ast.Ident); ok && id.Name == ident {
				declared = true
			}
		}
	case *ast.DeclStmt:
		if declaration, ok := statement.Decl.(*ast.GenDecl); ok {
			for _, spec := range declaration.Specs {
				if value, ok := spec.(*ast.ValueSpec); ok {
					for _, name := range value.Names {
						declared = declared || name.Name == ident
					}
				}
			}
		}
	}
	return declared
}

func astVariableIdent(expression string) (string, bool) {
	expr, err := parser.ParseExpr(expression)
	if err != nil {
		return "", false
	}
	ident, ok := expr.(*ast.Ident)
	if !ok {
		return "", false
	}
	return ident.Name, true
}
