
# Symbolic annotation semantics

Annotation syntax defined in symbolic-abstraction.bnf is complemented here with partial prose
descriptions of **global constraints**, along with **annotation semantics** for certain BNF
elements where the intention may not be easily inferred from content.

## Global constraints

- A `data-model` provides a simplified, black-box implementation of a more complex type, usually
  imported from an external package. Analysis should never make any effort of any kind to compare
  behavior of the proposed model with the imported original (the `MT` for "modeled type"). Every
  member of the `data-model` (`DM`) is considered precisely and unquestionably correct by contract.
  - Issues may be raised during analysis where it cannot deterministically continue because of an
    ambuiguity, self-contradiction or incongruence between the `MT` and `DM`.
  - Resolution of `DM` members is to be performed on the basis of names and types (as specified
    elsewhere on a case-by-case basis). Actual content found in the `MT`, or any size and shape
    factors such as fixed array lengths, are to be ignored as if never observed.
- When analysis reaches a `DM` constructor or method, it proceeds no further into analysis of the
  corresponding `MT` implementation, instead proceeding into the `DM` replacement, even where:
  - side effects of the `MT` implementation reach beyond the `MT` data members.
  - global program behavior is affected by the `MT` implementation, such as `os.Exit()` or `panic()`
- Where analysis can potentially encounter a scenario involving a `data-model` that would likely or
  certainly result in failure to proceed, it is not permitted to raise an issue. Instead, analysis
  should proceed blindly, knowing that blocking conditions are possible, but raising an issue only
  when an actual blocking condition prevents analysis progress on a concrete program instance.

## Annotation semantics

Some individual annotations and their components require semantic specification along with detailed
constraints. Listed in symbolic-abstraction.bnf as an import of this file, semantics for each such
annotation are outlined as level 3 markdown topics.

### <role-declaration-annotation> Role declaration

**Semantics**

Associates a set of role names with a golang type, with two unrelated forms:
- top-annotation is allowed only above the associated golang type declaration; contains no reference type
- free-annotation must be followed by a blank line, and must name a reference type
A <role-declaration-annotation> is unique per style per golang type; if multiple annotations of the same
style apply to the same golang type, raise analysis error.
- a type alias is resolved directly to the original type (recursively) as syntactic sugar

### <role-declaration-list> Role declaration list

**Semantics**

A comma-separated list of role names having two distinct forms:
- type-style: associated with the top-annotated golang type `T` (hence specifying no type internally),
  where every pointer `T*` bears exactly one role at any given code location
  - access rules for each field must be specified with an <access-annotation>
- reference-style: associated with the internally specified type `T`, where every local and global
  pointer-typed variable `T*` in compilation scope bears exactly one role at any given code location
  - each local or global variable declaration of type `T*` must have an <access-annotation>
  - notice that a struct field cannot itself carry a reference-style role (inapplicable semantics)
    - a local or global pointer having a struct field as target can have a reference-style role
Additional interpretation points:
- Ambiguity in role, for example at a control flow junction where role changed on a proper subset of
  multiple incoming paths, result in analysis failure.
- Tacitly included in every role declaration are the following two built-in roles:
  - undefined (the default role, applicable prior to any implicit or explicit role assignment)
  - zombie (terminal role, permitting no further role transitions)

### <access-annotation>

**Semantics**

Associates access constraints (see semantics below) with all variable introductions `VI` occurring
in the right-annotated line, provided they are of the same type (or raise analysis error), where
`VI` exclusively consists of struct fields, local variables and global variables.

### <access-constraint-list> Access constraints

**Semantics**

A comma-separated list of role names indicating eligibility of the right-annotated `VI` for a subset of
possible semantic effects. Semantics differ between role declaration styles:
- **type-style role:** In any expression where `VI` is accessed through a pointer:
  1. take role `R` from the pointer through which `VI` is accessed
  2. identify effect type(s) `E` on `VI` as either "read", "write" or both (according to golang semantics)
     - ignore effects on any pointer `p` to `VI`, such as assignment pointing `p` to some other instance
     - observable effects differ by the type of VI:
       - struct: observe only direct members of `VI`, and where that member is a pointer:
         - observe assignment to the pointer as a write access
         - observe any kind of dereference as simply a read access
       - pointer-to-field: observe assignment `*VI = ...` as a write, and any other access as a read
       - collection: observe any membership change (including overwrite) as write, and other access as read
       - primitive: observe only the internal value of VI
  3. if for any member of `E`, its constraint list on `VI` does not contain `R`, raise analysis error
