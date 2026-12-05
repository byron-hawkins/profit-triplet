package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	invariantPattern    = regexp.MustCompile(`^(\(!\)|\(\?\))(pre-condition|post-condition)(?:\[([\pL\pN]+)\])?: (.+)$`)
	statePattern        = regexp.MustCompile(`^\(\+\)state\[([^\]]+)\]: (∪|∩|\\) (.+)$`)
	substitutionPattern = regexp.MustCompile(`^%values\[([0-9]+)\]:$`)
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
		return parseModel(text)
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
		return "", nil, false, fmt.Errorf("closing comment must be on its own line")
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
	if len(fields) == 2 || len(fields) == 3 || len(fields) == 4 || len(fields) == 5 {
		offset := 0
		if fields[0] != "as" {
			if !identifier(fields[0]) {
				return a, fmt.Errorf("invalid data-model name")
			}
			offset++
		}
		if len(fields) >= offset+2 && fields[offset] == "as" && identifier(fields[offset+1]) {
			rest := fields[offset+2:]
			ok = len(rest) == 0 || (len(rest) == 2 && rest[0] == "under" && identifier(rest[1]))
		}
	}
	if !ok {
		return a, fmt.Errorf("invalid collection-model qualifiers")
	}
	a.Qualifiers = &qualifiers{Immutable: q == "immutable"}
	if fields[0] == "under" {
		a.Qualifiers.Interface = fields[1]
	} else if q != "immutable" {
		offset := 0
		if fields[0] != "as" {
			a.Qualifiers.DataModel = fields[0]
			offset++
		}
		a.Qualifiers.Collection = fields[offset+1]
		if len(fields) > offset+2 {
			a.Qualifiers.Interface = fields[offset+3]
		}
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
	head, lines, _, err := commentLines(text)
	if err != nil {
		return a, err
	}
	head = strings.TrimPrefix(head, "@+")
	if tag, model, ok := strings.Cut(head, ": data-model "); ok {
		parts := strings.SplitN(model, " ", 2)
		if len(lines) > 0 || len(parts) != 2 || !validModelType(tag) || !identifier(parts[0]) || !validGoFragment(parts[1]) {
			return a, fmt.Errorf("invalid data-model annotation")
		}
		a.Kind, a.Tag, a.Model = "data-model", tag, parts[0]
		a.Alias = parts[1]
		return a, nil
	}
	tag, rest, ok := strings.Cut(head, ":")
	if !ok || !validSummaryTag(tag) {
		return a, fmt.Errorf("invalid summary tag")
	}
	a.Tag = tag
	rest = strings.TrimPrefix(rest, " ")
	if rest != "" {
		if !strings.HasPrefix(rest, "alias ") {
			return a, fmt.Errorf("summary requires an alias")
		}
		a.Alias = strings.TrimPrefix(rest, "alias ")
		if !validGoFragment(a.Alias) {
			return a, fmt.Errorf("invalid alias Go syntax")
		}
	}
	if err := parseDetails(&a, lines, true); err != nil {
		return a, err
	}
	if a.Alias == "" {
		return a, fmt.Errorf("summary requires an alias")
	}
	return a, nil
}

