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
	invariantPattern = regexp.MustCompile(`^(\(!\)|\(\?\))(pre-condition|post-condition)(?:\[([\pL\pN]+)\])?: (.+)$`)
	statePattern     = regexp.MustCompile(`^\(\+\)state\[([^\]]+)\]: (∪|∩|\\) (.+)$`)
)

func parseAnnotation(raw string) (annotation, error) {
	var a annotation
	if !strings.HasPrefix(raw, "/* @") || !strings.HasSuffix(raw, "*/") {
		return a, fmt.Errorf("invalid annotation comment")
	}
	text := strings.TrimSuffix(strings.TrimPrefix(raw, "/* "), "*/")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if strings.ContainsRune(text, '\r') {
		return a, fmt.Errorf("invalid carriage return in annotation")
	}
	switch {
	case strings.HasPrefix(text, "@=="):
		return parseCollectionModel(text)
	case strings.HasPrefix(text, "@={"), strings.HasPrefix(text, "@=["):
		return parseCollection(text)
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

func parseCollectionModel(text string) (annotation, error) {
	a := annotation{Kind: "collection-model"}
	if strings.Contains(text, "\n") || !strings.HasPrefix(text, "@== ") || !strings.HasSuffix(text, " ") {
		return a, fmt.Errorf("collection model must use '/* @== qualifiers */' on one line")
	}
	q := strings.TrimSuffix(strings.TrimPrefix(text, "@== "), " ")
	fields := strings.Split(q, " ")
	ok := q == "immutable"
	if len(fields) == 2 && fields[0] == "under" && identifier(fields[1]) {
		ok = true
	}
	if !ok {
		return a, fmt.Errorf("invalid collection-model qualifiers")
	}
	a.Qualifiers = &qualifiers{Immutable: q == "immutable"}
	if fields[0] == "under" {
		a.Qualifiers.Interface = fields[1]
	}
	return a, nil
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
			return a, fmt.Errorf("inline collection comment requires a space before */")
		}
		lines[last] = strings.TrimSuffix(lines[last], " ")
	}
	entries := []string{head}
	for _, line := range lines {
		entry, err := decorated(line)
		if err != nil {
			return a, err
		}
		entries = append(entries, entry)
	}
	for _, entry := range entries {
		if len(entry) < 5 || (!strings.HasPrefix(entry, "@={") && !strings.HasPrefix(entry, "@=[")) {
			return a, fmt.Errorf("invalid collection declaration")
		}
		kind, closing := "set", byte('}')
		if entry[2] == '[' {
			kind, closing = "list", ']'
		}
		if entry[len(entry)-1] != closing {
			return a, fmt.Errorf("collection declaration is missing its closing delimiter")
		}
		name, typ, ok := strings.Cut(entry[3:len(entry)-1], " ")
		if !ok || !identifier(name) || !validType(typ) {
			return a, fmt.Errorf("invalid collection name or Go type")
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
	} else if strings.HasPrefix(rest, "model{") {
		binding, err := parseModelBinding(rest)
		if err != nil {
			return a, err
		}
		a.Models = append(a.Models, binding)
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
	if !ok || !validType(tag) {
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
		return a, err
	}
	return a, nil
}

func parseGoal(text string) (annotation, error) {
	a := annotation{Kind: "goal"}
	if !strings.HasPrefix(text, "@^goal: ") || !strings.HasSuffix(text, " ") || strings.ContainsAny(text, "\r\n") {
		return a, fmt.Errorf("invalid goal annotation")
	}
	header := strings.TrimSuffix(strings.TrimPrefix(text, "@^goal: "), " ")
	goal, equivalence, hasEquivalence := strings.Cut(header, " <=> {")
	if !alphaNumeric(goal) {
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
			if !alphaNumeric(item) {
				return a, fmt.Errorf("invalid equivalence-set tag")
			}
			a.Equivalence = append(a.Equivalence, item)
		}
	}
	return a, nil
}

func parseDetails(a *annotation, lines []string, summary bool) error {
	phase := 0
	for _, line := range lines {
		content, err := decorated(line)
		if err != nil {
			return err
		}
		if strings.HasPrefix(content, "model{") && !summary && phase == 0 {
			binding, err := parseModelBinding(content)
			if err != nil {
				return err
			}
			a.Models = append(a.Models, binding)
			continue
		}
		if !strings.HasPrefix(content, "  ") {
			return fmt.Errorf("annotation detail requires two spaces after '* '")
		}
		content = content[2:]
		if strings.HasPrefix(content, "alias ") && !summary && len(a.Models) == 0 && a.Alias == "" && phase == 0 && len(a.Labels) > 0 {
			a.Alias = strings.TrimPrefix(content, "alias ")
			if !validGoFragment(a.Alias) {
				return fmt.Errorf("invalid alias Go syntax")
			}
			continue
		}
		if strings.HasPrefix(content, "(?)") || strings.HasPrefix(content, "(!)") {
			if phase == 2 {
				return fmt.Errorf("invariants must precede state annotations")
			}
			phase = 1
			inv, err := parseInvariant(content)
			if err != nil {
				return err
			}
			a.Invariants = append(a.Invariants, inv)
			continue
		}
		if strings.HasPrefix(content, "(+)") && !summary {
			phase = 2
			m := statePattern.FindStringSubmatch(content)
			if m == nil || !identifier(m[1]) || !validGoExpression(m[3]) {
				return fmt.Errorf("invalid state annotation")
			}
			a.States = append(a.States, state{m[1], m[2], m[3]})
			continue
		}
		return fmt.Errorf("invalid annotation detail %q", content)
	}
	return nil
}

func parseInvariant(text string) (invariant, error) {
	m := invariantPattern.FindStringSubmatch(text)
	if m == nil || !validGoFragment(m[4]) {
		return invariant{}, fmt.Errorf("invalid invariant syntax")
	}
	return invariant{m[1], m[2], m[3], m[4]}, nil
}

func identifier(s string) bool { return token.IsIdentifier(s) }

func alphaNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func validElementTag(tag string) bool {
	if pos := strings.LastIndex(tag, "#"); pos >= 0 {
		id := tag[pos+1:]
		return id != "" && strings.IndexFunc(id, unicode.IsSpace) == -1 && validFunctionTag(tag[:pos])
	}
	return strings.HasSuffix(tag, "()") && validFunctionTag(strings.TrimSuffix(tag, "()"))
}

func validFunctionTag(tag string) bool {
	dot := topLevelDot(tag)
	if dot < 0 {
		return validFunction(tag)
	}
	return validType(tag[:dot]) && validFunction(tag[dot+1:])
}

func topLevelDot(s string) int {
	depth, dot := 0, -1
	for i, r := range s {
		switch r {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '.':
			if depth == 0 {
				dot = i
			}
		}
	}
	return dot
}

func validFunction(s string) bool {
	if identifier(s) {
		return true
	}
	_, err := parser.ParseFile(token.NewFileSet(), "", "package p\nfunc "+s+" {}", 0)
	return err == nil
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
		case *ast.CallExpr, *ast.AssignStmt, *ast.IncDecStmt, *ast.SendStmt, *ast.GoStmt, *ast.DeferStmt:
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

func parseModelBinding(s string) (modelBinding, error) {
	if !strings.HasPrefix(s, "model{") || !strings.HasSuffix(s, "}") {
		return modelBinding{}, fmt.Errorf("invalid model binding")
	}
	body := s[len("model{") : len(s)-1]
	for start := 0; start < len(body); {
		offset := strings.Index(body[start:], " as ")
		if offset < 0 {
			break
		}
		pos := start + offset
		source, constructor := body[:pos], body[pos+len(" as "):]
		if validGoExpression(source) {
			expr, err := parser.ParseExpr(constructor)
			if call, ok := expr.(*ast.CallExpr); err == nil && ok {
				if name, ok := call.Fun.(*ast.Ident); ok && identifier(name.Name) {
					return modelBinding{Source: source, Constructor: constructor}, nil
				}
			}
		}
		start = pos + len(" as ")
	}
	return modelBinding{}, fmt.Errorf("invalid model binding or constructor invocation")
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
