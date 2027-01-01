package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"regexp"
	"strings"
	"unicode"
)

var (
	invariantPattern = regexp.MustCompile(`^(\(!\)|\(\?\))(pre-condition|post-condition)(?:\[([^\]]+)\])?: (.+)$`)
)

type annotationLineError struct {
	offset int
	err    error
}

func (e *annotationLineError) Error() string { return e.err.Error() }
func (e *annotationLineError) Unwrap() error { return e.err }

func annotationErrorAt(offset int, err error) error {
	return &annotationLineError{offset: offset, err: err}
}

func parseAnnotation(raw string) (annotation, error) {
	var a annotation
	if !strings.HasPrefix(raw, "/* @") || !strings.HasSuffix(raw, "*/") {
		return a, fmt.Errorf("invalid annotation comment")
	}
	text := strings.TrimSuffix(strings.TrimPrefix(raw, "/* "), "*/")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if i := strings.IndexByte(text, '\r'); i >= 0 {
		return a, annotationErrorAt(strings.Count(text[:i], "\n"), fmt.Errorf("invalid carriage return in annotation"))
	}
	switch {
	case strings.HasPrefix(text, "@=="):
		return parseRoleDeclaration(text)
	case strings.HasPrefix(text, "@={"), strings.HasPrefix(text, "@=["):
		return parseCollection(text)
	case strings.HasPrefix(text, "@= "):
		return parseAccess(text)
	case strings.HasPrefix(text, "@-"):
		return parseElement(text)
	case strings.HasPrefix(text, "@+"):
		return parseSummary(text)
	case strings.HasPrefix(text, "@^"):
		return parseGoal(text)
	default:
		return a, fmt.Errorf("unknown annotation form")
	}
}

func commentLines(text string) (string, []string, bool, error) {
	lines := strings.Split(text, "\n")
	if len(lines) == 1 {
		return lines[0], nil, false, nil
	}
	last := lines[len(lines)-1]
	if strings.Trim(last, " ") != "" {
		return lines[0], lines[1:], true, nil
	}
	return lines[0], lines[1 : len(lines)-1], true, nil
}

func decorated(line string) (string, error) {
	line = strings.TrimLeft(line, " ")
	if !strings.HasPrefix(line, "* ") {
		return "", fmt.Errorf("expected decorated comment line '* '")
	}
	return line[2:], nil
}

func parseRoleDeclaration(text string) (annotation, error) {
	a := annotation{Kind: "role-declaration"}
	if strings.Contains(text, "\n") || !strings.HasPrefix(text, "@== roles: ") || !strings.HasSuffix(text, " ") {
		return a, fmt.Errorf("invalid role declaration")
	}
	body := strings.TrimSuffix(strings.TrimPrefix(text, "@== roles: "), " ")
	roles := &roleDeclaration{}
	if strings.HasPrefix(body, "&") {
		pos := strings.LastIndex(body, " {")
		if pos < 0 || !validType(body[1:pos]) {
			return a, fmt.Errorf("invalid reference role type")
		}
		roles.ReferenceType = body[1:pos]
		body = body[pos+1:]
	}
	if !strings.HasPrefix(body, "{") || !strings.HasSuffix(body, "}") {
		return a, fmt.Errorf("invalid role declaration list")
	}
	var err error
	roles.Names, err = parseRoleNames(body[1:len(body)-1], true)
	if err != nil {
		return a, err
	}
	a.Roles = roles
	return a, nil
}

func parseRoleNames(text string, allowEmpty bool) ([]string, error) {
	if text == "" && allowEmpty {
		return []string{}, nil
	}
	names := strings.Split(text, ",")
	for i, name := range names {
		if i > 0 {
			name = strings.TrimPrefix(name, " ")
		}
		if !identifier(name) {
			return nil, fmt.Errorf("invalid role name %q", name)
		}
		names[i] = name
	}
	return names, nil
}