func parseModel(text string) (annotation, error) {
	a := annotation{Kind: "abstract-model"}
	head, body, ok := strings.Cut(text, "\n")
	if !ok || strings.TrimSpace(body) == "" {
		return a, fmt.Errorf("abstract model requires a header and non-empty body")
	}
	header := strings.TrimPrefix(head, "@^")
	open := strings.IndexByte(header, '(')
	if open < 0 {
		return a, fmt.Errorf("abstract model is missing parameters")
	}
	name, goal, err := nameGoal(header[:open])
	if err != nil {
		return a, err
	}
	close := matchingParen(header, open)
	if close < 0 {
		return a, fmt.Errorf("unclosed abstract model parameters")
	}
	params := header[open+1 : close]
	parameters, err := parseParameters(params)
	if err != nil {
		return a, err
	}
	rest := header[close+1:]
	if strings.HasPrefix(rest, " <=> {") {
		end := strings.IndexByte(rest, '}')
		if end < 0 {
			return a, fmt.Errorf("unclosed equivalence set")
		}
		for _, item := range strings.Split(rest[len(" <=> {"):end], ",") {
			if strings.HasPrefix(item, " ") {
				item = item[1:]
			}
			if !alphaNumeric(item) {
				return a, fmt.Errorf("invalid equivalence-set tag")
			}
			a.Equivalence = append(a.Equivalence, item)
		}
		rest = rest[end+1:]
	}
	if rest != ":" {
		return a, fmt.Errorf("abstract model header must end with ':'")
	}
	if !validGoBody(body) {
		return a, fmt.Errorf("invalid abstract-model Go body")
	}
	a.Tag, a.Goal, a.Parameters, a.Model = name, goal, parameters, body
	return a, nil
}

