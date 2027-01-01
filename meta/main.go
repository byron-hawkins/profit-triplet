package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type packageInfo struct {
	Dir        string
	ImportPath string
	Export     string
	GoFiles    []string
	CgoFiles   []string
	Standard   bool
}

type diagnostic struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Message string `json:"message"`
}

type annotation struct {
	File         string             `json:"file"`
	Line         int                `json:"line"`
	Column       int                `json:"column"`
	Kind         string             `json:"kind"`
	Tag          string             `json:"tag,omitempty"`
	Labels       []string           `json:"labels,omitempty"`
	Alias        string             `json:"alias,omitempty"`
	SummaryLabel string             `json:"summary_label,omitempty"`
	Bindings     []string           `json:"bindings,omitempty"`
	Goal         string             `json:"goal,omitempty"`
	Equivalence  []string           `json:"equivalence,omitempty"`
	Scheme       []string           `json:"scheme,omitempty"`
	Collections  []collection       `json:"collections,omitempty"`
	Roles        *roleDeclaration   `json:"roles,omitempty"`
	Access       *accessConstraints `json:"access,omitempty"`
	Invariants   []invariant        `json:"invariants,omitempty"`
	States       []state            `json:"states,omitempty"`
}

type collection struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Type string `json:"type"`
}

type roleDeclaration struct {
	ReferenceType string   `json:"reference_type,omitempty"`
	Names         []string `json:"names"`
}

type accessConstraints struct {
	Read  accessEffect  `json:"read"`
	Write *accessEffect `json:"write,omitempty"`
}

type accessEffect struct {
	Roles []string `json:"roles,omitempty"`
}

type roleTransition struct {
	Reference     bool   `json:"reference,omitempty"`
	Variable      string `json:"variable"`
	TypeCondition string `json:"type_condition,omitempty"`
	Verb          string `json:"verb"`
	Role          string `json:"role"`
	selector      ast.Expr
	lineOffset    int
}

type invariant struct {
	Mode            string           `json:"mode,omitempty"`
	Role            string           `json:"role,omitempty"`
	Goal            string           `json:"goal,omitempty"`
	Atom            *inductionAtom   `json:"atom,omitempty"`
	Expression      string           `json:"expression,omitempty"`
	Transition      *roleTransition  `json:"transition,omitempty"`
	SubgoalBindings []subgoalBinding `json:"subgoal_bindings,omitempty"`
}

type subgoalBinding struct {
	Kind       string   `json:"kind"`
	Goal       string   `json:"goal,omitempty"`
	Predicates []string `json:"predicates,omitempty"`
}

type inductionAtom struct {
	Mode  string `json:"mode"`
	Tag   string `json:"tag"`
	Index string `json:"index,omitempty"`
}

type stateTransition struct {
	Goal  string `json:"goal"`
	Tag   string `json:"tag"`
	Index string `json:"index"`
}

type state struct {
	Collection string           `json:"collection"`
	Operator   string           `json:"operator"`
	Operand    string           `json:"operand"`
	Transition *stateTransition `json:"transition,omitempty"`
}

type report struct {
	Version     int          `json:"version"`
	GoArgs      []string     `json:"go_args"`
	Sources     []sourceInfo `json:"sources"`
	Annotations []annotation `json:"annotations"`
}

