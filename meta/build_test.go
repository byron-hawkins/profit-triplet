package main

import (
	"bytes"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStripBuildComments(t *testing.T) {
	source := "//go:build go1.18\r\n// +build go1.18\r\n\r\npackage sample\r\n" +
		"// ordinary comment\r\n" +
		"var text = \"// not a comment\" /* block\r\ncomment */\r\n" +
		"/* @-F():\r\n *   (?)pre-condition: true\r\n */\r\n" +
		"func F() {} // trailing Unicode: ∪\r\n"
	fset := token.NewFileSet()
	astFile, err := parser.ParseFile(fset, "sample.go", source, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	file := &buildFile{source: []byte(source), ast: astFile}
	stripped := stripBuildComments(fset, file)
	if len(stripped) != len(source) {
		t.Fatalf("source length changed: got %d, want %d", len(stripped), len(source))
	}
	for i := range source {
		if source[i] == '\r' || source[i] == '\n' {
			if stripped[i] != source[i] {
				t.Fatalf("line ending changed at byte %d", i)
			}
		}
	}
	for _, kept := range []string{"//go:build go1.18", "// +build go1.18", "\"// not a comment\"", "/* @-F():", "(?)pre-condition: true"} {
		if !bytes.Contains(stripped, []byte(kept)) {
			t.Errorf("missing preserved text %q", kept)
		}
	}
	for _, removed := range []string{"ordinary comment", "block", "comment */", "trailing Unicode"} {
		if bytes.Contains(stripped, []byte(removed)) {
			t.Errorf("ordinary comment remains: %q", removed)
		}
	}
	if string(file.source) != source {
		t.Fatal("original source was changed")
	}
}

func TestBuildStripsCommentsAndPreservesDirectives(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":   "module example.test/comments\n\ngo 1.25.0\n",
		"data.txt": "embedded",
		"sample.go": `//go:build go1.18
// +build go1.18

package sample

import _ "embed"

//go:embed data.txt
var data string

/* @-F():
 *   (?)pre-condition: true
 */
func F() { // ordinary comment
 /* @-F#Assign:
  *   (?)post-condition: x > 0
  */
 x := 1 // trailing comment: ∪
 /* @-F#Use:
  *   (?)pre-condition: x > 0 && len(data) > 0
  */
 // comment between annotation and statement
 _ = x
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
	if err := run([]string{"build"}, &stdout, &stderr); err != nil {
		t.Fatalf("build with comments and directives: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "• Conditions: 3") {
		t.Fatalf("unexpected output: %s", stdout.String())
	}
	if strings.Contains(stdout.String(), "• Other annotation items not checked:") {
		t.Fatalf("annotation headers were included in unchecked item count: %s", stdout.String())
	}
}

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
		if !strings.Contains(stdout.String(), "meta build: "+test.count+" checked elements") {
			t.Fatalf("run(%v): unexpected total %s", test.args, stdout.String())
		}
		if !strings.Contains(stdout.String(), "• Conditions: "+test.count) {
			t.Fatalf("run(%v): unexpected output %s", test.args, stdout.String())
		}
		if strings.Contains(stdout.String(), "• Other annotation items not checked:") {
			t.Fatalf("run(%v): data-model binding was counted as unchecked: %s", test.args, stdout.String())
		}
	}
}

func TestBuildInvokesModelConstructorsOnlyForConcreteCalls(t *testing.T) {
	tests := []struct {
		name        string
		modelParam  string
		concreteUse bool
		wantErr     bool
		wantProbe   string
	}{
		{name: "matching constructor call", modelParam: "int", concreteUse: true, wantProbe: "• Model constructor invocations: 1"},
		{name: "compiler rejects concrete mismatch", modelParam: "string", concreteUse: true, wantErr: true},
		{name: "unused binding is not speculated about", modelParam: "string", wantProbe: "• Model constructor invocations: 0"},
	}
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			source := `package sample
type Thing struct{}
type Model struct{}
func MakeThing(value int) *Thing { return &Thing{} }
/* @+ThingModel: constructor
 *   (=)binding: MakeThing()
 */
func NewModel(value ` + tt.modelParam + `) *Model { return &Model{} }
`
			if tt.concreteUse {
				source += `func Create() *Thing {
 thing := MakeThing(1)
 return thing
}
`
			} else {
				source += `func Create() *Thing { return nil }
`
			}
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.test/constructors\n\ngo 1.25.0\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "sample.go"), []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chdir(dir); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			runErr := run([]string{"build"}, &stdout, &stderr)
			if (runErr != nil) != tt.wantErr {
				t.Fatalf("run error = %v, wantErr %t\nstdout: %s\nstderr: %s", runErr, tt.wantErr, stdout.String(), stderr.String())
			}
			if tt.wantProbe != "" && !strings.Contains(stdout.String(), tt.wantProbe) {
				t.Fatalf("missing constructor probe count %q: %s", tt.wantProbe, stdout.String())
			}
			if tt.wantErr && !strings.Contains(stderr.String(), "NewModel") {
				t.Fatalf("compiler failure did not come from generated model constructor call: %s", stderr.String())
			}
		})
	}
}

func TestBuildMatchesGenericImportedConstructorBinding(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.test/genericconstructor\n\ngo 1.25.0\n",
		"interval/tree.go": `package interval
type Tree[T any, K comparable] struct{}
func NewSearchTree[T any, K comparable](compare func(K, K) int) *Tree[T, K] {
 return &Tree[T, K]{}
}
`,
		"model.go": `package sample
import treepkg "example.test/genericconstructor/interval"
type Span struct{}
type Model struct{}
type Compare func(int, int) int
var _ *treepkg.Tree[*Span,int]
/* @+Model: constructor
 *   (=)binding: treepkg.NewSearchTree[*Span,int]()
 */
func NewModel(compare Compare) *Model { return &Model{} }
`,
		"sample.go": `package sample
import interval "example.test/genericconstructor/interval"
type Holder struct{ Tree *interval.Tree[*Span,int] }
func Build(compare Compare) {
 holder := Holder{Tree: interval.NewSearchTree[*Span,int](compare)}
 _ = holder
}
`,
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
	var stdout, stderr bytes.Buffer
	if err := run([]string{"build", "."}, &stdout, &stderr); err != nil {
		t.Fatalf("build: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "• Model constructor invocations: 1") {
		t.Fatalf("generic imported constructor was not probed: %s", stdout.String())
	}
}

func TestBuildCompilesRoleDeclarationAndTransitionProbes(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.test/roles\n\ngo 1.25.0\n",
		"sample.go": `package sample
/* @== roles: {fresh, attached} */
type Item interface{}
type Span struct{}
/* @== roles: &Set {singular} */
type Set struct{}
/* @={N string} */
type Other struct{}

/* @-F():
 *   (?)pre-condition: set != nil
 */
func F(items []Item, set *Set) {
 /* @-F#Loop: loophead
  *   (=)role: item as *Span becomes fresh
  *   (=)role: item is attached
  */
	for _, item := range items {
		_ = item
	}
 /* @-F#Reference:
  *   (=)role: &set becomes singular
  */
	_ = set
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
	if err := run([]string{"build"}, &stdout, &stderr); err != nil {
		t.Fatalf("build role probes: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "meta build: 4 checked elements") ||
		!strings.Contains(stdout.String(), "• Conditions: 1") ||
		!strings.Contains(stdout.String(), "• Role transitions: 3") ||
		!strings.Contains(stdout.String(), "• Collection state operands: 0") {
		t.Fatalf("unexpected role transition count: %s", stdout.String())
	}
	firstLine := strings.SplitN(stdout.String(), "\n", 2)[0]
	if len(firstLine) > 60 {
		t.Fatalf("summary line has %d characters: %q", len(firstLine), firstLine)
	}
	if strings.Contains(stdout.String(), "• Other annotation items not checked:") {
		t.Fatalf("role transitions were counted as unchecked: %s", stdout.String())
	}
}

func TestBuildCompilerRejectsUnknownTransitionRole(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.test/unknownrole\n\ngo 1.25.0\n",
		"sample.go": `package sample
/* @== roles: {fresh} */
type Item interface{}
func F(item Item) {
 /* @-F#Check:
  *   (=)role: item is missing
  */
	_ = item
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
		t.Fatal("expected unknown role name to fail compilation")
	}
	if !strings.Contains(stderr.String(), "undefined: __metaTypeRoleSet0_missing") {
		t.Fatalf("unknown role was not rejected by the compiler: %s", stderr.String())
	}
}

func TestBuildRoleSelectorsAndDiagnosticLocations(t *testing.T) {
	dir := t.TempDir()
	source := `package sample
/* @== roles: {ready} */
type Item struct{}
type Box struct{ item *Item }
func F() {
 /* @-F#Check:
  *   (=)role: box.item is ready
  *   (=)role: box.item is missing
  */
 box := &Box{item: &Item{}}
 _ = box
}
`
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.test/roleselector\n\ngo 1.25.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "sample.go")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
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
		t.Fatal("expected unknown role name to fail compilation")
	}
	if !strings.Contains(stderr.String(), path+":8") || !strings.Contains(stderr.String(), "undefined: __metaTypeRoleSet0_missing") {
		t.Fatalf("diagnostic does not identify the second transition: %s", stderr.String())
	}
	if err := os.WriteFile(path, []byte(strings.Replace(source, "box.item is missing", "box.item is ready", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if err := run([]string{"build"}, &stdout, &stderr); err != nil {
		t.Fatalf("build role selector probes: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "• Role transitions: 2") {
		t.Fatalf("unexpected role transition count: %s", stdout.String())
	}
}

func TestBuildCompilesCollectionStateOperands(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.test/states\n\ngo 1.25.0\n",
		"sample.go": `package sample
type Node struct{}
/* @={N *Node}
 * @=[L *Node]
 */
type Set struct{}

/* @^goal: Complete
 *   (-)base: B => H
 *   (+)transition: T[1]
 *   (?)step step_1: H => T.0 => C
 *   (!)frame: H <= C
 */
func Complete() bool { return true }

func (set *Set) AddOne(node *Node) {
 /* @-Set.AddOne():
  *   (?)pre-condition[Complete: (!)H]: func() bool { return node != nil }
  *   (+)state[Complete: (+)T.0]: set.N ∪ node
  */
	_ = node
}

func (set *Set) AddSlice(nodes []*Node) {
 /* @-Set.AddSlice():
  *   (?)pre-condition: (func() bool { panic("not executed") })
  *   (+)state: set.N ∪ nodes
  */
	_ = nodes
}

func (set *Set) AddArray(nodes [2]*Node) {
 /* @-Set.AddArray():
  *   (+)state: set.N ∪ nodes
  */
	_ = nodes
}

func (set *Set) IntersectList(nodes []*Node) {
 /* @-Set.IntersectList():
  *   (+)state: set.L ∩ nodes
  */
	_ = nodes
}

func (set *Set) Return(node *Node) {
 /* @-Set.Return():
  *   (+)state: set.N ∪ node
  */
	return
}

func (set *Set) Indexed(node *Node) {
 sets := [1]*Set{set}
 _ = sets
 /* @-Set.Indexed#Check:
  *   (+)state: sets[0].N ∪ node
  */
 _ = node
}

func (set *Set) IndexedOperand(nodes []*Node) {
 /* @-Set.IndexedOperand#Check:
  *   (+)state: set.N ∪ nodes[0]
  */
 _ = nodes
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
	if err := run([]string{"build"}, &stdout, &stderr); err != nil {
		t.Fatalf("build state probes: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "meta build: 9 checked elements") ||
		!strings.Contains(stdout.String(), "• Conditions: 2") ||
		!strings.Contains(stdout.String(), "• Collection state operands: 7") {
		t.Fatalf("unexpected state probe count: %s", stdout.String())
	}
	if strings.Contains(stdout.String(), "• Other annotation items not checked:") {
		t.Fatalf("state operands were counted as unchecked: %s", stdout.String())
	}
}

func TestBuildCompilerRejectsIncompatibleCollectionStateOperand(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.test/invalidstate\n\ngo 1.25.0\n",
		"sample.go": `package sample
type Node struct{}
/* @={N *Node} */
type Set struct{}

func (set *Set) Add(value string) {
 /* @-Set.Add():
  *   (+)state[G: (+)T.0]: set.N ∪ value
  */
	_ = value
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
		t.Fatal("expected incompatible state operand to fail compilation")
	}
	if !strings.Contains(stderr.String(), filepath.Join(dir, "sample.go")+":8") ||
		!strings.Contains(stderr.String(), "cannot use value (variable of type string) as *Node value in map index") {
		t.Fatalf("incompatible state operand was not rejected by the compiler: %s", stderr.String())
	}
}

func TestBuildCollectionSelectorFromDependency(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.test/collections\n\ngo 1.25.0\n",
		"dep/dep.go": `package dep
/* @={N int}
 * @={Unused []int}
 */
type Set struct{}
/* @={broken */
type Unrelated struct{}
`,
		"sample.go": `package sample
import "example.test/collections/dep"
/* @-Check():
 *   (?)pre-condition: len(set.N) == 0
 */
func Check(set *dep.Set) {
 /* @-Check#Copy:
  *   (?)post-condition: len(copy.N) == 0
  */
 copy := set /* @= read */
 _ = copy
}
`,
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
	var stdout, stderr bytes.Buffer
	if err := run([]string{"build", "."}, &stdout, &stderr); err != nil {
		t.Fatalf("build cross-package collection: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "• Conditions: 2") {
		t.Fatalf("unexpected output: %s", stdout.String())
	}
}

func TestBuildDoesNotInjectUnusedCollectionFields(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.test/unusedcollection\n\ngo 1.25.0\n",
		"sample.go": `package sample
/* @={N int} */
type Set struct { value int }
var _ = Set{1}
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
	if err := run([]string{"build", "."}, &stdout, &stderr); err != nil {
		t.Fatalf("build with unused collection: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
}

func TestBuildReportsUnkeyedLiteralWithUsedCollection(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.test/unkeyedcollection\n\ngo 1.25.0\n",
		"sample.go": `package sample
/* @={N int} */
type Set struct { value int }
var _ = Set{1}
/* @-Check():
 *   (?)pre-condition: len(set.N) == 0
 */
func Check(set *Set) {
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
	if err := run([]string{"build", "."}, &stdout, &stderr); err == nil ||
		!strings.Contains(err.Error(), "NYI: synthetic collection field") {
		t.Fatalf("expected explicit NYI for affected unkeyed literal, got %v\nstderr: %s", err, stderr.String())
	}
}

func TestBuildLowersAbstractCollectionOperations(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.test/collectionops\n\ngo 1.25.0\n",
		"sample.go": `package sample
type Node struct{}
/* @={N *Node}
 * @=[L *Node]
 */
type Set struct{}
func compare(a, b *Node) int { if a == b { return 0 }; return 1 }
/* @-Set.Check():
 *   (?)pre-condition: set.N.containsEquivalent(node, compare)
 *   (?)pre-condition: len(set.N.sequence(compare)) >= 0
 *   (?)pre-condition: set.L.containsEquivalent(node, compare)
 *   (?)pre-condition: len(set.L.sequence(compare)) >= 0
 */
func (set *Set) Check(node *Node) {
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
	if err := run([]string{"build", "."}, &stdout, &stderr); err != nil {
		t.Fatalf("build abstract collection operations: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "• Conditions: 4") {
		t.Fatalf("unexpected output: %s", stdout.String())
	}
}

func TestBuildReportsOriginalConditionLocation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.test/invalid\n\ngo 1.25.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	source := "package sample\n/* @-F():\n *   (?)pre-condition: missing > 0\n */\nfunc F() { // comment\n}\n"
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