func parseAccess(text string) (annotation, error) {
	a := annotation{Kind: "access"}
	if strings.Contains(text, "\n") || !strings.HasPrefix(text, "@= ") || !strings.HasSuffix(text, " ") {
		return a, fmt.Errorf("invalid access annotation")
	}
	body := strings.TrimSuffix(strings.TrimPrefix(text, "@= "), " ")
	read, write, hasWrite := body, "", false
	depth := 0
	for i, r := range body {
		switch r {
		case '{':
			depth++
		case '}':
			depth--
		case ',':
			if depth == 0 {
				read, write, hasWrite = body[:i], body[i+1:], true
			}
		}
		if hasWrite {
			break
		}
	}
	readEffect, err := parseAccessEffect(read, "read")
	if err != nil {
		return a, err
	}
	access := &accessConstraints{Read: readEffect}
	if hasWrite {
		write = strings.TrimPrefix(write, " ")
		effect, err := parseAccessEffect(write, "write")
		if err != nil {
			return a, err
		}
		access.Write = &effect
	}
	a.Access = access
	return a, nil
}

func parseAccessEffect(text, name string) (accessEffect, error) {
	var effect accessEffect
	if text == name {
		return effect, nil
	}
	prefix := name + " {"
	if !strings.HasPrefix(text, prefix) || !strings.HasSuffix(text, "}") {
		return effect, fmt.Errorf("invalid %s access constraint", name)
	}
	var err error
	effect.Roles, err = parseRoleNames(text[len(prefix):len(text)-1], false)
	return effect, err
}

func parseCollection(text string) (annotation, error) {
	a := annotation{Kind: "collection"}
	head, lines, multiline, err := commentLines(text)
	if err != nil {
		return a, err
	}
	if !multiline {
		if !strings.HasSuffix(head, " ") {
			return a, fmt.Errorf("inline collection comment requires a space before */")
		}
		head = strings.TrimSuffix(head, " ")
	} else if len(lines) > 0 && strings.Trim(text[strings.LastIndex(text, "\n")+1:], " ") != "" {
		last := len(lines) - 1
		if !strings.HasSuffix(lines[last], " ") {
			return a, annotationErrorAt(last+1, fmt.Errorf("inline collection comment requires a space before */"))
		}
		lines[last] = strings.TrimSuffix(lines[last], " ")
	}
	entries := []string{head}
	for i, line := range lines {
		entry, err := decorated(line)
		if err != nil {
			return a, annotationErrorAt(i+1, err)
		}
		entries = append(entries, entry)
	}
	for i, entry := range entries {
		if len(entry) < 5 || (!strings.HasPrefix(entry, "@={") && !strings.HasPrefix(entry, "@=[")) {
			return a, annotationErrorAt(i, fmt.Errorf("invalid collection declaration"))
		}
		kind, closing := "set", byte('}')
		if entry[2] == '[' {
			kind, closing = "list", ']'
		}
		if entry[len(entry)-1] != closing {
			return a, annotationErrorAt(i, fmt.Errorf("collection declaration is missing its closing delimiter"))
		}
		name, typ, ok := strings.Cut(entry[3:len(entry)-1], " ")
		if !ok || !identifier(name) || !validType(typ) {
			return a, annotationErrorAt(i, fmt.Errorf("invalid collection name or Go type"))
		}
		a.Collections = append(a.Collections, collection{kind, name, typ})
	}
	return a, nil
}

func parseElement(text string) (annotation, error) {
	a := annotation{Kind: "element"}
	head, lines, _, err := commentLines(text)
	if err != nil {
		return a, err
	}
	a, err = parseElementContent(head, lines)
	if err == nil {
		return a, nil
	}
	if len(lines) == 0 && strings.HasSuffix(head, " ") {
		if trimmed, trimmedErr := parseElementContent(strings.TrimSuffix(head, " "), lines); trimmedErr == nil {
			return trimmed, nil
		}
	} else if len(lines) > 0 && strings.HasSuffix(lines[len(lines)-1], " ") {
		trimmedLines := append([]string(nil), lines...)
		trimmedLines[len(trimmedLines)-1] = strings.TrimSuffix(trimmedLines[len(trimmedLines)-1], " ")
		if trimmed, trimmedErr := parseElementContent(head, trimmedLines); trimmedErr == nil {
			return trimmed, nil
		}
	}
	return a, err
}

