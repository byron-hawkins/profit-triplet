package main

import (
	"strings"
	"testing"
)

func TestAnnotations(t *testing.T) {
	tests := []struct {
		name string
		text string
		kind string
	}{
		{"collection", "/* @={I *Item}\n * @=[L int]\n */", "collection"},
		{"collection inline", "/* @={I *Item} */", "collection"},
		{"field immutable", "/* @== immutable */", "collection-model"},
		{"field instantiation", "/* @== ItemSet as N under PriceScope */", "collection-model"},
		{"field interface", "/* @== under PriceScope */", "collection-model"},
		{"element bare", "/* @-Item.Link()*/", "element"},
		{"element method", "/* @-Class.Method()*/", "element"},
		{"element method trailing space", "/* @-Class.Method() */", "element"},
		{"element statement", "/* @-Function#Statement*/", "element"},
		{"element statement trailing space", "/* @-Function#Statement */", "element"},
		{"element keyword id", "/* @-PriceSpanSet.NewSpan#return */", "element"},
		{"element keyword id with label", "/* @-Function#return: call */", "element"},
		{"element arbitrary id", "/* @-Function#step-1 */", "element"},
		{"element signature with spaces", "/* @-Class.Method(a int, b int)#return */", "element"},
		{"element statement call", "/* @-Function#Statement: call*/", "element"},
		{"element statement call trailing space", "/* @-Function#Statement: call */", "element"},
		{"element colon space", "/* @-Item.Link(): */", "element"},
		{"element colon two spaces", "/* @-Item.Link():  */", "element"},
		{"element multiline closing", "/* @-Item.Link() \n */", "element"},
		{"element labels", "/* @-Item.Link#Step: call, predicate*/", "element"},
		{"element state", "/* @-Set.Add#Step: call\n *   (?)pre-condition[T]: x != nil\n *   (+)state[N]: ∪ x\n */", "element"},
		{"element inline alias", "/* @-F(): alias func F() int { return 1 } */", "element"},
		{"data model", "/* @+interval.Tree[V,R]: data-model ItemSet []V */", "data-model"},
		{"summary", "/* @+interval.Tree[V,R].Find(a R, b R):\n *   alias func (t *Tree[V,R]) Find(a, b R) (V, bool) { return nil, false }\n *   (?)pre-condition: a < b\n */", "summary"},
		{"abstract model", "/* @^Name[T](node *Node, xs []Item) <=> {X,Y}:\nreturn @Other(node) && len(xs) > 0\n */", "abstract-model"},
		{"separately typed parameters", "/* @^foo(a int, b int):\nreturn a == b\n*/", "abstract-model"},
		{"grouped parameters", "/* @^foo(a, b int):\nreturn a == b\n */", "abstract-model"},
		{"abstract expression", "/* @^Name(x int):\nx > 0\n*/", "abstract-model"},
		{"quoted extension", "/* @^Name(x string):\nx == \"@literal\"\n*/", "abstract-model"},
		{"unicode identifiers", "/* @^Δ[α](π int):\nreturn @Έλεγχος(π)\n*/", "abstract-model"},
		{"comment marker string", "/* @^Name(x string):\nx == \"/*\"\n*/", "abstract-model"},
		{"substitution", "/* @+T.F(): alias func F() int { return %x }\n *   %values[0]:\n *   %x int: 1\n *     (?)pre-condition: true\n */", "summary"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAnnotation(tt.text)
			if err != nil {
				t.Fatal(err)
			}
			if got.Kind != tt.kind {
				t.Fatalf("kind = %q, want %q", got.Kind, tt.kind)
			}
		})
	}
}

