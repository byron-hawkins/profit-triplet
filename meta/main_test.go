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
	source := "package sample\n/* @== immutable */\nvar x int\n/* @-F()  */\nfunc F() {}\n/* @={N int} */\ntype Node int\n"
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
	for name, content := range map[string]string{
		"go.mod":         "module example.test/sample\n\ngo 1.25.0\n",
		"sample.go":      "package sample\n/* @={N int} */\ntype Node int\n/* @^goal: TUS */\nfunc F() {}\n/* @+Node: constructor */\nfunc New() int { return 0 }\n/* @-F#X: model{x as New()} */\nvar x int\n",
		"sample_test.go": "package sample\n/* @-F() */\nfunc F() {}\n",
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
	if result.Version != 2 || len(result.Sources) != 1 || len(result.Sources[0].SHA256) != 64 ||
		len(result.Annotations) != 4 || result.Annotations[0].Collections[0].Name != "N" ||
		result.Annotations[1].Goal != "TUS" || result.Annotations[2].SummaryLabel != "constructor" ||
		len(result.Annotations[3].Models) != 1 ||
		result.Annotations[3].Models[0] != (modelBinding{"x", "New()"}) {
		t.Fatalf("unexpected report: %+v", result)
	}
}

func TestRunErrorsDoNotEmitJSON(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":    "module example.test/sample\n\ngo 1.25.0\n",
		"sample.go": "package sample\n/* @={N int */\ntype Node int\n",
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
	if !strings.Contains(stderr.String(), "sample.go:2:1:") {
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
