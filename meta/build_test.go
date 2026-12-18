package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildLibraryAndExecutable(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.test/build\n\ngo 1.25.0\n",
		"lib.go": `package sample
import foreign "example.test/build/dep"
type Holder struct{ tree *foreign.Box[int] }
var _ foreign.Box[int]

/* @+BoxModel: data-model
 *   (=)binding: foreign.Box[int]
 */
type Model struct{}

func __metaProjection0(*Model) bool { return true }

/* @-F():
 *   (?)pre-condition: x > 0
 */
func F(x int, set *Holder) {
	/* @-F#Declare:
   *   (?)post-condition: local > 0
   */
	local := x
	/* @-F#Use:
   *   (?)pre-condition: __metaProjection0(set.tree.{model})
   */
	_ = local
	/* @-F#Tree:
   *   (?)post-condition: __metaProjection0(tree.{model})
   */
	tree := set.tree
	_ = tree
	/* @-F#Loop: loophead, predicate
   *   (?)pre-condition: __metaProjection0(set.tree.{model})
   *   (!)post-condition: __metaProjection0(set.tree.{model})
   */
	for range []int{1} {
	}
}
`,
		"dep/box.go":  "package dep\ntype Box[T any] struct{ Value T }\n",
		"cmd/main.go": "package main\nimport sample \"example.test/build\"\nfunc main() { sample.F(1, nil) }\n",
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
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
	for _, test := range []struct {
		args  []string
		count string
	}{
		{[]string{"build", "."}, "6"},
		{[]string{"build", "./..."}, "6"},
		{[]string{"build", "./cmd"}, "0"},
	} {
		var stdout, stderr bytes.Buffer
		if err := run(test.args, &stdout, &stderr); err != nil {
			t.Fatalf("run(%v): %v\nstdout: %s\nstderr: %s", test.args, err, stdout.String(), stderr.String())
		}
		if !strings.Contains(stdout.String(), test.count+" condition(s) submitted for compilation") {
			t.Fatalf("run(%v): unexpected output %s", test.args, stdout.String())
		}
	}
}

func TestBuildReportsOriginalConditionLocation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.test/invalid\n\ngo 1.25.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	source := "package sample\n/* @-F():\n *   (?)pre-condition: missing > 0\n */\nfunc F() {\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "sample.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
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
	if err := run([]string{"build"}, &stdout, &stderr); err == nil {
		t.Fatal("expected invalid condition to fail")
	}
	if !strings.Contains(stderr.String(), filepath.Join(dir, "sample.go")+":3") || !strings.Contains(stderr.String(), "undefined: missing") {
		t.Fatalf("incorrect diagnostic mapping: %s", stderr.String())
	}
}

func TestBuildRejectsUnsupportedProjectionAndLoop(t *testing.T) {
	tests := []struct {
		name       string
		source     string
		diagnostic string
	}{
		{
			name: "unmatched generic argument",
			source: `package sample
type Box[T any] struct{}
/* @+BoxModel: data-model
 *   (=)binding: Box[int]
 */
type Model struct{}
func Goal(*Model) bool { return true }
func F(box *Box[string]) {
 /* @-F#X:
  *   (?)pre-condition: Goal(box.{model})
  */
 _ = box
}
`,
			diagnostic: "NYI: no data model",
		},
		{
			name: "shadowed model type",
			source: `package sample
type Box struct{}
/* @+BoxModel: data-model
 *   (=)binding: Box
 */
type Model struct{}
func Goal(*Model) bool { return true }
func F(box *Box) {
 Model := 1
 _ = Model
 /* @-F#X:
  *   (?)pre-condition: Goal(box.{model})
  */
 _ = box
}
`,
			diagnostic: "NYI: model type Model is shadowed",
		},
		{
			name: "loop head on non-loop",
			source: `package sample
func F() {
 /* @-F#Loop: loophead
  *   (?)pre-condition: true
  */
 x := 1
 _ = x
}
`,
			diagnostic: "NYI: loop-head annotation is not attached to a loop",
		},
		{
			name: "terminating conditional",
			source: `package sample
func F() int {
 /* @-F#Choice:
  *   (?)post-condition: true
  */
 if true { return 1 } else { return 2 }
}
`,
			diagnostic: "NYI: postcondition after a compound or terminating statement",
		},
	}
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.test/unsupported\n\ngo 1.25.0\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "sample.go"), []byte(tt.source), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chdir(dir); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			if err := run([]string{"build"}, &stdout, &stderr); err == nil {
				t.Fatal("expected unsupported condition to fail")
			}
			if !strings.Contains(stderr.String(), tt.diagnostic) {
				t.Fatalf("missing diagnostic %q: %s", tt.diagnostic, stderr.String())
			}
		})
	}
}

func TestBuildMapsLocationsWithSpaces(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "with spaces")
	original := filepath.Join(dir, "source.go")
	replacement := filepath.Join(dir, "expanded.go")
	files := []generatedFile{{replacement, original, []int{8, 10}, []bool{true, false}}}
	var result bytes.Buffer
	writeBuildDiagnostics(&result, replacement+":1:20: error; see "+replacement+":2:7\n", files)
	expected := original + ":8: error; see " + original + ":10:7\n"
	if result.String() != expected {
		t.Fatalf("mapped diagnostic = %q; want %q", result.String(), expected)
	}
}

func TestBuildReportsLoopHeadPostconditionLocation(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.test/loop\n\ngo 1.25.0\n",
		"sample.go": `package sample
func F(limit int) {
 /* @-F#Loop: loophead
  *   (?)pre-condition: limit > 0
  *   (!)post-condition: missing > limit
  */
 for limit > 0 {
  limit--
 }
}
`,
	}
	for name, content := range files {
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
	if err := run([]string{"build"}, &stdout, &stderr); err == nil {
		t.Fatal("expected invalid loop postcondition to fail")
	}
	if !strings.Contains(stderr.String(), filepath.Join(dir, "sample.go")+":5") ||
		!strings.Contains(stderr.String(), "undefined: missing") {
		t.Fatalf("incorrect diagnostic mapping: %s", stderr.String())
	}
}

func TestBuildHonorsTags(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":     "module example.test/tags\n\ngo 1.25.0\n",
		"sample.go":  "package sample\n",
		"special.go": "//go:build special\n\npackage sample\n/* @-F():\n *   (?)pre-condition: missing > 0\n */\nfunc F() {\n}\n",
	}
	for name, content := range files {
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
	if err := run([]string{"build"}, &stdout, &stderr); err != nil {
		t.Fatalf("unselected file affected build: %v; %s", err, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if err := run([]string{"build", "-tags=special"}, &stdout, &stderr); err == nil || !strings.Contains(stderr.String(), "undefined: missing") {
		t.Fatalf("selected file was not checked: %v; %s", err, stderr.String())
	}
}