func parseElementContent(head string, lines []string) (annotation, error) {
	a := annotation{Kind: "element"}
	header := strings.TrimPrefix(head, "@-")
	tag, rest, hasColon := strings.Cut(header, ":")
	if !validElementTag(tag) {
		return a, fmt.Errorf("invalid element tag")
	}
	a.Tag = tag
	if !hasColon {
		if len(lines) != 0 {
			return a, fmt.Errorf("unexpected content after element tag")
		}
		return a, nil
	}
	if strings.HasPrefix(rest, " ") {
		rest = rest[1:]
	}
	if strings.HasPrefix(rest, "alias ") {
		a.Alias = strings.TrimPrefix(rest, "alias ")
		if !validGoFragment(a.Alias) {
			return a, fmt.Errorf("invalid alias Go syntax")
		}
	} else if rest != "" {
		for _, label := range strings.Split(rest, ", ") {
			switch label {
			case "predicate", "panic", "loophead", "call":
				a.Labels = append(a.Labels, label)
			default:
				return a, fmt.Errorf("invalid element label %q", label)
			}
		}
	}
	if err := parseDetails(&a, lines, false); err != nil {
		return a, err
	}
	return a, nil
}

func parseSummary(text string) (annotation, error) {
	a := annotation{Kind: "summary"}
	head, lines, multiline, err := commentLines(text)
	if err != nil {
		return a, err
	}
	if !multiline || len(lines) == 0 {
		head = strings.TrimSuffix(head, " ")
	}
	head = strings.TrimPrefix(head, "@+")
	tag, rest, ok := strings.Cut(head, ":")
	if !ok || !identifier(tag) {
		return a, fmt.Errorf("invalid summary tag")
	}
	a.Tag = tag
	rest = strings.TrimPrefix(rest, " ")
	switch rest {
	case "data-model", "constructor", "modification", "accessor":
		a.SummaryLabel = rest
	default:
		return a, fmt.Errorf("invalid summary label")
	}
	if err := parseDetails(&a, lines, true); err != nil {
		if len(lines) == 0 || !strings.HasSuffix(lines[len(lines)-1], " ") {
			return a, err
		}
		trimmed := append([]string(nil), lines...)
		trimmed[len(trimmed)-1] = strings.TrimSuffix(trimmed[len(trimmed)-1], " ")
		a.Bindings, a.Invariants = nil, nil
		if trimmedErr := parseDetails(&a, trimmed, true); trimmedErr != nil {
			return a, err
		}
	}
	return a, nil
}

func parseGoal(text string) (annotation, error) {
	a := annotation{Kind: "goal"}
	head, lines, multiline, err := commentLines(text)
	if err != nil || !strings.HasPrefix(head, "@^goal: ") {
		return a, fmt.Errorf("invalid goal annotation")
	}
	if !multiline {
		head = strings.TrimSuffix(head, " ")
	} else if len(lines) > 0 && strings.HasSuffix(lines[len(lines)-1], " ") {
		lines[len(lines)-1] = strings.TrimSuffix(lines[len(lines)-1], " ")
	}
	header := strings.TrimPrefix(head, "@^goal: ")
	goal, equivalence, hasEquivalence := strings.Cut(header, " <=> {")
	if !identifier(goal) {
		return a, fmt.Errorf("invalid goal tag")
	}
	a.Goal = goal
	if hasEquivalence {
		if !strings.HasSuffix(equivalence, "}") {
			return a, fmt.Errorf("unclosed equivalence set")
		}
		for _, item := range strings.Split(equivalence[:len(equivalence)-1], ",") {
			if strings.HasPrefix(item, " ") {
				item = item[1:]
			}
			if !identifier(item) {
				return a, fmt.Errorf("invalid equivalence-set tag")
			}
			a.Equivalence = append(a.Equivalence, item)
		}
	}
	for i, line := range lines {
		content, err := decorated(line)
		if err != nil || !strings.HasPrefix(content, "  ") {
			return a, annotationErrorAt(i+1, fmt.Errorf("invalid induction rule indentation"))
		}
		content = content[2:]
		if strings.TrimSpace(content) == "" {
			return a, annotationErrorAt(i+1, fmt.Errorf("empty induction rule"))
		}
		a.Scheme = append(a.Scheme, content)
	}
	return a, nil
}

