package main

import (
	"fmt"
	"go/ast"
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

func expandBuildFile(pkg *buildPackage, file *buildFile) ([]byte, []int, []bool, int, int, []buildProblem) {
	edits := make(map[int][]buildInsertion)
	var problems []buildProblem
	checked, unchecked := 0, 0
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
	lines := strings.SplitAfter(string(file.source), "\n")
	for _, annotation := range file.annotations {
		a := annotation.value
		unchecked += 1 + len(a.States) + len(a.Bindings)
		target := nextBuildTarget(file.ast, annotation.comment.End())
		detailIndex := 0
		for _, condition := range a.Invariants {
			if condition.Transition != nil {
				unchecked++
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
			expr, helpers, err := buildExpression(pkg, condition.Expression, pos, nextName)
			if err != nil {
				problems = append(problems, buildProblem{line, err.Error()})
				continue
			}
			text := "if false {\n"
			for _, helper := range helpers {
				text += helper + "\n"
			}
			text += "if !(" + expr + ") {}\n}\n"
			edits[insertLine] = append(edits[insertLine], buildInsertion{line, text})
			checked++
		}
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
	return []byte(out.String()), mapping, inserted, checked, unchecked, problems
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
		if end.Line > len(lines) || strings.TrimSpace(lines[end.Line-1][end.Column-1:]) != "" {
			return 0, token.NoPos, "statement does not end on its own line"
		}
		return end.Line + 1, node.End() + 1, ""
	default:
		return 0, token.NoPos, "annotation is not attached to a supported function or statement"
	}
}

type projectionReplacement struct {
	start, end int
	name       string
	receiver   string
	model      string
}

func buildExpression(pkg *buildPackage, expression string, pos token.Pos, nextName func() string) (string, []string, error) {
	rewritten := []byte(expression)
	markers := make(map[int]bool)
	var scan scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(expression))
	scan.Init(file, []byte(expression), nil, 0)
	for {
		p, tok, _ := scan.Scan()
		if tok == token.EOF {
			break
		}
		offset := file.Offset(p)
		if tok == token.PERIOD && strings.HasPrefix(expression[offset:], ".{model}") {
			copy(rewritten[offset:offset+8], ".__meta_")
			markers[offset] = true
		}
	}
	parsed, err := parser.ParseExpr(string(rewritten))
	if err != nil {
		return "", nil, fmt.Errorf("NYI: condition is not a Go expression: %v", err)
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
		return "", nil, problem
	}
	if len(replacements) != len(markers) {
		return "", nil, fmt.Errorf("NYI: nested or unsupported model projection")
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
	return out.String(), helpers, nil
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
