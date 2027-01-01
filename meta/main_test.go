package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLintFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.go")
	source := "package sample\r\n/* @={N *Node}\r\n * @={S *Node}\r\n */\r\ntype Node struct{}\r\n/* @-F#X: call*/\r\nfunc F() {}\r\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	found, diagnostics, _, err := lintFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 0 || len(found) != 2 || found[0].Line != 2 || found[1].Line != 6 {
		t.Fatalf("annotations = %+v, diagnostics = %+v", found, diagnostics)
	}
}

func TestLintElementAndModelForms(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.go")
	source := "package sample\n" +
		"/* @-Class.Method() */\nfunc method() {}\n" +
		"/* @-Function#Statement */\nfunc statement() {}\n" +
		"/* @-Function#Statement: call */\nfunc call() {\n/* @-Function#return */\nreturn\n}\n" +
		"/* @^goal: TUS <=> {X,Y} */\nfunc model() {}\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	found, diagnostics, _, err := lintFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 0 || len(found) != 5 {
		t.Fatalf("annotations = %+v, diagnostics = %+v", found, diagnostics)
	}
	if found[0].Tag != "Class.Method()" || found[1].Tag != "Function#Statement" ||
		found[2].Tag != "Function#Statement" || len(found[2].Labels) != 1 || found[2].Labels[0] != "call" ||
		found[3].Tag != "Function#return" ||
		found[4].Goal != "TUS" || len(found[4].Equivalence) != 2 {
		t.Fatalf("incorrect parsed annotations: %+v", found)
	}
}

func TestLintReportsInvalidAndContinues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.go")
	source := "package sample\n/* @== roles: {readable} */\nvar x int\n/* @-F()  */\nfunc F() {}\n/* @={N int} */\ntype Node int\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	found, diagnostics, _, err := lintFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || len(diagnostics) != 1 || diagnostics[0].Line != 4 {
		t.Fatalf("annotations = %+v, diagnostics = %+v", found, diagnostics)
	}
}

func TestLintReportsAnnotationErrorLines(t *testing.T) {
	tests := []struct {
		name, source, message string
		line                  int
	}{
		{
			"condition",
			"package sample\n/* @-F#X:\n *   (=)role: p is active\n *   (?)pre-condition[G]: true\n *   (+)state: broken\n */\nfunc F() {}\n",
			"invalid induction atom", 4,
		},
		{
			"state",
			"package sample\n/* @-F#X:\n *   (?)pre-condition: true\n *   (+)state: set.S ∪ f(x)\n */\nfunc F() {}\n",
			"invalid state annotation", 4,
		},
		{
			"summary binding",
			"package sample\n/* @+T: constructor\n *   (=)binding: pkg.F(x)\n */\nfunc F() {}\n",
			"invalid summary binding", 3,
		},
		{
			"empty induction rule",
			"package sample\n/* @^goal: G\n *   (-)base: B => H\n *   \n *   (+)transition: T[1]\n */\nfunc G() {}\n",
			"empty induction rule", 4,
		},
		{
			"subgoal binding",
			"package sample\n/* @-F#X:\n *   (?)pre-condition: true\n *      (+)giving {P,Q}\n */\nfunc F() {}\n",
			"invalid subgoal predicate", 4,
		},
		{
			"collection entry",
			"package sample\n/* @={A int}\n * @=[B int\n */\ntype T struct{}\n",
			"missing its closing delimiter", 3,
		},
		{
			"collection decoration",
			"package sample\n/* @={A int}\n invalid\n */\ntype T struct{}\n",
			"expected decorated comment line", 3,
		},
		{
			"collection inline close",
			"package sample\n/* @={A int}\n * @=[B int]*/\ntype T struct{}\n",
			"requires a space before", 3,
		},
		{
			"header",
			"package sample\n/* @-F()  */\nfunc F() {}\n",
			"invalid element tag", 2,
		},
	}
	for _, tt := range tests {
		for _, ending := range []string{"\n", "\r\n"} {
			t.Run(tt.name+map[string]string{"\n": "/LF", "\r\n": "/CRLF"}[ending], func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "sample.go")
				source := strings.ReplaceAll(tt.source, "\n", ending)
				if err := os.WriteFile(path, []byte(source), 0600); err != nil {
					t.Fatal(err)
				}
				_, diagnostics, _, err := lintFile(path)
				if err != nil || len(diagnostics) != 1 {
					t.Fatalf("diagnostics = %+v, error = %v", diagnostics, err)
				}
				if diagnostics[0].Line != tt.line || !strings.Contains(diagnostics[0].Message, tt.message) {
					t.Fatalf("diagnostic = %+v; want line %d containing %q", diagnostics[0], tt.line, tt.message)
				}
			})
		}
	}
}

func TestLintFindsMalformedOpening(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.go")
	source := "package sample\n/*@-F()*/\nfunc F() {}\n/* ordinary comment mentioning @item */\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	found, diagnostics, _, err := lintFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 || len(diagnostics) != 1 || diagnostics[0].Line != 2 {
		t.Fatalf("annotations = %+v, diagnostics = %+v", found, diagnostics)
	}
}