func TestInvalidAnnotations(t *testing.T) {
	tests := []struct {
		name, text string
	}{
		{"collection missing brace", "/* @={I *Item */"},
		{"collection on same line", "/* @={I *Item} @={J *Item} */"},
		{"collection wrong close", "/* @={I *Item}*/"},
		{"invalid qualifier", "/* @== immutable under I */"},
		{"element method extra space", "/* @-Class.Method()  */"},
		{"element statement dot and trailing space", "/* @-Function.Statement */"},
		{"element statement dot", "/* @-Function.Statement*/"},
		{"element statement call dot and trailing space", "/* @-Function.Statement: call */"},
		{"element statement call dot", "/* @-Function.Statement: call*/"},
		{"element statement call extra space", "/* @-Function#Statement: call  */"},
		{"element empty id", "/* @-Function# */"},
		{"element id containing space", "/* @-Function#return value */"},
		{"element id containing tab", "/* @-Function#return\tvalue */"},
		{"element invalid label", "/* @-F#X: mystery*/"},
		{"state malformed", "/* @-F#X:\n *   (+)state[S] ∪ x\n */"},
		{"state invalid operand", "/* @-F#X:\n *   (+)state[S]: ∪ x +\n */"},
		{"state model call", "/* @-F#X:\n *   (+)state[S]: ∪ @M()\n */"},
		{"wrong indentation", "/* @-F#X:\n * (?)pre-condition: true\n */"},
		{"bad body", "/* @^M(x int):\nif x {\n */"},
		{"invalid model call", "/* @^M(x int):\nreturn @M\n */"},
		{"bad model header", "/* @^M(x int)\nreturn true\n */"},
		{"trailing untyped parameter", "/* @^foo(a int, b):\nreturn true\n */"},
		{"all untyped parameters", "/* @^foo(a, b):\nreturn true\n */"},
		{"bad parameter separator", "/* @^foo(a,b int):\nreturn true\n */"},
		{"invalid parameter type", "/* @^foo(a, b int +):\nreturn true\n */"},
		{"empty substitution", "/* @+T.F(): alias F()\n *   %values[1]:\n */"},
		{"unknown annotation", "/* @? hello */"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parseAnnotation(tt.text); err == nil {
				t.Fatal("expected syntax error")
			}
		})
	}
}

func TestParsedDetails(t *testing.T) {
	a, err := parseAnnotation("/* @-Set.Add#Step: call\n *   (?)pre-condition[G]: x != nil\n *   (+)state[N]: \\ x\n */")
	if err != nil {
		t.Fatal(err)
	}
	if a.Tag != "Set.Add#Step" || len(a.Invariants) != 1 || a.Invariants[0].Goal != "G" ||
		len(a.States) != 1 || a.States[0].Operator != `\` || a.States[0].Operand != "x" {
		t.Fatalf("incorrect parsed annotation: %+v", a)
	}
}

func TestParsedModelAndCollectionQualifiers(t *testing.T) {
	a, err := parseAnnotation("/* @^Name[T](node *Node, xs []Item):\nreturn true\n*/")
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Parameters) != 2 || a.Parameters[0] != (parameter{"node", "*Node"}) ||
		a.Parameters[1] != (parameter{"xs", "[]Item"}) {
		t.Fatalf("parameters = %+v", a.Parameters)
	}
	a, err = parseAnnotation("/* @== ItemSet as N under PriceScope */")
	if err != nil {
		t.Fatal(err)
	}
	if a.Qualifiers == nil || a.Qualifiers.DataModel != "ItemSet" ||
		a.Qualifiers.Collection != "N" || a.Qualifiers.Interface != "PriceScope" {
		t.Fatalf("qualifiers = %+v", a.Qualifiers)
	}
}

func TestParsedGroupedParameterTypes(t *testing.T) {
	a, err := parseAnnotation("/* @^foo(a, b int, c string, d, e Pair[int, string]):\nreturn true\n*/")
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Parameters) != 5 || a.Parameters[0] != (parameter{"a", "int"}) ||
		a.Parameters[1] != (parameter{"b", "int"}) || a.Parameters[2] != (parameter{"c", "string"}) ||
		a.Parameters[3] != (parameter{"d", "Pair[int, string]"}) ||
		a.Parameters[4] != (parameter{"e", "Pair[int, string]"}) {
		t.Fatalf("parameters = %+v", a.Parameters)
	}
}

func TestRewriteExtensions(t *testing.T) {
	input := `@M("%x", "@not-a-call", %x) // @comment` + "\n"
	got := rewriteExtensions(input)
	if !strings.Contains(got, `M("%x", "@not-a-call", x) // @comment`) {
		t.Fatalf("rewrote literals or comment: %q", got)
	}
	if got := rewriteExtensions(`return @M(a %b, %x)`); got != `return M(a %b, x)` {
		t.Fatalf("rewrote modulo operator: %q", got)
	}
	if got := rewriteExtensions(`return %π`); got != `return π` {
		t.Fatalf("did not rewrite unicode variable: %q", got)
	}
}