- **reference-style role:** For each access to pointer `VI*`, including within an initialization:
  1. take role `R` from the `VI*`
  2. identify effect type(s) `E` on `VI*` as either "read", "write" or both (according to golang semantics)
     - ignore effects on any members of type `VI` reachable through this `VI*`
     - observe only effects on `VI*` itself, such as pointing `VI*` to some other `VI` instance
  3. if for any member of `E`, its constraint list on `VI*` does not contain `R`, raise analysis error
Additional interpretation points:
- where `VI` is accessed through an instance variable (i.e., not a pointer), no role association occurs
- where a particular annotation names an effect type but specifies no list of roles, it tacitly includes
  all declared roles, excluding the two built-in roles "undefined" and "zombie".
- where an effect type is elided, it implicitly admits no roles

### <role-transition> Role transition

**Semantics**

Immediate application on the annotated <go-value-selector> establishes its <role-name>.
- refer to the <go-value-selector> as `RAV`
- where `RAV` is composed of one or more dot-dereferences, `RAV.I` refers to the base identifier, e.g.,
  when `RAV` is `foo.bar.zot`, `RAV.I` is just `foo`; otherwise `RAV.I` is synonymous with `RAV`.
- application takes two forms:
  - active form `<go-value-selector> becomes <role-name>` explicitly changes the <role-name> of the RAV
  - passive form `<go-value-selector> is <role-name>` requires confirmation that the RAV  has <role-name>
Conditional application may be requested by <maybe-role-condition>, in which case analysis must first
determine whether the condition is met, and then ignore the entire <role-transition> if it is not met.
- `I as T`: a type condition which holds where expression `_, ok := i.(T)` yields `ok` on some `var i I`
  - if expression `i.(T)` is not valid golang, then `I as T` is likewise not a valid condition
- a conditional role that holds should be associated with the RAV just like as unconditional role,
  but with the additional association of the condition, such that:
  - if any later conversion eliminates all alternative conditions, the role becomes unconditionally
    associated with the conversion destination
    - example: in `t, ok := i.(T)` with `ok`, whatever role was conditionally associated to `i` becomes an
      unconditional role of `t` (but without `ok`, no assosiation was ever made, so nothing would transfer)
    - later explicit conditions may overwrite prior associated conditions
    - later role evaluation may access a conditioanlly associated role by way of an equivalent condition
  - assignment of `i` to `j` of the same or differing interface type transfers the conditional association
- conversely, a conversion of a variable having an unconditional role to an interface should retain that
  role and additionally associate a condition that the original type holds
  - example: in `var i I = t` for some `var t T` having an unconditional role, `i` retains that role
    together with a condition that `_, ok := i.(T)` (still) yields `ok`
Where a sequence of <role-transition> occur in an <element-annotation>, immediate application follows lexical
order, and the sequence is temporally designated to occur prior to semantic effects within the annotated line.
- in the special case of an RAV whose initial identifier `RAV.I` is delcarative
  - role application occurs after `RAV.I` has entered scope.
  - an initial write is always allowed, even where a read-only role is explicitly applied
- annotation form determines how the role is applied:
  - where `&v` is specified, the role applies to the RAV pointer itself
  - otherwise the role applies to any direct (non-transitive) access through the RAV pointer
Beyond the annotated line, further role propagation may occur tacitly at dataflow transitions:
- role style determines semantics for function receiver and parameters:
  - type-style: a callee defined within compilation scope must explicitly specify a role for any receiver or
    parameter bringing a role from the call site, and that role must match the RAV at the call site
  - reference-style: role is sticky for arguments and receiver of a call to a function defined within
    compilation scope; raise analysis error if a conflicting role is explicitly defined by the callee
- at an assignment where an RAV is the destination:
  - if the source operand is an address-taken expression on a non-pointer variable, role is sticky
  - for a pointer source operand, its role must already match the RAV
- at an assignment where an RAV is the source:
  - if the destination is a freshly declared pointer (by default having role "undefined"), role is sticky
  - a pointer destination having a role must already match the RAV
