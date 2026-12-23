package main

import (
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/format"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type buildProblem struct {
	line    int
	message string
}

type buildInsertion struct {
	line int
	text string
}

type buildConstructorInsertion struct {
	atLine    int
	insertion buildInsertion
}

func expandBuildFile(pkg *buildPackage, file *buildFile) ([]byte, []int, []bool, int, int, int, int, int, []buildProblem) {
	edits := make(map[int][]buildInsertion)
	var problems []buildProblem
	checked, unchecked, roleProbes, stateProbes := 0, 0, 0, 0
	used := make(map[string]bool)
	ast.Inspect(file.ast, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			used[id.Name] = true
		}
		return true
	})
	nextName := func() string {
		for i := 0; ; i++ {
			name := fmt.Sprintf("__metaProjection%d", i)
			if !used[name] && pkg.pkg.Scope().Lookup(name) == nil && !strings.Contains(string(file.source), name) {
				used[name] = true
				return name
			}
		}
	}
	source := injectBuildCollectionFields(pkg.fset, file, stripBuildComments(pkg.fset, file), pkg.collections, pkg.collectionUses)
	lines := strings.SplitAfter(string(source), "\n")
	constructorInsertions, constructorCount, constructorProblems := buildConstructorProbes(pkg, file, lines)
	for _, insertion := range constructorInsertions {
		edits[insertion.atLine] = append(edits[insertion.atLine], insertion.insertion)
	}
	problems = append(problems, constructorProblems...)
	problems = append(problems, pkg.roleProblems[file]...)
	problems = append(problems, pkg.collectionProblems[file]...)
	var collectionHelperImports, collectionHelperDecls []string
	collectionHelperLine := 0
	for _, roles := range pkg.roleSets {
		if roles.file != file {
			continue
		}
		insertLine, err := packageDeclarationInsertionPoint(pkg, file, lines)
		if err != nil {
			problems = append(problems, buildProblem{roles.line, err.Error()})
			continue
		}
		edits[insertLine] = append(edits[insertLine], buildInsertion{roles.line, roles.declaration()})
	}
	for _, annotation := range file.annotations {
		a := annotation.value
		target := nextBuildTarget(file.ast, annotation.comment.End())
		detailIndex := 0
		roleLineIndex := 0
		for _, condition := range a.Invariants {
			if condition.Transition != nil {
				if roleLineIndex >= len(annotation.roleLines) {
					problems = append(problems, buildProblem{pkg.fset.PositionFor(annotation.comment.Pos(), false).Line, "internal error: missing role transition location"})
					continue
				}
				line := annotation.roleLines[roleLineIndex]
				roleLineIndex++
				insertLine, pos, err := roleTransitionInsertionPoint(pkg, file, target, *condition.Transition, lines)
				if err != nil {
					problems = append(problems, buildProblem{line, err.Error()})
					continue
				}
				probe, err := buildRoleTransitionProbe(pkg, file, *condition.Transition, pos)
				if err != nil {
					problems = append(problems, buildProblem{line, err.Error()})
					continue
				}
				text := "if false {\n" + probe + "\n}\n"
				edits[insertLine] = append(edits[insertLine], buildInsertion{line, text})
				roleProbes++
				continue
			}
			if detailIndex >= len(annotation.lines) {
				problems = append(problems, buildProblem{pkg.fset.PositionFor(annotation.comment.Pos(), false).Line, "internal error: missing condition location"})
				continue
			}
			line := annotation.lines[detailIndex]
			detailIndex++
			insertLine, pos, reason := buildInsertionPoint(pkg, file, annotation.comment, target, condition.Role, a.Labels, lines)
			if reason != "" {
				problems = append(problems, buildProblem{line, "NYI: " + reason})
				continue
			}
			expr, helpers, operationHelpers, err := buildExpression(pkg, file, condition.Expression, pos, nextName)
			if err != nil {
				problems = append(problems, buildProblem{line, err.Error()})
				continue
			}
			if parsed, err := parser.ParseExpr(expr); err == nil {
				if _, ok := ast.Unparen(parsed).(*ast.FuncLit); ok {
					expr = "(" + expr + ")()"
				}
			}
			for _, helper := range operationHelpers {
				if helper.file != file {
					problems = append(problems, buildProblem{line, "NYI: collection operation helper is declared in another source file"})
					continue
				}
				insertLine, err := packageDeclarationInsertionPoint(pkg, file, lines)
				if err != nil {
					problems = append(problems, buildProblem{line, err.Error()})
					continue
				}
				collectionHelperLine = insertLine
				collectionHelperImports = append(collectionHelperImports, helper.imports...)
				collectionHelperDecls = append(collectionHelperDecls, helper.declaration)
			}
			text := "if false {\n"
			for _, helper := range helpers {
				text += helper + "\n"
			}
			text += "if !(" + expr + ") {}\n}\n"
			edits[insertLine] = append(edits[insertLine], buildInsertion{line, text})
			checked++
		}
		for i, state := range a.States {
			if i >= len(annotation.stateLines) {
				problems = append(problems, buildProblem{pkg.fset.PositionFor(annotation.comment.Pos(), false).Line, "internal error: missing collection state location"})
				continue
			}
			line := annotation.stateLines[i]
			placement := "post-condition"
			if _, ok := target.(*ast.ReturnStmt); ok {
				placement = "pre-condition"
			}
			insertLine, pos, reason := buildInsertionPoint(pkg, file, annotation.comment, target, placement, a.Labels, lines)
			if reason != "" {
				problems = append(problems, buildProblem{line, "NYI: " + reason})
				continue
			}
			probe, err := buildCollectionStateProbe(pkg, file, state, pos)
			if err != nil {
				problems = append(problems, buildProblem{line, err.Error()})
				continue
			}
			text := "if false {\n" + probe + "\n}\n"
			edits[insertLine] = append(edits[insertLine], buildInsertion{line, text})
			stateProbes++
		}
	}
	if collectionHelperLine != 0 {
		if len(collectionHelperImports) != 0 {
			imports := "import (\n"
			for _, item := range collectionHelperImports {
				imports += item + "\n"
			}
			imports += ")\n"
			edits[collectionHelperLine] = append([]buildInsertion{{text: imports}}, edits[collectionHelperLine]...)
		}
		edits[collectionHelperLine] = append(edits[collectionHelperLine], buildInsertion{text: strings.Join(collectionHelperDecls, "\n") + "\n"})
	}
	var out strings.Builder
	var mapping []int
	var inserted []bool
	for i, line := range lines {
		for _, edit := range edits[i+1] {
			out.WriteString(edit.text)
			for range strings.Count(edit.text, "\n") {
				mapping = append(mapping, edit.line)
				inserted = append(inserted, true)
			}
		}
		if line != "" {
			out.WriteString(line)
			mapping = append(mapping, i+1)
			inserted = append(inserted, false)
		}
	}
	return []byte(out.String()), mapping, inserted, checked, unchecked, constructorCount, roleProbes, stateProbes, problems
}