func TestRunPackageDiscoveryAndJSON(t *testing.T) {
	dir := t.TempDir()
	schemeStep := "(?)step input: H => sequence(T.0, cases[must](T.1, T.2), cases[may](T.3)) => C"
	for name, content := range map[string]string{
		"go.mod":         "module example.test/sample\n\ngo 1.25.0\n",
		"sample.go":      "package sample\n/* @== roles: &Node {ready,done} */\n\n/* @={N int} */\ntype Node int\n/* @^goal: TUS\n *   (-)base: B => H\n *   (+)transition: T[1]\n */\nfunc F() {}\n/* @+Node: constructor\n *   (=)binding: initializer\n */\nfunc New() int { return 0 }\n/* @-F#X:\n *   (=)role: &x as *Node becomes ready\n *   (?)pre-condition[TUS: (!)H.0]: x != nil\n *   (+)state[TUS: (+)T.0]: x.N ∪ x\n */\nvar x *Node /* @= read {ready}, write {done} */\n",
		"sample_test.go": "package sample\n/* @-F() */\nfunc F() {}\n",
	} {
		if name == "sample.go" {
			content = strings.Replace(content, " *   (+)transition: T[1]\n", " *   (+)transition: T[1]\n *   "+schemeStep+"\n", 1)
			content = strings.Replace(content, " *   (?)pre-condition[TUS: (!)H.0]: x != nil\n", " *   (?)pre-condition[TUS: (!)H.0]: x != nil\n *      (+)attach Other giving {P}\n", 1)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	var stdout, stderr bytes.Buffer
	if err := run([]string{"lint", "-o", "meta.json", "./..."}, &stdout, &stderr); err != nil {
		t.Fatalf("run: %v; stderr: %s", err, stderr.String())
	}
	data, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	var result report
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Version != 5 || len(result.Sources) != 1 || len(result.Sources[0].SHA256) != 64 ||
		len(result.Annotations) != 6 || result.Annotations[0].Roles == nil ||
		result.Annotations[0].Roles.ReferenceType != "Node" ||
		result.Annotations[1].Collections[0].Name != "N" ||
		result.Annotations[2].Goal != "TUS" || len(result.Annotations[2].Scheme) != 3 ||
		result.Annotations[2].Scheme[1] != "(+)transition: T[1]" || result.Annotations[2].Scheme[2] != schemeStep ||
		result.Annotations[3].SummaryLabel != "constructor" ||
		len(result.Annotations[3].Bindings) != 1 || result.Annotations[3].Bindings[0] != "initializer" ||
		len(result.Annotations[4].Invariants) != 2 || result.Annotations[4].Invariants[0].Transition == nil ||
		result.Annotations[4].Invariants[0].Transition.Variable != "x" ||
		!result.Annotations[4].Invariants[0].Transition.Reference ||
		result.Annotations[4].Invariants[0].Transition.TypeCondition != "*Node" ||
		result.Annotations[4].Invariants[0].Transition.Verb != "becomes" ||
		result.Annotations[4].Invariants[1].Expression != "x != nil" ||
		result.Annotations[4].Invariants[1].Goal != "TUS" ||
		result.Annotations[4].Invariants[1].Atom == nil ||
		result.Annotations[4].Invariants[1].Atom.Mode != "(!)" ||
		result.Annotations[4].Invariants[1].Atom.Tag != "H" ||
		result.Annotations[4].Invariants[1].Atom.Index != "0" ||
		len(result.Annotations[4].Invariants[1].SubgoalBindings) != 1 ||
		result.Annotations[4].Invariants[1].SubgoalBindings[0].Kind != "attach" ||
		result.Annotations[4].Invariants[1].SubgoalBindings[0].Goal != "Other" ||
		len(result.Annotations[4].Invariants[1].SubgoalBindings[0].Predicates) != 1 ||
		result.Annotations[4].Invariants[1].SubgoalBindings[0].Predicates[0] != "P" ||
		len(result.Annotations[4].States) != 1 || result.Annotations[4].States[0].Transition == nil ||
		result.Annotations[4].States[0].Transition.Goal != "TUS" ||
		result.Annotations[4].States[0].Transition.Tag != "T" ||
		result.Annotations[4].States[0].Transition.Index != "0" ||
		result.Annotations[5].Access == nil || result.Annotations[5].Access.Write == nil ||
		len(result.Annotations[5].Access.Read.Roles) != 1 || result.Annotations[5].Access.Read.Roles[0] != "ready" ||
		len(result.Annotations[5].Access.Write.Roles) != 1 || result.Annotations[5].Access.Write.Roles[0] != "done" {
		t.Fatalf("unexpected report: %+v", result)
	}
}

func TestRunErrorsDoNotEmitJSON(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":    "module example.test/sample\n\ngo 1.25.0\n",
		"sample.go": "package sample\n/* @={N int}\n * @=[S int\n */\ntype Node int\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	var stdout, stderr bytes.Buffer
	if err := run([]string{"lint", "-o", "meta.json"}, &stdout, &stderr); err == nil {
		t.Fatal("expected lint failure")
	}
	if _, err := os.Stat("meta.json"); !os.IsNotExist(err) {
		t.Fatalf("JSON written on failure: %v", err)
	}
	if !strings.Contains(stderr.String(), "sample.go:3:1:") {
		t.Fatalf("missing diagnostic location: %s", stderr.String())
	}
	if err := os.WriteFile("meta.json", []byte("previous result"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"lint", "-o", "meta.json"}, &stdout, &stderr); err == nil {
		t.Fatal("expected lint failure")
	}
	data, err := os.ReadFile("meta.json")
	if err != nil || string(data) != "previous result" {
		t.Fatalf("existing JSON was changed: %q, %v", data, err)
	}
}

func TestRunHonorsBuildTags(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":     "module example.test/sample\n\ngo 1.25.0\n",
		"sample.go":  "package sample\n",
		"special.go": "//go:build special\n\npackage sample\n/* @={N int */\ntype Node int\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	var stdout, stderr bytes.Buffer
	if err := run([]string{"lint"}, &stdout, &stderr); err != nil {
		t.Fatalf("unselected file affected lint: %v", err)
	}
	if err := run([]string{"lint", "-tags=special"}, &stdout, &stderr); err == nil {
		t.Fatal("expected error in selected file")
	}
}