- a pointer declared in a loop ar in its head is evaluated per iteration, as if the loop were unrolled
- any possible conflict between incoming role application resullts in analysis error, including:
  - conflict between explicit and implicit roles
  - conflict between multiple implicit roles
- access rules are sticky and progressively applied across all implicit role transitions
  - conflict between incoming access rules resolves to the lowest common denominator
Once a role has transitioned to a variable having a distinct identifier, no further correlation between
the two is performed implicitly (only as subsequent dataflow directly requires it).  Additional cases:
- taking the address of a role-assigned pointer variable/field raises analysis error
- any kind of access through a pointer-typed field of an RAV implies a "read" access check on the RAV
- qualification of the RAV with reference operator `&`:
  - permitted only where the RAV is a pointer to a type having a reference-style <role-declaration-list>
  - indicates that corresponding access constraints are applied to the RAV pointer itself

###  <summary-annotation> Components of an abstract `data-model`

**Semantics**

Every `data-model` must have a unique name within compile scope, accounting for its containing package. For
analysis purposes, a `data-model M` prescribes a substitution of a golang type `T`, effectively overriding all
constructors and methods with synthetic variants. Semantics, specified as <summary-binding>, are generally:
- construction of instance `Ti` implies parallel construction of `Mi`
- every operation on `Ti` is translated by analysis into a matching operation on `Mi`
- every dataflow step involving `Ti` is shadowed by a logically parallel binding update for `Mi`:
  - where a pointer `T*` is assigned, its matching `M*` becomes associated with the destination
  - where a struct `T` is copied, a copy of `M` becomes associated with the destination
  - where an instance of `T` becomes unreachable and eligible for gargage collection, so does its bound `M`
  - where an instance of `T*` is cast to type `C*` having a different `data-model`, raise analysis error
  - where an instance of `T*` is `nil`, so is the bound `M*`
  - where an instance of `T` is undefined, so is its bound `M`
Where access rules apply to a `data-model`:
- label `modification` corresponds to `write` access
- label `accessor` correspondis to `read` access

### <summary-binding> Binding between a modeled type and its `data-model`

**Semantics**

Binds the enclosing <summary-annotation> with a golang type or member function, according to `label`:
- `data-model`: specifies an abstract model of the top-annotated type `M`, to be instantiated in parallel
  with each instance of the named type `T`.
  - any `T` that cannot be resolved to a golang type, including a missing `T`, raises analysis error
  - at most one <summary-annotation> with label `data-model` can be associated with any golang type `T`
    - an alias of `T` is considered to be the same type, per golang semantics
  - construction of `M` instances is bound by <summary-annotation> having the `constructor` label
  - program interaction with `M` instances is governed by the other labels
  - an access to field `T.f` maps to field `M.f`, or raise analysis error if no like-named `M.f` exists
- `constructor`: specifies that when the named form of `T` construction occurs, a parallel instance of `M`
  is to be constructed using the top-annotated function.
  - analysis of the original constructor is never performed; analysis waits bindly for its result
  - implicit reference to a constructor of `T` is not allowed and raises analysis error
  - freshness of the named form of `T` is by contract, not to be evaluated by analysis (out of scope)
  - keyword `initializer` refers implicitly to built-in `new` and all forms of inline initializer list
    - a zero-initialized struct is considered to have an empty initializer list, and hence is included
    - such a bound `M` function must take only `T*` as a parameter, and must not modify it.
    - return type is always `M`; for correlation with `new(T)` in the program, analysis implicitly adds `*`
  - otherwise parameters in the `T` constructor and the top-annotated function must be compatible, and no
    modification to those arguemnts is allowed.
  - in all named forms, the top-annotated function returns `M` matching the constructed `T` (or `M*` for `T*`)