func buildConstructorProbes(pkg *buildPackage, file *buildFile, lines []string) ([]buildConstructorInsertion, int, []buildProblem) {
	parents := astParents(file.ast)
	var insertions []buildConstructorInsertion
	var problems []buildProblem
	count := 0
	for _, constructor := range pkg.constructors {
		boundObject, boundTypeArgs, ok := resolveConstructorBinding(pkg, constructor)
		if !ok {
			continue
		}
		ast.Inspect(file.ast, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !matchesConstructorCall(pkg.typesInfo, call, boundObject, boundTypeArgs, constructor.pos, pkg) {
				return true
			}
			insertLine, insertion, err := constructorInsertion(pkg, call, parents, constructor.name, lines)
			if err != nil {
				problems = append(problems, buildProblem{pkg.fset.PositionFor(call.Pos(), false).Line, err.Error()})
				return true
			}
			insertion.line = pkg.fset.PositionFor(call.Pos(), false).Line
			insertions = append(insertions, buildConstructorInsertion{insertLine, insertion})
			count++
			return true
		})
	}
	return insertions, count, problems
}

func astParents(root ast.Node) map[ast.Node]ast.Node {
	parents := make(map[ast.Node]ast.Node)
	var stack []ast.Node
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return false
		}
		if len(stack) != 0 {
			parents[n] = stack[len(stack)-1]
		}
		stack = append(stack, n)
		return true
	})
	return parents
}