type sourceInfo struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || (args[0] != "lint" && args[0] != "build") {
		return errors.New("usage: meta {lint|build} [options] [packages]")
	}
	if args[0] == "build" {
		return runBuild(args[1:], stdout, stderr)
	}
	args = args[1:]
	var output string
	var goArgs []string
	for i := 0; i < len(args); i++ {
		if args[i] == "-o" {
			i++
			if i == len(args) || args[i] == "" {
				return errors.New("meta lint: -o requires a JSON output path")
			}
			output = args[i]
		} else if strings.HasPrefix(args[i], "-o=") {
			output = strings.TrimPrefix(args[i], "-o=")
			if output == "" {
				return errors.New("meta lint: -o requires a JSON output path")
			}
		} else {
			goArgs = append(goArgs, args[i])
		}
	}
	packages, err := listPackages(goArgs, nil, stderr)
	if err != nil {
		return err
	}
	files := map[string]bool{}
	for _, pkg := range packages {
		for _, name := range append(pkg.GoFiles, pkg.CgoFiles...) {
			files[filepath.Join(pkg.Dir, name)] = true
		}
	}
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	result := report{Version: 5, GoArgs: goArgs, Sources: []sourceInfo{}, Annotations: []annotation{}}
	var diagnostics []diagnostic
	for _, path := range paths {
		found, problems, hash, err := lintFile(path)
		if err != nil {
			return err
		}
		result.Annotations = append(result.Annotations, found...)
		diagnostics = append(diagnostics, problems...)
		result.Sources = append(result.Sources, sourceInfo{path, hash})
	}
	for _, d := range diagnostics {
		fmt.Fprintf(stderr, "%s:%d:%d: %s\n", d.File, d.Line, d.Column, d.Message)
	}
	if len(diagnostics) != 0 {
		return fmt.Errorf("meta lint: %d annotation error(s)", len(diagnostics))
	}
	if output != "" {
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			return fmt.Errorf("encoding annotation JSON: %w", err)
		}
		data = append(data, '\n')
		if err := os.WriteFile(output, data, 0666); err != nil {
			return fmt.Errorf("writing %s: %w", output, err)
		}
	}
	fmt.Fprintf(stdout, "meta lint: %d annotation(s) checked\n", len(result.Annotations))
	return nil
}

func listPackages(goArgs, options []string, stderr io.Writer) ([]packageInfo, error) {
	listArgs := append([]string{"list", "-json"}, options...)
	cmd := exec.Command("go", append(listArgs, goArgs...)...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, strings.TrimSpace(errOut.String()))
	}
	if errOut.Len() > 0 {
		fmt.Fprint(stderr, errOut.String())
	}
	decoder := json.NewDecoder(&out)
	var packages []packageInfo
	for {
		var pkg packageInfo
		if err := decoder.Decode(&pkg); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("reading go list output: %w", err)
		}
		packages = append(packages, pkg)
	}
	return packages, nil
}

func lintFile(path string) ([]annotation, []diagnostic, string, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, "", fmt.Errorf("reading %s: %w", path, err)
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, parser.ParseComments|parser.AllErrors)
	if err != nil {
		return nil, nil, "", fmt.Errorf("parsing Go source %s: %w", path, err)
	}
	var found []annotation
	var diagnostics []diagnostic
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if !looksLikeAnnotation(comment.Text) {
				continue
			}
			pos := fset.Position(comment.Pos())
			end := bytes.Index(src[pos.Offset+2:], []byte("*/"))
			if end < 0 {
				return nil, nil, "", fmt.Errorf("%s:%d:%d: unterminated comment", path, pos.Line, pos.Column)
			}
			raw := string(src[pos.Offset : pos.Offset+2+end+2])
			a, err := parseAnnotation(raw)
			if err != nil {
				line, column := pos.Line, pos.Column
				var located *annotationLineError
				if errors.As(err, &located) && located.offset > 0 {
					line += located.offset
					column = 1
				}
				diagnostics = append(diagnostics, diagnostic{path, line, column, err.Error()})
				continue
			}
			a.File, a.Line, a.Column = path, pos.Line, pos.Column
			if a.Kind == "element" {
				after := src[pos.Offset+len(raw):]
				if !bytes.HasPrefix(after, []byte("\n")) && !bytes.HasPrefix(after, []byte("\r\n")) {
					diagnostics = append(diagnostics, diagnostic{path, pos.Line, pos.Column, "element annotation must be followed by a source newline"})
					continue
				}
				if len(after) <= 1 || (bytes.HasPrefix(after, []byte("\r\n")) && len(after) <= 2) {
					diagnostics = append(diagnostics, diagnostic{path, pos.Line, pos.Column, "element annotation must be followed by a source line"})
					continue
				}
			}
			found = append(found, a)
		}
	}
	return found, diagnostics, fmt.Sprintf("%x", sha256.Sum256(src)), nil
}

func looksLikeAnnotation(text string) bool {
	if !strings.HasPrefix(text, "/*") {
		return false
	}
	body := strings.TrimLeft(text[2:], " \t")
	if strings.HasPrefix(text, "/* @") {
		return true
	}
	return len(body) >= 2 && body[0] == '@' && strings.ContainsRune("-+^=", rune(body[1]))
}