- `modification`: specifies that the named `T` member function requires `write` access and for analysis
  purposes should be replaced with the top-annotated function; parameters must be compatible.
  - if no member of `T` is named, the method of `T` with matching name is implied.
  - return type `M.m.R` of bound method `M.m` must be a transformation of `T.m.R` returned by `T.m`
    - `M.m.R` is `M` with pointer depth `N` *iff* `T.m.R` is `T` with pointer depth `N`, where `N >= 0`
    - if `T.m.R` is primitive, `M.m.R` must be primitive convertible to it
      - pointernesss of `M.m.R` matches pointernesss of `T.m.R`
    - if `T.m.R` is explicitly declared as interface `I`, `keep it as `M.m.R`
    - else descend struct fields or declared element types of the following, blindly matching pointer for pointer
      - multiple return values, matching the return types positionally
      - arrays, slices, map keys and map values, ignoring any shpae or size constraints
  - apply cases recursively as required by descent
  - only raise analysis error where a formal mismatch actually prevents analysis from proceeding
- `accessor`: identical to `modification`, but requiring only `read` access.
For each constructor and method of type `T`, at most one <summary-annotation> may bind it, Conversely, if
analysis over a type `T` having a `data-model` should resolve bindings lazily, raising analysis error only
when it cannot proceed without a binding and yet none has been provided

### <goal-annotation> Induction goals

**Semantics**

Immediately precedes the Go function that defines the goal. The function must return `bool`; its declaration and
body define the goal predicate. The induction-goal tag is the function's package-level identifier and must be
unique among goal annotations in the selected package. References to a goal tag, including tags in conditions and
equivalence sets, resolve to that declaration. An absent or non-unique tag is an error.

The goal function is an ordinary Go function: calls use its Go identifier and normal package scope. Functions
without a goal annotation may still be used as ordinary helpers in `<go>` fragments.

### <equivalence-set> Proposition that a set of sub-goals is equivalent to the top-annotated goal

**Semantics**

Not yet defined, skip for now. A work-in-progress sketch follows and shall not be evaluated at this time.

Declares a proposition that the listed sub-goals together are sufficient to discharge the top-annotated goal
assertion. Verification is performed in two steps:
- evaluate sufficiency of the sub-goals with respect to the top-annotated assertion
- verify each sub-goal

### <element-annotation> Limitations at per-line annotations of the program under analysis

**Semantics**

An element annotation directly attached to a Go `return` statement must not contain a post-condition. A
post-condition on a return statement is a specification error; report it and fail evaluation. This does not
prohibit function-level post-conditions or loop-head post-conditions on an exit caused by a return.

For an annotation labeled `loophead`, evaluate its pre-conditions once per loop execution, before entering the
loop, not again on each iteration. Evaluate its post-conditions once at each loop exit, including an exit without
executing the body and exits via `break`, `return`, or panic. A `continue` that remains within the loop is not an
exit. A loop that does not exit has no exit evaluation.

These are entry and exit conditions, not implicitly inductive loop invariants. Proving an exit condition may
require a separate invariant established at entry and preserved on every iteration.

### <abstract-collection-annotation> Define metadata collections for analysis purposes

**Semantics**

Appears immediately before the Go type declaration `T` whose instances carry the declared abstract
collections. Where element `e` of the collection has type `E`:
- each collection's membership is of type `E` and associated with each instance of `T`, starting empty
- `E` may be of kind:
  - primitive excluding `float32`, `float64`, `complex64` and `complex128`
    - also exclude any future or declared type capable of yielding `NaN`
  - pointer to struct
  - interface, provided instances are always pointers
- `E` may not be a collection; analysis may perform no iteration during comparison of two set elements
  - custom comparators may perform iteration, provided that an ordinary comparison result is produced
Comparators defined by the user are the responsibility of the user and fall outside the scope of analysis
safety measures; should such a comparator panic, raise analysis error.

### <abstract-data-structure> Specify containers for <abstract-collection-annotation>

**Semantics**

Declares an abstract collection (AC) with a kind (`set` or `list`), a collection name, and a golang type `E`
for collection elements. In a referntial integrity check, a golang type `T` is associated with each kind:
- `set`: `type T = map[E]struct{}` with operations on a hypothetical `var t T` limited to:
  - identity: passing `t` directly to a function
    - within that function, access to the corresponding parameter is read-only
  - `len(t)`
  - `t.containsEquivalent(e, equivalence Comparator[E])` for some `e E` as:
    - `for key, _ := range t { if equivalence(key, e) == 0 { return true } }; return false`
  - `t.sequence(comparator Comparator[E])` as:
    - `slices.SortedFunc(maps.Keys(t), comparator)`
- `list`: `type T = []E` supporting limited operations:
  - any readonly operation
    - when passed to a function, access to the corresponding parameter is read-only
  - `t.containsEquivalent(e, equivalence Comparator[E])` for some `e E` as:
    - `for _, te := range t { if equivalence(te, e) == 0 { return true } }; return false`
  - `t.sequence(comparator Comparator[E])` as `return slices.SortedFunc(slices.Values(t), comparator)`
Operations refer to an implicit meta declaration: `type Comparator[T any] = func(T, T) int`.

### <state> Maintain content of <abstract-collection-annotation> members

**Semantics**

Perform an abstract assignment to the named AC, subject to the following:
- timing: assignment takes effect after all semantics of the top-annotated line have taken effect, but:
  - prior to evaluation of any post-condition <invariant>
  - prior to any control flow such as induced by `break`, `continue`, `return`
- iteration:
  - loops: a <state> may not appear on any kind of loop head
  - goto: where a <state> appears in the top-annotation of a golang label identifier, its assignment takes
    effect each time control flow crosses that label (prior to the first so-labelled source line)
    - if code directly follows on the labelled line, a <state> annotation is prohibited (inherent ambiguoity)
- panic: assignment is abandoned
- ordering: where multiple <state> occur in the same annotation, application takes effect in lexical order

Assignment has the form:

```text
AC = AC operator operand
```

Classify each operand from its statically resolved Go type; do not infer its role from runtime behavior:

- If the operand is assignable to the AC element type, interpret it as one element, i.e. a singleton operand.
- Otherwise, an operand may be interpreted as a collection only when its static type is a supported array,
  slice, or vector type and an element is assignable to the AC element type. A vector type is supported only
  when its element type and ordered contents are explicitly available from its declaration or declared model.
- Do not interpret maps, structs, interfaces, iterators, or other aggregate types as collection operands.
- If the operand's type or element type cannot be statically resolved well enough to classify it, reject it
  as insufficiently defined. If its type is fully resolved but the above assignability condition fails, reject
  the operand as incompatible. Do not silently coerce either case.

### <state-transition> link the containing <state> to an induction scheme

**Semantics**

Where the induction scheme outlined under <induction-goal-tag> refers to the induction transition specified by
this annotation element as `<induction-transition-tag> "." <index-literal>`, interpretation should resolve that
reference to the <state-change-expression> of the containing <state> annotation.

### <abstract-set> Operators for <abstract-data-structure> of kind `set`

**Semantics**

`∪`, `∩`, and `\` use ordinary set union, intersection, and difference. Duplicates are discarded and order is
irrelevant. Set elements `e1` and `e2` of type `E` are compared by `==`. A set permits `nil` under built-in
golang equality semantics; otherwise, when adding `e` to a set, with `E` an interface, if
`reflect.ValueOf(e).Kind() != reflect.Ptr`, then raise analysis error.

### <abstract-list> Operators for <abstract-data-structure> of kind `list`

**Semantics**

- `∪` appends the operand sequence to the current list; a singleton operand appends one element.
- `∩` retains the longest common prefix of the current list and operand sequence. A singleton operand is a one-
  element sequence.
- `\` removes every occurrence in the current list of each element in the operand sequence; a singleton operand
  removes every occurrence of that element. For example, `[1,2,1,3,1,4,1,5] \ [3,1,3]` is `[2,4,5]`.

List element equality is Go `==` under the same comparability requirement. The source expression's slice or
vector order and multiplicity are preserved when forming its operand sequence.

### <abstract-collection-selector> identify an abstract collection

**Semantics**

Identical to <go-value-selector>, additionally requiring, as its final dot-delimited term, the name of an
abstract collection associated with the resolved type of the complete preceding expression stem.

### <induction-atom-tag> identify an atom of an induction step

**Semantics**

Corresponds to a trivial <induction-component>, or one atom of a potentially complex <induction-component>,
identified by its tag:
- <induction-base-tag> for <induction-base>
- <induction-hypothesis-tag> for an atom of an <induction-hypothesis>
- <induction-transition-tag> together with an <index-literal>, for an atom of an <induction-transition>
- <induction-conclusion-tag> for an atom of an <induction-conclusion>
Composition of the induction is specified by the <induction-scheme> containing the tagged components, with
interpretation defined in sibling file "symbolic-induction-scheme.md".