func resolveConstructorBinding(pkg *buildPackage, constructor buildConstructor) (*types.Func, []ast.Expr, bool) {
	expr, err := parser.ParseExpr(constructor.binding)
	if err != nil {
		return nil, nil, false
	}
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return nil, nil, false
	}
	base, typeArgs := genericCallee(call.Fun)
	var object types.Object
	switch callee := base.(type) {
	case *ast.Ident:
		object = pkg.pkg.Scope().Lookup(callee.Name)
	case *ast.SelectorExpr:
		alias, ok := callee.X.(*ast.Ident)
		if !ok {
			return nil, nil, false
		}
		imported := importedPackage(pkg, constructor.file, alias.Name)
		if imported == nil {
			return nil, nil, false
		}
		object = imported.Scope().Lookup(callee.Sel.Name)
	default:
		return nil, nil, false
	}
	function, ok := object.(*types.Func)
	if !ok {
		return nil, nil, false
	}
	return function, typeArgs, true
}

func importedPackage(pkg *buildPackage, file *buildFile, alias string) *types.Package {
	for _, spec := range file.ast.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		for _, imported := range pkg.pkg.Imports() {
			if imported.Path() != importPath {
				continue
			}
			if spec.Name != nil && spec.Name.Name == alias || spec.Name == nil && imported.Name() == alias {
				return imported
			}
		}
	}
	return nil
}

func genericCallee(expr ast.Expr) (ast.Expr, []ast.Expr) {
	switch expr := expr.(type) {
	case *ast.IndexExpr:
		return expr.X, []ast.Expr{expr.Index}
	case *ast.IndexListExpr:
		return expr.X, expr.Indices
	case *ast.ParenExpr:
		return genericCallee(expr.X)
	default:
		return expr, nil
	}
}

func matchesConstructorCall(info *types.Info, call *ast.CallExpr, bound *types.Func, boundTypeArgs []ast.Expr, pos token.Pos, pkg *buildPackage) bool {
	base, _ := genericCallee(call.Fun)
	var actual *types.Func
	switch callee := base.(type) {
	case *ast.Ident:
		actual, _ = info.Uses[callee].(*types.Func)
	case *ast.SelectorExpr:
		actual, _ = info.Uses[callee.Sel].(*types.Func)
	}
	if actual == nil || actual.Name() != bound.Name() || actual.Pkg() == nil || bound.Pkg() == nil || actual.Pkg().Path() != bound.Pkg().Path() {
		return false
	}
	if len(boundTypeArgs) == 0 {
		return true
	}
	var ident *ast.Ident
	switch callee := base.(type) {
	case *ast.Ident:
		ident = callee
	case *ast.SelectorExpr:
		ident = callee.Sel
	}
	instance, ok := info.Instances[ident]
	if !ok || instance.TypeArgs.Len() != len(boundTypeArgs) {
		return false
	}
	for i, arg := range boundTypeArgs {
		text, err := formatExpression(pkg.fset, arg)
		if err != nil {
			return false
		}
		evaluated, err := types.Eval(pkg.fset, pkg.pkg, pos, text)
		if err != nil || !evaluated.IsType() || !types.Identical(evaluated.Type, instance.TypeArgs.At(i)) {
			return false
		}
	}
	return true
}

func formatExpression(fset *token.FileSet, expr ast.Expr) (string, error) {
	var out strings.Builder
	if err := format.Node(&out, fset, expr); err != nil {
		return "", err
	}
	return out.String(), nil
}