func parseDetails(a *annotation, lines []string, summary bool) error {
	phase := 0
	seenSub := map[string]bool{}
	current := -1
	for _, line := range lines {
		content, err := decorated(line)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(content, "  ") {
			return fmt.Errorf("annotation detail requires two spaces after '* '")
		}
		content = content[2:]
		if strings.HasPrefix(content, "alias ") && a.Alias == "" && phase == 0 && (summary || len(a.Labels) > 0) {
			a.Alias = strings.TrimPrefix(content, "alias ")
			if !validGoFragment(a.Alias) {
				return fmt.Errorf("invalid alias Go syntax")
			}
			continue
		}
		if m := substitutionPattern.FindStringSubmatch(content); m != nil && a.Alias != "" && phase == 0 {
			if seenSub[m[1]] {
				return fmt.Errorf("duplicate substitution index %s", m[1])
			}
			seenSub[m[1]] = true
			a.Substitutions = append(a.Substitutions, substitution{Index: m[1]})
			current = len(a.Substitutions) - 1
			continue
		}
		if strings.HasPrefix(content, "%") && current >= 0 && phase == 0 {
			v := strings.TrimPrefix(content, "%")
			name, rest, ok := strings.Cut(v, " ")
			typ, expr, ok2 := strings.Cut(rest, ":")
			if !ok || !ok2 || !identifier(name) || !validType(typ) || !validGoFragment(strings.TrimPrefix(expr, " ")) {
				return fmt.Errorf("invalid substitution value")
			}
			a.Substitutions[current].Values = append(a.Substitutions[current].Values, substitutionValue{name, typ, strings.TrimPrefix(expr, " ")})
			continue
		}
		if strings.HasPrefix(content, "  ") && current >= 0 && phase == 0 {
			inv, err := parseInvariant(content[2:])
			if err != nil {
				return err
			}
			a.Substitutions[current].Invariants = append(a.Substitutions[current].Invariants, inv)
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
	for _, sub := range a.Substitutions {
		if len(sub.Values) == 0 {
			return fmt.Errorf("substitution %s has no values", sub.Index)
		}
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

func nameGoal(s string) (string, string, error) {
	if !strings.Contains(s, "[") {
		if identifier(s) {
			return s, "", nil
		}
		return "", "", fmt.Errorf("invalid abstract-model name")
	}
	name, goal, _ := strings.Cut(s, "[")
	goal = strings.TrimSuffix(goal, "]")
	if !strings.HasSuffix(s, "]") || !identifier(name) || !alphaNumeric(goal) {
		return "", "", fmt.Errorf("invalid abstract-model name or goal")
	}
	return name, goal, nil
}

func matchingParen(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func parseParameters(params string) ([]parameter, error) {
	if params == "" {
		return nil, nil
	}
	parts := splitTopLevel(params)
	if strings.Join(parts, ", ") != params {
		return nil, fmt.Errorf("abstract-model parameters require ', ' separators")
	}
	var result []parameter
	pending := 0
	for _, param := range parts {
		name, typ, typed := strings.Cut(param, " ")
		if !identifier(name) || (typed && !validType(typ)) {
			return nil, fmt.Errorf("invalid abstract-model parameter %q", param)
		}
		result = append(result, parameter{name, typ})
		if typed {
			for i := pending; i < len(result); i++ {
				result[i].Type = typ
			}
			pending = len(result)
		}
	}
	if pending != len(result) {
		return nil, fmt.Errorf("abstract-model parameter %q has no type", result[pending].Name)
	}
	return result, nil
}

func splitTopLevel(s string) []string {
	var parts []string
	depth, start := 0, 0
	for i, r := range s {
		switch r {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
				if start < len(s) && s[start] == ' ' {
					start++
				}
			}
		}
	}
	return append(parts, s[start:])
}

func validElementTag(tag string) bool {
	if pos := strings.LastIndex(tag, "#"); pos >= 0 {
		id := tag[pos+1:]
		return id != "" && strings.IndexFunc(id, unicode.IsSpace) == -1 && validFunctionTag(tag[:pos])
	}
	return strings.HasSuffix(tag, "()") && validFunctionTag(strings.TrimSuffix(tag, "()"))
}

func validSummaryTag(tag string) bool {
	dot := topLevelDot(tag)
	return dot > 0 && validModelType(tag[:dot]) && validFunction(tag[dot+1:])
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

func validModelType(s string) bool { return validType(s) }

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
	_, err := parser.ParseExpr(s)
	return err == nil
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

func validGoBody(s string) bool {
	if strings.TrimSpace(s) == "" {
		return false
	}
	s = rewriteExtensions(s)
	src := "package p\nfunc _() bool {\n" + s + "\n}"
	if _, err := parser.ParseFile(token.NewFileSet(), "", src, 0); err == nil {
		return true
	}
	src = "package p\nfunc _() bool {\nreturn " + s + "\n}"
	_, err := parser.ParseFile(token.NewFileSet(), "", src, 0)
	return err == nil
}

func rewriteExtensions(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '"' || s[i] == '\'' || s[i] == '`' {
			start, quote := i, s[i]
			i++
			for i < len(s) {
				if s[i] == '\\' && quote != '`' && i+1 < len(s) {
					i += 2
				} else if s[i] == quote {
					i++
					break
				} else {
					i++
				}
			}
			out.WriteString(s[start:i])
		} else if s[i] == '/' && i+1 < len(s) && s[i+1] == '/' {
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				out.WriteString(s[i:])
				break
			}
			out.WriteString(s[i : i+end])
			i += end
		} else if s[i] == '@' && modelCallEnd(s, i) > 0 {
			i++
		} else if s[i] == '%' && identifierStart(s[i+1:]) && startsOperand(s[:i]) {
			i++
		} else {
			out.WriteByte(s[i])
			i++
		}
	}
	return out.String()
}

func identifierStart(s string) bool {
	if s == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLetter(r) || r == '_'
}

func modelCallEnd(s string, at int) int {
	start := at + 1
	end := start
	for end < len(s) {
		r, n := utf8.DecodeRuneInString(s[end:])
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			break
		}
		end += n
	}
	if end > start && end < len(s) && s[end] == '(' && identifier(s[start:end]) {
		return end
	}
	return 0
}

func startsOperand(prefix string) bool {
	prefix = strings.TrimRightFunc(prefix, unicode.IsSpace)
	if prefix == "" {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(prefix)
	if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
		i := len(prefix)
		for i > 0 {
			r, size := utf8.DecodeLastRuneInString(prefix[:i])
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
				break
			}
			i -= size
		}
		switch prefix[i:] {
		case "return", "if", "for", "switch", "case", "range", "go", "defer":
			return true
		}
		return false
	}
	return !strings.ContainsRune(")]}'\"`", r)
}
