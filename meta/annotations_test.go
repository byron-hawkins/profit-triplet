package main

import "testing"

func TestAnnotations(t *testing.T) {
	tests := []struct {
		name string
		text string
		kind string
	}{
		{"collection", "/* @={I *Item}\n * @=[L int]\n */", "collection"},
		{"collection inline multiline close", "/* @={I *Item}\n * @=[L int] */", "collection"},
		{"collection inline", "/* @={I *Item} */", "collection"},
		{"field immutable", "/* @== immutable */", "collection-model"},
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
		{"data model", "/* @+interval.Tree[*Span,int]: data-model */", "summary"},
		{"constructor", "/* @+interval.Tree[*Span,int]: constructor */", "summary"},
		{"accessor", "/* @+interval.Tree[*Span,int]: accessor */", "summary"},
		{"modification", "/* @+interval.Tree[*Span,int]: modification\n *   (?)pre-condition: a < b\n */", "summary"},
		{"goal", "/* @^goal: TUS <=> {X, Y} */", "goal"},
		{"goal unicode", "/* @^goal: α */", "goal"},
		{"inline model", "/* @-F#return: model{fresh.tree as NewSpanSet()} */", "element"},
		{"model list", "/* @-F#X: call\n * model{x[0] as New(f(1), T(2))}\n * model{y as NewOther()}\n *   (?)pre-condition: x.{model}.field > 0\n */", "element"},
		{"model separator in string", `/* @-F#X: model{x[" as "] as New(" as ")} */`, "element"},
		{"summary newline close", "/* @+T: accessor \n */", "summary"},
		{"projection in string", `/* @-F#X: alias x == ".{model}" */`, "element"},
		{"inline multiline close", "/* @+T: accessor\n *   (?)pre-condition: x > 0 */", "summary"},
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
		{"multiline collection wrong close", "/* @={I *Item}\n * @=[L int]*/"},
		{"invalid qualifier", "/* @== immutable under I */"},
		{"old field instantiation", "/* @== ItemSet as N under PriceScope */"},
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
		{"state call", "/* @-F#X:\n *   (+)state[S]: ∪ f(x)\n */"},
		{"state conversion", "/* @-F#X:\n *   (+)state[S]: ∪ T(x)\n */"},
		{"state nested call", "/* @-F#X:\n *   (+)state[S]: ∪ x[f()]\n */"},
		{"state assignment", "/* @-F#X:\n *   (+)state[S]: ∪ func() int { x = 1; return x }\n */"},
		{"state projection", "/* @-F#X:\n *   (+)state[S]: ∪ x.{model}\n */"},
		{"model source call", "/* @-F#X: model{f() as New()} */"},
		{"model selector constructor", "/* @-F#X: model{x as obj.New()} */"},
		{"model noncall constructor", "/* @-F#X: model{x as New} */"},
		{"model no separator", "/* @-F#X: model{x New()} */"},
		{"model after invariant", "/* @-F#X:\n *   (?)pre-condition: true\n * model{x as New()}\n */"},
		{"model line trailing space", "/* @-F#X:\n * model{x as New()} \n * model{y as New()}\n */"},
		{"goal brackets", "/* @^goal: [TUS] */"},
		{"goal missing space", "/* @^goal:TUS */"},
		{"goal extra space", "/* @^goal: TUS  */"},
		{"goal invalid equivalence", "/* @^goal: TUS <=> {X,  Y} */"},
		{"old data model", "/* @+T: data-model ItemSet []V */"},
		{"old summary", "/* @+T.F(): alias F() */"},
		{"old model call", "/* @-F#X: alias @M(x) */"},
		{"old substitution", "/* @-F#X: alias F()\n *   %values[0]:\n *   %x int: 1\n */"},
		{"wrong indentation", "/* @-F#X:\n * (?)pre-condition: true\n */"},
		{"old abstract model", "/* @^M(x int):\nreturn true\n */"},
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

func TestParsedModelAndGoal(t *testing.T) {
	a, err := parseAnnotation("/* @-F#X: model{fresh.tree as NewSpanSet()}\n * model{x as New(f(1))}\n */")
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Models) != 2 || a.Models[0] != (modelBinding{"fresh.tree", "NewSpanSet()"}) ||
		a.Models[1] != (modelBinding{"x", "New(f(1))"}) {
		t.Fatalf("models = %+v", a.Models)
	}
	a, err = parseAnnotation("/* @^goal: TUS <=> {X, Y} */")
	if err != nil {
		t.Fatal(err)
	}
	if a.Goal != "TUS" || len(a.Equivalence) != 2 || a.Equivalence[0] != "X" || a.Equivalence[1] != "Y" {
		t.Fatalf("goal = %+v", a)
	}
}

func TestRewriteExtensions(t *testing.T) {
	input := `x.{model}.field == ".{model}" && y.{model} != nil // z.{model}`
	want := `x.__meta_model.field == ".{model}" && y.__meta_model != nil // z.{model}`
	if got := rewriteExtensions(input); got != want {
		t.Fatalf("rewrite = %q, want %q", got, want)
	}
}