func constructorInsertion(pkg *buildPackage, call *ast.CallExpr, parents map[ast.Node]ast.Node, constructorName string, lines []string) (int, buildInsertion, error) {
	var statement ast.Stmt
	for parent := parents[call]; parent != nil; parent = parents[parent] {
		if candidate, ok := parent.(ast.Stmt); ok {
			statement = candidate
			break
		}
	}
	switch statement.(type) {
	case *ast.AssignStmt, *ast.DeclStmt, *ast.ExprStmt, *ast.ReturnStmt:
	default:
		return 0, buildInsertion{}, fmt.Errorf("NYI: modeled constructor call is not in a supported simple statement")
	}
	end := pkg.fset.PositionFor(statement.End(), false)
	if end.Line > len(lines) || end.Column < 1 || end.Column-1 > len(lines[end.Line-1]) ||
		!onlyBuildComments(lines[end.Line-1][end.Column-1:]) {
		return 0, buildInsertion{}, fmt.Errorf("NYI: modeled constructor statement does not end on its own line")
	}
	var args []string
	for _, arg := range call.Args {
		text, err := formatExpression(pkg.fset, arg)
		if err != nil {
			return 0, buildInsertion{}, fmt.Errorf("formatting modeled constructor argument: %w", err)
		}
		args = append(args, text)
	}
	ellipsis := ""
	if call.Ellipsis.IsValid() {
		ellipsis = "..."
	}
	text := "if false {\n" + constructorName + "(" + strings.Join(args, ", ") + ellipsis + ")\n}\n"
	return end.Line + 1, buildInsertion{text: text}, nil
}

func stripBuildComments(fset *token.FileSet, file *buildFile) []byte {
	source := append([]byte(nil), file.source...)
	for _, group := range file.ast.Comments {
		for _, comment := range group.List {
			if looksLikeAnnotation(comment.Text) || strings.HasPrefix(comment.Text, "//go:") || constraint.IsPlusBuild(comment.Text) {
				continue
			}
			start := fset.PositionFor(comment.Pos(), false).Offset
			end := start + 2
			if source[start+1] == '/' {
				for end < len(source) && source[end] != '\n' {
					end++
				}
			} else {
				for end+1 < len(source) && (source[end] != '*' || source[end+1] != '/') {
					end++
				}
				end += 2
			}
			for i := start; i < end; i++ {
				if source[i] != '\n' && source[i] != '\r' {
					source[i] = ' '
				}
			}
		}
	}
	return source
}

func buildInsertionPoint(pkg *buildPackage, file *buildFile, comment *ast.Comment, target ast.Node, role string, labels []string, lines []string) (int, token.Pos, string) {
	if target == nil {
		return 0, token.NoPos, "annotation has no following declaration or statement"
	}
	startOffset := pkg.fset.PositionFor(comment.End(), false).Offset
	endOffset := pkg.fset.PositionFor(target.Pos(), false).Offset
	var scan scanner.Scanner
	f := token.NewFileSet().AddFile("", -1, endOffset-startOffset)
	scan.Init(f, file.source[startOffset:endOffset], nil, 0)
	if _, tok, _ := scan.Scan(); tok != token.EOF {
		return 0, token.NoPos, "annotation is not immediately followed by a supported target"
	}
	for _, label := range labels {
		if label == "loophead" {
			switch target.(type) {
			case *ast.ForStmt, *ast.RangeStmt:
				start := pkg.fset.PositionFor(target.Pos(), false)
				if start.Line > len(lines) || strings.TrimSpace(lines[start.Line-1][:start.Column-1]) != "" {
					return 0, token.NoPos, "loop does not start on its own line"
				}
				return start.Line, target.Pos(), ""
			default:
				return 0, token.NoPos, "loop-head annotation is not attached to a loop"
			}
		}
	}
	switch node := target.(type) {
	case *ast.FuncDecl:
		if node.Body == nil {
			return 0, token.NoPos, "function without a body"
		}
		body := pkg.fset.PositionFor(node.Body.Lbrace, false)
		if body.Line > len(lines) || strings.TrimSpace(lines[body.Line-1][body.Column:]) != "" {
			return 0, token.NoPos, "function body starts on the declaration line"
		}
		return body.Line + 1, node.Body.Lbrace + 1, ""
	case ast.Stmt:
		start := pkg.fset.PositionFor(node.Pos(), false)
		end := pkg.fset.PositionFor(node.End(), false)
		if role == "pre-condition" {
			if start.Line > len(lines) || strings.TrimSpace(lines[start.Line-1][:start.Column-1]) != "" {
				return 0, token.NoPos, "statement does not start on its own line"
			}
			return start.Line, node.Pos(), ""
		}
		switch node := node.(type) {
		case *ast.AssignStmt, *ast.DeclStmt, *ast.IncDecStmt, *ast.SendStmt, *ast.GoStmt, *ast.DeferStmt:
		case *ast.ExprStmt:
			if call, ok := node.X.(*ast.CallExpr); ok {
				if name, ok := call.Fun.(*ast.Ident); ok && name.Name == "panic" {
					return 0, token.NoPos, "postcondition after a potentially terminating statement"
				}
			}
		default:
			return 0, token.NoPos, "postcondition after a compound or terminating statement"
		}
		if end.Line > len(lines) || !onlyBuildComments(lines[end.Line-1][end.Column-1:]) {
			return 0, token.NoPos, "statement does not end on its own line"
		}
		return end.Line + 1, node.End() + 1, ""
	default:
		return 0, token.NoPos, "annotation is not attached to a supported function or statement"
	}
}