func validIndex(s string, positive bool) bool {
	if s == "" || len(s) > 1 && s[0] == '0' || positive && s == "0" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func transitionReference(s string) (string, string, bool) {
	tag, index, ok := strings.Cut(s, ".")
	return tag, index, ok && identifier(tag) && validIndex(index, false)
}

func parseDetails(a *annotation, lines []string, summary bool) error {
	phase := 0
	invariantIndex := -1
	subgoalGroup := ""
	for i, line := range lines {
		content, err := decorated(line)
		if err != nil {
			return annotationErrorAt(i+1, err)
		}
		if !strings.HasPrefix(content, "  ") {
			return annotationErrorAt(i+1, fmt.Errorf("annotation detail requires two spaces after '* '"))
		}
		content = content[2:]
		if strings.HasPrefix(content, "   ") {
			if invariantIndex < 0 {
				return annotationErrorAt(i+1, fmt.Errorf("subgoal binding requires a preceding condition"))
			}
			binding, group, err := parseSubgoalBinding(content[3:])
			if err != nil {
				return annotationErrorAt(i+1, err)
			}
			if subgoalGroup != "" && (subgoalGroup != group || group == "base") {
				return annotationErrorAt(i+1, fmt.Errorf("invalid subgoal binding sequence"))
			}
			subgoalGroup = group
			a.Invariants[invariantIndex].SubgoalBindings = append(a.Invariants[invariantIndex].SubgoalBindings, binding)
			continue
		}
		invariantIndex = -1
		subgoalGroup = ""
		if strings.HasPrefix(content, "alias ") && !summary && a.Alias == "" && phase == 0 && len(a.Labels) > 0 {
			a.Alias = strings.TrimPrefix(content, "alias ")
			if !validGoFragment(a.Alias) {
				return annotationErrorAt(i+1, fmt.Errorf("invalid alias Go syntax"))
			}
			continue
		}
		if strings.HasPrefix(content, "(=)binding: ") && summary && phase == 0 {
			source := strings.TrimPrefix(content, "(=)binding: ")
			if source != "" && source != "initializer" && !validType(source) && !validCallable(source) {
				return annotationErrorAt(i+1, fmt.Errorf("invalid summary binding"))
			}
			a.Bindings = append(a.Bindings, source)
			continue
		}
		if strings.HasPrefix(content, "(=)role: ") {
			if phase == 2 {
				return annotationErrorAt(i+1, fmt.Errorf("role transitions must precede state annotations"))
			}
			transition, err := parseRoleTransition(strings.TrimPrefix(content, "(=)role: "))
			if err != nil {
				return annotationErrorAt(i+1, err)
			}
			transition.lineOffset = i + 1
			phase = 1
			a.Invariants = append(a.Invariants, invariant{Transition: &transition})
			continue
		}
		if strings.HasPrefix(content, "(?)") || strings.HasPrefix(content, "(!)") {
			if phase == 2 {
				return annotationErrorAt(i+1, fmt.Errorf("invariants must precede state annotations"))
			}
			phase = 1
			inv, err := parseInvariant(content)
			if err != nil {
				return annotationErrorAt(i+1, err)
			}
			a.Invariants = append(a.Invariants, inv)
			invariantIndex = len(a.Invariants) - 1
			continue
		}
		if strings.HasPrefix(content, "(+)") && !summary {
			phase = 2
			parsed, ok := parseState(content)
			if !ok {
				return annotationErrorAt(i+1, fmt.Errorf("invalid state annotation"))
			}
			a.States = append(a.States, parsed)
			continue
		}
		return annotationErrorAt(i+1, fmt.Errorf("invalid annotation detail %q", content))
	}
	return nil
}

func parseSubgoalBinding(text string) (subgoalBinding, string, error) {
	var binding subgoalBinding
	var group, predicates string
	switch {
	case strings.HasPrefix(text, "(+)attach "):
		binding.Kind, group = "attach", "attach"
		body := strings.TrimPrefix(text, "(+)attach ")
		goal, rest, hasPredicates := strings.Cut(body, " giving {")
		binding.Goal = goal
		if hasPredicates {
			predicates = rest
		}
		if !identifier(goal) || hasPredicates && !strings.HasSuffix(predicates, "}") {
			return binding, "", fmt.Errorf("invalid subgoal attach")
		}
		if !hasPredicates {
			return binding, group, nil
		}
	case strings.HasPrefix(text, "(-)taking {"):
		binding.Kind, group = "taking", "base"
		predicates = strings.TrimPrefix(text, "(-)taking {")
	case strings.HasPrefix(text, "(+)giving {"):
		binding.Kind, group = "giving", "conclusion"
		predicates = strings.TrimPrefix(text, "(+)giving {")
	case strings.HasPrefix(text, "(+)detach "):
		binding.Kind, group = "detach", "conclusion"
		goal, rest, ok := strings.Cut(strings.TrimPrefix(text, "(+)detach "), " taking {")
		if !ok || !identifier(goal) {
			return binding, "", fmt.Errorf("invalid subgoal detach")
		}
		binding.Goal, predicates = goal, rest
	default:
		return binding, "", fmt.Errorf("invalid subgoal binding")
	}
	if !strings.HasSuffix(predicates, "}") {
		return binding, "", fmt.Errorf("invalid subgoal predicate list")
	}
	for _, predicate := range strings.Split(strings.TrimSuffix(predicates, "}"), ", ") {
		for _, part := range strings.Split(predicate, ".") {
			if !identifier(part) {
				return binding, "", fmt.Errorf("invalid subgoal predicate %q", predicate)
			}
		}
		binding.Predicates = append(binding.Predicates, predicate)
	}
	return binding, group, nil
}

func parseState(text string) (state, bool) {
	const prefix = "(+)state"
	if !strings.HasPrefix(text, prefix) {
		return state{}, false
	}
	body := strings.TrimPrefix(text, prefix)
	var transition *stateTransition
	if strings.HasPrefix(body, "[") {
		end := strings.IndexByte(body, ']')
		if end < 0 {
			return state{}, false
		}
		goal, ref, ok := strings.Cut(body[1:end], ": ")
		ref, hasMode := strings.CutPrefix(ref, "(+)")
		tag, index, valid := transitionReference(ref)
		if !ok || !identifier(goal) || !hasMode || !valid {
			return state{}, false
		}
		transition = &stateTransition{Goal: goal, Tag: tag, Index: index}
		body = body[end+1:]
	}
	if !strings.HasPrefix(body, ": ") {
		return state{}, false
	}
	body = strings.TrimPrefix(body, ": ")
	for _, operator := range []string{"∪", "∩", `\`} {
		delimiter := " " + operator + " "
		for start := 0; start < len(body); {
			offset := strings.Index(body[start:], delimiter)
			if offset < 0 {
				break
			}
			offset += start
			selector, operand := body[:offset], body[offset+len(delimiter):]
			expr, err := parser.ParseExpr(selector)
			if err == nil && validGoExpression(selector) && validGoExpression(operand) {
				if _, ok := expr.(*ast.SelectorExpr); ok {
					return state{Collection: selector, Operator: operator, Operand: operand, Transition: transition}, true
				}
			}
			start = offset + len(delimiter)
		}
	}
	return state{}, false
}

func parseInvariant(text string) (invariant, error) {
	m := invariantPattern.FindStringSubmatch(text)
	if m == nil || !validGoFragment(m[4]) {
		return invariant{}, fmt.Errorf("invalid invariant syntax")
	}
	inv := invariant{Mode: m[1], Role: m[2], Expression: m[4]}
	if m[3] != "" {
		goal, atom, ok := strings.Cut(m[3], ": ")
		if !ok || !identifier(goal) || len(atom) < 4 {
			return invariant{}, fmt.Errorf("invalid induction atom")
		}
		mode := atom[:3]
		if mode != "(-)" && mode != "(+)" && mode != "(!)" && mode != "(?)" {
			return invariant{}, fmt.Errorf("invalid induction atom mode")
		}
		tag, index, hasIndex := strings.Cut(atom[3:], ".")
		if !identifier(tag) || hasIndex && !validIndex(index, false) {
			return invariant{}, fmt.Errorf("invalid induction atom tag or index")
		}
		inv.Goal = goal
		inv.Atom = &inductionAtom{Mode: mode, Tag: tag, Index: index}
	}
	return inv, nil
}

func parseRoleTransition(text string) (roleTransition, error) {
	var transition roleTransition
	pos := strings.LastIndexByte(text, ' ')
	if pos < 0 || !identifier(text[pos+1:]) {
		return transition, fmt.Errorf("invalid role transition")
	}
	transition.Role = text[pos+1:]
	variable := text[:pos]
	switch {
	case strings.HasSuffix(variable, " is"):
		transition.Verb = "is"
		variable = strings.TrimSuffix(variable, " is")
	case strings.HasSuffix(variable, " becomes"):
		transition.Verb = "becomes"
		variable = strings.TrimSuffix(variable, " becomes")
	default:
		return transition, fmt.Errorf("role transition requires 'is' or 'becomes'")
	}
	if strings.HasPrefix(variable, "&") {
		transition.Reference = true
		variable = strings.TrimPrefix(variable, "&")
	}
	for start := 0; start < len(variable); {
		pos := strings.Index(variable[start:], " as ")
		if pos < 0 {
			break
		}
		pos += start
		selector, valid := parseRoleVariable(variable[:pos])
		if valid && validType(variable[pos+len(" as "):]) {
			transition.Variable = variable[:pos]
			transition.selector = selector
			transition.TypeCondition = variable[pos+len(" as "):]
			return transition, nil
		}
		start = pos + len(" as ")
	}
	selector, valid := parseRoleVariable(variable)
	if !valid {
		return transition, fmt.Errorf("invalid role transition variable")
	}
	transition.Variable = variable
	transition.selector = selector
	return transition, nil
}

func parseRoleVariable(s string) (ast.Expr, bool) {
	if s == "" || strings.TrimSpace(s) != s || strings.ContainsAny(s, "\r\n") {
		return nil, false
	}
	expr, err := parser.ParseExpr(s)
	if err == nil {
		selector := expr
		valid := true
		for {
			switch e := expr.(type) {
			case *ast.Ident:
				return selector, identifier(e.Name)
			case *ast.SelectorExpr:
				expr = e.X
			default:
				valid = false
			}
			if !valid {
				break
			}
		}
	}
	file, err := parser.ParseFile(token.NewFileSet(), "", "package p\nfunc _("+s+") {}", 0)
	if err == nil {
		fields := file.Decls[0].(*ast.FuncDecl).Type.Params.List
		if len(fields) == 1 && len(fields[0].Names) == 1 {
			return nil, true
		}
	}
	file, err = parser.ParseFile(token.NewFileSet(), "", "package p\n"+s, 0)
	if err == nil && len(file.Decls) == 1 {
		if decl, ok := file.Decls[0].(*ast.GenDecl); ok && decl.Tok == token.VAR && len(decl.Specs) == 1 {
			if spec, ok := decl.Specs[0].(*ast.ValueSpec); ok && len(spec.Names) == 1 {
				return nil, true
			}
		}
	}
	file, err = parser.ParseFile(token.NewFileSet(), "", "package p\nfunc _() { "+s+" }", 0)
	if err != nil {
		return nil, false
	}
	body := file.Decls[0].(*ast.FuncDecl).Body.List
	if len(body) != 1 {
		return nil, false
	}
	assign, ok := body[0].(*ast.AssignStmt)
	if !ok || assign.Tok != token.DEFINE || len(assign.Lhs) != 1 {
		return nil, false
	}
	_, ok = assign.Lhs[0].(*ast.Ident)
	return nil, ok
}

func identifier(s string) bool { return token.IsIdentifier(s) }

func validElementTag(tag string) bool {
	if pos := strings.LastIndex(tag, "#"); pos >= 0 {
		id := tag[pos+1:]
		return id != "" && strings.IndexFunc(id, unicode.IsSpace) == -1 && validFunctionTag(tag[:pos])
	}
	return strings.HasSuffix(tag, "()") && validFunctionTag(strings.TrimSuffix(tag, "()"))
}

func validFunctionTag(tag string) bool {
	return validCallable(tag)
}

func validCallable(s string) bool {
	s = strings.TrimSuffix(s, "()")
	expr, err := parser.ParseExpr(s)
	if err != nil {
		return false
	}
	selected := false
	for {
		switch e := expr.(type) {
		case *ast.Ident:
			return identifier(e.Name)
		case *ast.SelectorExpr:
			selected = true
			expr = e.X
		case *ast.ParenExpr:
			if !selected || !typeExpr(e) {
				return false
			}
			return true
		case *ast.StarExpr:
			if !selected {
				// The leading star can precede a qualified receiver.
				if selector, ok := e.X.(*ast.SelectorExpr); ok {
					return typeExpr(selector.X)
				}
				return false
			}
			return typeExpr(e)
		case *ast.IndexExpr:
			if !typeExpr(e.Index) {
				return false
			}
			expr = e.X
		case *ast.IndexListExpr:
			for _, index := range e.Indices {
				if !typeExpr(index) {
					return false
				}
			}
			expr = e.X
		default:
			return false
		}
	}
}

func validType(s string) bool {
	if strings.TrimSpace(s) != s || strings.ContainsAny(s, "\r\n") || s == "" {
		return false
	}
	e, err := parser.ParseExpr(s)
	return err == nil && typeExpr(e)
}

func typeExpr(e ast.Expr) bool {
	switch t := e.(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		_, ok := t.X.(*ast.Ident)
		return ok
	case *ast.StarExpr:
		return typeExpr(t.X)
	case *ast.ArrayType:
		return typeExpr(t.Elt)
	case *ast.MapType:
		return typeExpr(t.Key) && typeExpr(t.Value)
	case *ast.ChanType:
		return typeExpr(t.Value)
	case *ast.IndexExpr:
		return typeExpr(t.X) && typeExpr(t.Index)
	case *ast.IndexListExpr:
		if !typeExpr(t.X) {
			return false
		}
		for _, item := range t.Indices {
			if !typeExpr(item) {
				return false
			}
		}
		return true
	case *ast.ParenExpr:
		return typeExpr(t.X)
	case *ast.StructType, *ast.InterfaceType, *ast.FuncType:
		return true
	}
	return false
}

func validGoExpression(s string) bool {
	expr, err := parser.ParseExpr(s)
	if err != nil {
		return false
	}
	valid := true
	ast.Inspect(expr, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.CallExpr, *ast.StarExpr, *ast.CompositeLit, *ast.TypeAssertExpr,
			*ast.FuncLit, *ast.FuncType,
			*ast.AssignStmt, *ast.IncDecStmt, *ast.SendStmt, *ast.GoStmt, *ast.DeferStmt:
			valid = false
		case *ast.UnaryExpr:
			if n.(*ast.UnaryExpr).Op == token.ARROW {
				valid = false
			}
		}
		return valid
	})
	return valid
}

func validGoFragment(s string) bool {
	if strings.TrimSpace(s) == "" || strings.ContainsAny(s, "\r\n") {
		return false
	}
	s = rewriteExtensions(s)
	if _, err := parser.ParseExpr(s); err == nil {
		return true
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "", "package p\n"+s, 0); err == nil {
		return true
	}
	_, err := parser.ParseFile(token.NewFileSet(), "", "package p\nfunc _() {\n"+s+"\n}", 0)
	return err == nil
}

func rewriteExtensions(s string) string {
	var scan scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(s))
	scan.Init(file, []byte(s), nil, 0)
	var out strings.Builder
	last := 0
	for {
		pos, tok, _ := scan.Scan()
		if tok == token.EOF {
			break
		}
		offset := file.Offset(pos)
		if tok == token.PERIOD && strings.HasPrefix(s[offset:], ".{model}") && offset >= last {
			out.WriteString(s[last:offset])
			out.WriteString(".__meta_model")
			last = offset + len(".{model}")
		}
	}
	out.WriteString(s[last:])
	return out.String()
}
