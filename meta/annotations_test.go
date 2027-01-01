package main

import (
	"encoding/json"
	"go/ast"
	"reflect"
	"strings"
	"testing"
)

func roleTransitionData(transition roleTransition) roleTransition {
	transition.selector = nil
	transition.lineOffset = 0
	return transition
}

func TestAnnotations(t *testing.T) {
	tests := []struct {
		name string
		text string
		kind string
	}{
		{"collection", "/* @={I *Item}\n * @=[L int]\n */", "collection"},
		{"collection inline multiline close", "/* @={I *Item}\n * @=[L int] */", "collection"},
		{"collection inline", "/* @={I *Item} */", "collection"},
		{"type roles", "/* @== roles: {readable, writable} */", "role-declaration"},
		{"reference roles", "/* @== roles: &pkg.Node {readable,writable} */", "role-declaration"},
		{"empty roles", "/* @== roles: {} */", "role-declaration"},
		{"access", "/* @= read {readable, writable}, write {writable} */", "access"},
		{"access default", "/* @= read,write */", "access"},
		{"element bare", "/* @-Item.Link()*/", "element"},
		{"element method", "/* @-Class.Method()*/", "element"},
		{"element method trailing space", "/* @-Class.Method() */", "element"},
		{"element statement", "/* @-Function#Statement*/", "element"},
		{"element statement trailing space", "/* @-Function#Statement */", "element"},
		{"element keyword id", "/* @-PriceSpanSet.NewSpan#return */", "element"},
		{"element keyword id with label", "/* @-Function#return: call */", "element"},
		{"element arbitrary id", "/* @-Function#step-1 */", "element"},
		{"element qualified method", "/* @-pkg.Class.Method#return */", "element"},
		{"pointer receiver method", "/* @-(*pkg.Class).Method#return */", "element"},
		{"element statement call", "/* @-Function#Statement: call*/", "element"},
		{"element statement call trailing space", "/* @-Function#Statement: call */", "element"},
		{"element colon space", "/* @-Item.Link(): */", "element"},
		{"element colon two spaces", "/* @-Item.Link():  */", "element"},
		{"element multiline closing", "/* @-Item.Link() \n */", "element"},
		{"element labels", "/* @-Item.Link#Step: call, predicate*/", "element"},
		{"element state", "/* @-Set.Add#Step: call\n *   (?)pre-condition[T: (!)H]: x != nil\n *   (+)state: set.N ∪ x\n */", "element"},
		{"indexed state selector", "/* @-Set.Add#Step:\n *   (+)state: sets[index[0]].N ∪ x\n */", "element"},
		{"state selector string bracket", "/* @-Set.Add#Step:\n *   (+)state: sets[\"]\"].N ∪ x\n */", "element"},
		{"state selector string operator", "/* @-Set.Add#Step:\n *   (+)state: sets[\" ∪ \"].N ∪ x\n */", "element"},
		{"state multiplication", "/* @-Set.Add#Step:\n *   (+)state: set.N ∪ x * y\n */", "element"},
		{"state unresolved generic syntax", "/* @-Set.Add#Step:\n *   (+)state: set.N ∪ f[A, B]\n */", "element"},
		{"element inline alias", "/* @-F(): alias func F() int { return 1 } */", "element"},
		{"data model", "/* @+Tree: data-model\n *   (=)binding: interval.Tree[*Span,int]\n */", "summary"},
		{"constructor", "/* @+Tree: constructor\n *   (=)binding: pkg.NewTree\n *   (=)binding: initializer\n */", "summary"},
		{"accessor", "/* @+Tree: accessor */", "summary"},
		{"modification", "/* @+Tree: modification\n *   (=)binding: Put\n *   (?)pre-condition: a < b\n *   (=)role: &receiver is mutable\n */", "summary"},
		{"role parameter", "/* @-F#X:\n *   (=)role: p *Node is mutable\n */", "element"},
		{"role variable declaration", "/* @-F#X:\n *   (=)role: var p *Node is mutable\n */", "element"},
		{"role short declaration", "/* @-F#X:\n *   (=)role: p := new(Node) is mutable\n */", "element"},
		{"reference role composite type", "/* @== roles: &struct{ X int } {r} */", "role-declaration"},
		{"empty binding", "/* @+Tree: accessor\n *   (=)binding: \n */", "summary"},
		{"binding inline close", "/* @+Tree: constructor\n *   (=)binding: pkg.New() */", "summary"},
		{"goal", "/* @^goal: TUS <=> {X, Y} */", "goal"},
		{"goal unicode", "/* @^goal: α */", "goal"},
		{"goal without closing space", "/* @^goal: G*/", "goal"},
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
		{"old immutable", "/* @== immutable */"},
		{"old interface", "/* @== under PriceScope */"},
		{"role trailing comma", "/* @== roles: {a,} */"},
		{"role invalid name", "/* @== roles: {a,  b} */"},
		{"role missing type", "/* @== roles: & {a} */"},
		{"access empty list", "/* @= read {} */"},
		{"access bad separator", "/* @= read {a},  write */"},
		{"access missing read", "/* @= write {a} */"},
		{"role selector call", "/* @-F#X:\n *   (=)role: f().x is live\n */"},
		{"role missing name", "/* @-F#X:\n *   (=)role: x is \n */"},
		{"binding after invariant", "/* @+Tree: constructor\n *   (?)pre-condition: true\n *   (=)binding: initializer\n */"},
		{"binding with argument", "/* @+Tree: constructor\n *   (=)binding: pkg.New(x)\n */"},
		{"qualified summary name", "/* @+pkg.Tree: data-model */"},
		{"old function signature", "/* @-Class.Method(a int)#return */"},
		{"old inline model", "/* @-F#return: model{x as New()} */"},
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
		{"old state syntax", "/* @-F#X:\n *   (+)state[set.S]: ∪ x\n */"},
		{"old induction atom", "/* @-F#X:\n *   (?)pre-condition[G]: true\n */"},
		{"state missing transition mode", "/* @-F#X:\n *   (+)state[G: T.0]: set.S ∪ x\n */"},
		{"state wrong transition mode", "/* @-F#X:\n *   (+)state[G: (?)T.0]: set.S ∪ x\n */"},
		{"state missing transition index", "/* @-F#X:\n *   (+)state[G: (+)T]: set.S ∪ x\n */"},
		{"state invalid transition index", "/* @-F#X:\n *   (+)state[G: (+)T.01]: set.S ∪ x\n */"},
		{"state unary dereference", "/* @-F#X:\n *   (+)state: set.S ∪ *x\n */"},
		{"state named composite literal", "/* @-F#X:\n *   (+)state: set.S ∪ Item{}\n */"},
		{"state selector composite literal", "/* @-F#X:\n *   (+)state: sets[Key{}].S ∪ x\n */"},
		{"state slice literal", "/* @-F#X:\n *   (+)state: set.S ∪ []*Item{x}\n */"},
		{"state type assertion", "/* @-F#X:\n *   (+)state: set.S ∪ x.(*Item)\n */"},
		{"state anonymous function", "/* @-F#X:\n *   (+)state: set.S ∪ func() bool { return true }\n */"},
		{"state unqualified", "/* @-F#X:\n *   (+)state: S ∪ x\n */"},
		{"state selector call", "/* @-F#X:\n *   (+)state: f().S ∪ x\n */"},
		{"state invalid operand", "/* @-F#X:\n *   (+)state: set.S ∪ x +\n */"},
		{"state model call", "/* @-F#X:\n *   (+)state: set.S ∪ @M()\n */"},
		{"state call", "/* @-F#X:\n *   (+)state: set.S ∪ f(x)\n */"},
		{"state conversion", "/* @-F#X:\n *   (+)state: set.S ∪ T(x)\n */"},
		{"state nested call", "/* @-F#X:\n *   (+)state: set.S ∪ x[f()]\n */"},
		{"state assignment", "/* @-F#X:\n *   (+)state: set.S ∪ func() int { x = 1; return x }\n */"},
		{"state projection", "/* @-F#X:\n *   (+)state: set.S ∪ x.{model}\n */"},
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
	a, err := parseAnnotation("/* @-Set.Add#Step: call\n *   (?)pre-condition[G: (!)H.0]: x != nil\n *   (+)state[G: (+)T.1]: set.N \\ x\n */")
	if err != nil {
		t.Fatal(err)
	}
	if a.Tag != "Set.Add#Step" || len(a.Invariants) != 1 || a.Invariants[0].Goal != "G" ||
		!reflect.DeepEqual(a.Invariants[0].Atom, &inductionAtom{Mode: "(!)", Tag: "H", Index: "0"}) ||
		len(a.States) != 1 || !reflect.DeepEqual(a.States[0].Transition, &stateTransition{Goal: "G", Tag: "T", Index: "1"}) ||
		a.States[0].Collection != "set.N" || a.States[0].Operator != `\` || a.States[0].Operand != "x" {
		t.Fatalf("incorrect parsed annotation: %+v", a)
	}
}

func TestSubgoalBindings(t *testing.T) {
	text := "/* @-F#X:\n" +
		" *   (?)pre-condition[G: (+)T.0]: P(x)\n" +
		" *      (+)attach A giving {P, pkg.Q}\n" +
		" *      (+)attach B\n" +
		" *   (?)pre-condition[A: (-)B]: true\n" +
		" *      (-)taking {P}\n" +
		" *   (?)post-condition[A: (?)C]: P(x)\n" +
		" *      (+)giving {P}\n" +
		" *      (+)detach B taking {pkg.Q}\n */"
	want := [][]subgoalBinding{
		{{Kind: "attach", Goal: "A", Predicates: []string{"P", "pkg.Q"}}, {Kind: "attach", Goal: "B"}},
		{{Kind: "taking", Predicates: []string{"P"}}},
		{{Kind: "giving", Predicates: []string{"P"}}, {Kind: "detach", Goal: "B", Predicates: []string{"pkg.Q"}}},
	}
	for _, ending := range []string{"\n", "\r\n"} {
		a, err := parseAnnotation(strings.ReplaceAll(text, "\n", ending))
		if err != nil {
			t.Fatal(err)
		}
		if len(a.Invariants) != len(want) {
			t.Fatalf("invariants = %+v", a.Invariants)
		}
		for i, bindings := range want {
			if !reflect.DeepEqual(a.Invariants[i].SubgoalBindings, bindings) {
				t.Fatalf("bindings[%d] = %+v, want %+v", i, a.Invariants[i].SubgoalBindings, bindings)
			}
		}
	}
	summary := "/* @+T: accessor\n *   (?)pre-condition: true\n *      (+)giving {P} */"
	if _, err := parseAnnotation(summary); err != nil {
		t.Fatalf("summary inline close: %v", err)
	}
}

func TestInvalidSubgoalBindings(t *testing.T) {
	condition := " *   (?)pre-condition: true\n"
	for name, detail := range map[string]string{
		"missing condition": " *      (+)giving {P}\n",
		"after role":        " *   (=)role: x is ready\n *      (+)giving {P}\n",
		"too little indent": condition + " *     (+)giving {P}\n",
		"too much indent":   condition + " *        (+)giving {P}\n",
		"empty predicates":  condition + " *      (+)giving {}\n",
		"bad separator":     condition + " *      (+)giving {P,Q}\n",
		"missing goal":      condition + " *      (+)detach taking {P}\n",
		"missing close":     condition + " *      (+)attach A giving {P\n",
		"mixed groups":      condition + " *      (+)attach A\n *      (+)giving {P}\n",
		"repeated base":     condition + " *      (-)taking {P}\n *      (-)taking {Q}\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseAnnotation("/* @-F#X:\n" + detail + " */"); err == nil {
				t.Fatal("expected syntax error")
			}
		})
	}
}

func TestInductionSchemeText(t *testing.T) {
	want := []string{
		"(-)base: B => H",
		"(+)transition: T[6]",
		"(?)step input: H => sequence(T.0, T.1, cases[must](T.2, T.3), T.4, cases[may](T.5)) => C",
		"(?)step proxy: H => cases[may](sequence(T.0, cases[must](T.1, T.2))) => C",
		"future or malformed scheme expression",
	}
	a, err := parseAnnotation("/* @^goal: G\n *   " + strings.Join(want, "\n *   ") + "\n */")
	if err != nil || !reflect.DeepEqual(a.Scheme, want) {
		t.Fatalf("scheme = %q, error = %v; want %q", a.Scheme, err, want)
	}
	for _, text := range []string{
		"/* @^goal: G\n *   \n */",
		"/* @^goal: G\n *  (?)step x: H => T.0 => C\n */",
	} {
		if _, err := parseAnnotation(text); err == nil {
			t.Fatalf("expected a structural error for %q", text)
		}
	}
}

func TestRoleTransitionForms(t *testing.T) {
	tests := []struct {
		text string
		want roleTransition
	}{
		{"x is ready", roleTransition{Variable: "x", Verb: "is", Role: "ready"}},
		{"&x becomes ready", roleTransition{Reference: true, Variable: "x", Verb: "becomes", Role: "ready"}},
		{"x as *pkg.Node is ready", roleTransition{Variable: "x", TypeCondition: "*pkg.Node", Verb: "is", Role: "ready"}},
		{"p.child as pkg.Box[*Node, int] becomes ready", roleTransition{Variable: "p.child", TypeCondition: "pkg.Box[*Node, int]", Verb: "becomes", Role: "ready"}},
		{`var x = " is "` + " becomes ready", roleTransition{Variable: `var x = " is "`, Verb: "becomes", Role: "ready"}},
		{`var x = " as "` + " as *Node is ready", roleTransition{Variable: `var x = " as "`, TypeCondition: "*Node", Verb: "is", Role: "ready"}},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			got, err := parseRoleTransition(tt.text)
			if err != nil || roleTransitionData(got) != tt.want {
				t.Fatalf("transition = %+v, error = %v; want %+v", got, err, tt.want)
			}
		})
	}
	for _, text := range []string{
		"x as * is ready",
		"x  becomes ready",
		"x as  *Node is ready",
		"x as *Node will ready",
		"x as *Node is",
		"f().x as *Node becomes ready",
	} {
		t.Run(text, func(t *testing.T) {
			if _, err := parseRoleTransition(text); err == nil {
				t.Fatal("expected syntax error")
			}
		})
	}
}

func TestParsedRolesBindingsAndGoal(t *testing.T) {
	a, err := parseAnnotation("/* @+Tree: modification\n *   (=)binding: Put\n *   (=)binding: pkg.Tree.Add\n *   (=)role: &p.child is ready\n *   (?)pre-condition: true\n */")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.Bindings, []string{"Put", "pkg.Tree.Add"}) || len(a.Invariants) != 2 ||
		a.Invariants[0].Transition == nil || roleTransitionData(*a.Invariants[0].Transition) != (roleTransition{Reference: true, Variable: "p.child", Verb: "is", Role: "ready"}) ||
		a.Invariants[1].Expression != "true" {
		t.Fatalf("summary = %+v", a)
	}
	a, err = parseAnnotation("/* @== roles: &pkg.T {ready,done} */")
	if err != nil || a.Roles == nil || a.Roles.ReferenceType != "pkg.T" || !reflect.DeepEqual(a.Roles.Names, []string{"ready", "done"}) {
		t.Fatalf("roles = %+v, error = %v", a.Roles, err)
	}
	a, err = parseAnnotation("/* @= read {ready, done}, write {ready} */")
	if err != nil || a.Access == nil || a.Access.Write == nil ||
		!reflect.DeepEqual(a.Access.Read.Roles, []string{"ready", "done"}) ||
		!reflect.DeepEqual(a.Access.Write.Roles, []string{"ready"}) {
		t.Fatalf("access = %+v, error = %v", a.Access, err)
	}
	a, err = parseAnnotation("/* @^goal: TUS <=> {X, Y} */")
	if err != nil {
		t.Fatal(err)
	}
	if a.Goal != "TUS" || len(a.Equivalence) != 2 || a.Equivalence[0] != "X" || a.Equivalence[1] != "Y" {
		t.Fatalf("goal = %+v", a)
	}
}

func TestParsedRoleSelectorStructure(t *testing.T) {
	a, err := parseAnnotation("/* @-F#X:\n *   (=)role: &p becomes usable\n *   (=)role: p.child as *Node is ready\n */")
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Invariants) != 2 || a.Invariants[1].Transition == nil {
		t.Fatalf("role transitions = %+v", a.Invariants)
	}
	transition := a.Invariants[1].Transition
	selector, ok := transition.selector.(*ast.SelectorExpr)
	if !ok {
		t.Fatalf("selector = %T, want a Go selector", transition.selector)
	}
	base, ok := selector.X.(*ast.Ident)
	if !ok || base.Name != "p" || selector.Sel.Name != "child" || transition.lineOffset != 2 {
		t.Fatalf("selector = %#v, line offset = %d", selector, transition.lineOffset)
	}
	data, err := json.Marshal(transition)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), `{"variable":"p.child","type_condition":"*Node","verb":"is","role":"ready"}`; got != want {
		t.Fatalf("JSON = %s, want %s", got, want)
	}
}

func TestRewriteExtensions(t *testing.T) {
	input := `x.{model}.field == ".{model}" && y.{model} != nil // z.{model}`
	want := `x.__meta_model.field == ".{model}" && y.__meta_model != nil // z.{model}`
	if got := rewriteExtensions(input); got != want {
		t.Fatalf("rewrite = %q, want %q", got, want)
	}
}