func onlyBuildComments(text string) bool {
	var scan scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(text))
	valid := true
	scan.Init(file, []byte(text), func(token.Position, string) { valid = false }, 0)
	_, tok, _ := scan.Scan()
	return valid && tok == token.EOF
}

type projectionReplacement struct {
	start, end int
	name       string
	receiver   string
	model      string
}

func buildExpression(pkg *buildPackage, sourceFile *buildFile, expression string, pos token.Pos, nextName func() string) (string, []string, []buildCollectionOperationHelper, error) {
	rewritten := []byte(expression)
	markers := make(map[int]bool)
	var scan scanner.Scanner
	tokenFile := token.NewFileSet().AddFile("", -1, len(expression))
	scan.Init(tokenFile, []byte(expression), nil, 0)
	for {
		p, tok, _ := scan.Scan()
		if tok == token.EOF {
			break
		}
		offset := tokenFile.Offset(p)
		if tok == token.PERIOD && strings.HasPrefix(expression[offset:], ".{model}") {
			copy(rewritten[offset:offset+8], ".__meta_")
			markers[offset] = true
		}
	}
	parsed, err := parser.ParseExpr(string(rewritten))
	if err != nil {
		return "", nil, nil, fmt.Errorf("NYI: condition is not a Go expression: %v", err)
	}
	var replacements []projectionReplacement
	var problem error
	ast.Inspect(parsed, func(n ast.Node) bool {
		selector, ok := n.(*ast.SelectorExpr)
		if !ok || !markers[int(selector.Sel.Pos())-2] {
			return true
		}
		if problem != nil {
			return false
		}
		if !simpleProjectionReceiver(selector.X) {
			problem = fmt.Errorf("NYI: projection receiver is not a simple variable or field selector")
			return false
		}
		start, end := int(selector.Pos())-1, int(selector.End())-1
		receiverEnd := int(selector.X.End()) - 1
		receiver := string(rewritten[start:receiverEnd])
		typ, err := types.Eval(pkg.fset, pkg.pkg, pos, receiver)
		if err != nil {
			problem = fmt.Errorf("projection receiver %q: %v", receiver, err)
			return false
		}
		model, err := projectionModel(pkg, typ.Type, pos)
		if err != nil {
			problem = err
			return false
		}
		replacements = append(replacements, projectionReplacement{start, end, nextName(), receiver, model})
		return false
	})
	if problem != nil {
		return "", nil, nil, problem
	}
	if len(replacements) != len(markers) {
		return "", nil, nil, fmt.Errorf("NYI: nested or unsupported model projection")
	}
	sort.Slice(replacements, func(i, j int) bool { return replacements[i].start < replacements[j].start })
	var out strings.Builder
	var helpers []string
	last := 0
	for _, replacement := range replacements {
		out.Write(rewritten[last:replacement.start])
		out.WriteString(replacement.name)
		helpers = append(helpers, "_ = "+replacement.receiver, "var "+replacement.name+" "+replacement.model)
		last = replacement.end
	}
	out.Write(rewritten[last:])
	lowered, operationHelpers, err := lowerBuildCollectionOperations(pkg, sourceFile, out.String(), pos)
	if err != nil {
		return "", nil, nil, err
	}
	return lowered, helpers, operationHelpers, nil
}

func simpleProjectionReceiver(expr ast.Expr) bool {
	switch expr := expr.(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		return simpleProjectionReceiver(expr.X)
	default:
		return false
	}
}

func projectionModel(pkg *buildPackage, receiver types.Type, pos token.Pos) (string, error) {
	depth := 0
	for {
		receiver = types.Unalias(receiver)
		pointer, ok := receiver.(*types.Pointer)
		if !ok {
			break
		}
		depth++
		receiver = pointer.Elem()
	}
	var matches []buildModel
	var unresolved []string
	for _, model := range pkg.models {
		binding, err := types.Eval(pkg.fset, pkg.pkg, model.pos, model.binding)
		if err != nil || !binding.IsType() {
			unresolved = append(unresolved, model.binding)
			continue
		}
		if types.Identical(receiver, types.Unalias(binding.Type)) {
			matches = append(matches, model)
		}
	}
	if len(matches) == 0 {
		if len(unresolved) != 0 {
			return "", fmt.Errorf("NYI: no model found for %s; could not resolve bindings: %s", receiver, strings.Join(unresolved, ", "))
		}
		return "", fmt.Errorf("NYI: no data model for %s", receiver)
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("NYI: multiple data models for %s", receiver)
	}
	model := matches[0]
	visible, err := types.Eval(pkg.fset, pkg.pkg, pos, model.name)
	if err != nil || !visible.IsType() || !types.Identical(visible.Type, model.model) {
		return "", fmt.Errorf("NYI: model type %s is shadowed or unavailable", model.name)
	}
	return strings.Repeat("*", depth) + model.name, nil
}

func writeBuildDiagnostics(out io.Writer, text string, files []generatedFile) {
	paths := make(map[string]generatedFile)
	cwd, cwdErr := os.Getwd()
	if cwdErr != nil {
		fmt.Fprintf(out, "meta build: cannot map relative diagnostic paths: %v\n", cwdErr)
	}
	for _, file := range files {
		for _, path := range []string{file.path, file.original} {
			paths[path] = file
			if cwdErr == nil {
				if relative, err := filepath.Rel(cwd, path); err == nil {
					paths[relative] = file
					if !strings.HasPrefix(relative, ".") {
						paths["."+string(filepath.Separator)+relative] = file
					}
				} else {
					fmt.Fprintf(out, "meta build: cannot map relative path %s: %v\n", path, err)
				}
			}
		}
	}
	alternatives := make([]string, 0, len(paths))
	for path := range paths {
		alternatives = append(alternatives, path)
	}
	sort.Slice(alternatives, func(i, j int) bool { return len(alternatives[i]) > len(alternatives[j]) })
	for i := range alternatives {
		alternatives[i] = regexp.QuoteMeta(alternatives[i])
	}
	if len(alternatives) == 0 {
		fmt.Fprint(out, text)
		return
	}
	locationPattern := regexp.MustCompile(`(` + strings.Join(alternatives, "|") + `):([0-9]+)(?::([0-9]+))?`)
	for _, line := range strings.SplitAfter(text, "\n") {
		mapped := locationPattern.ReplaceAllStringFunc(line, func(location string) string {
			m := locationPattern.FindStringSubmatch(location)
			file := paths[m[1]]
			number, err := strconv.Atoi(m[2])
			if err != nil || number < 1 || number > len(file.lines) {
				return location + " [unmapped generated location]"
			}
			result := fmt.Sprintf("%s:%d", file.original, file.lines[number-1])
			if !file.inserted[number-1] && m[3] != "" {
				result += ":" + m[3]
			}
			return result
		})
		fmt.Fprint(out, mapped)
	}
}
