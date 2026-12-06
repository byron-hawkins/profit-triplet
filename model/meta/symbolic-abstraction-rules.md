# Symbolic-abstraction naming and semantic rules

This document supplements
[`symbolic-abstraction.bnf`](./symbolic-abstraction.bnf). The BNF describes
the annotation's surface syntax; the rules here define naming conventions
and constraints that ordinary BNF cannot express.

## Names and Go declaration resolution

The BNF's `*-name` convention denotes an author-chosen Go identifier in the
namespace of the construct using it; it is not a literal production name.
Declaration freshness, where required, applies when a declaration introduces
a name. References resolve to that declaration and reuse its spelling.
Element IDs are separate source labels and are governed by their own BNF
definition.

Model declarations and references use ordinary Go package name resolution.
They may be placed in different files of the same selected Go package.
Imports remain file-scoped as in Go. Function calls in annotation fragments
use ordinary Go call syntax; there is no `@` call prefix or same-file
restriction.

## Concretized data models and summaries

A summary annotation's `<go-type>` names the represented Go type. Its
`data-model` label immediately precedes a concrete Go type declaration; that
declared type is the model type for the represented type. The represented
type is resolved by Go type identity, including generic type arguments.
Aliases denote their aliased type; distinct defined types remain distinct.

Each fully resolved represented Go type may have at most one applicable
data-model declaration. For generic represented types, apply this rule to
the instantiated Go type identity, including its type arguments. Two
declarations that assign different models to the same instantiation are an
error.

For a summary annotated with represented type `T`, an `accessor` or
`modification` label immediately precedes a method on the model type mapped
from `T`. The method's Go declaration and body define that modeled
operation. A `constructor` label immediately precedes a package-level Go
function; its declaration and body define a model constructor. Summary
annotations identify the modeled role and represented type. They do not
require corresponding members or behavior on the represented implementation.

The `.{model}` projection is permitted where the BNF permits it. Resolve its
receiver's static Go type, find the unique data model for that represented
type, and substitute the model type. Resolve generic instantiations using
their actual type arguments and preserve the receiver's pointer indirection
in the projected type. A missing or non-unique model is an error. This is
type-directed substitution; it does not track runtime object identity or
program assignments.

The `model{E as foo(...)}` form explicitly associates source expression `E`
with the result of the named model-constructor call. Resolve `E` at the
annotation site. Resolve `foo` by ordinary Go package scope and require its
declaration to carry a `constructor` summary annotation. Do not search for a
constructor by comparing its name, signature, or result against `E` or a
represented type. The call's arguments and result are checked against
`foo`'s ordinary Go declaration; the constructor annotation identifies its
role. If `foo` is missing, is not a package-level function, or lacks the
constructor label, report an error.

Data-model declarations are self-defining. Their types and bodies provide
the modeled fields and operations; no concrete implementation correspondence
is inferred.

## Goal annotations

A `goal-annotation` immediately precedes the Go function that defines the
goal. The function must return `bool`; its Go declaration and body define
the goal predicate. The induction-goal tag is the goal's package-level
identifier, unique among goal annotations in the selected package.
References to a goal tag, including tags in conditions and equivalence
sets, resolve to that declaration. An absent or non-unique tag is an error.

The goal function is an ordinary Go function: calls use its Go identifier
and normal package scope. Functions without a goal annotation may still be
used as ordinary helpers in `<go>` fragments.

## Abstract collection annotation placement

An `<abstract-collection-annotation>` (`@=`) appears immediately before the
Go type declaration whose instances carry the declared abstract collections.
An `<abstract-collection-model>` (`@==`) appears immediately after its
struct field and applies the declared `immutable` or `under` policy to that
field. Neither form associates a field with a data model; data-model lookup
is type-directed through `.{model}`.

## Field mutation policies

An `<abstract-immutable>` qualifier associates an immutable value property
with each instance of the annotated field. Its initial value is established
when the containing struct instance is initialized, including
initialization to the zero value. Thereafter, the field's value must not
change.

An `<abstract-interface>` qualifier associates a partial immutability policy
with each instance of the annotated field. Let `I` be its named interface.
Mutation of the field is permitted only during an invocation of a method
defined by `I`, including synchronous calls made during that invocation.
The permission is not restricted to the receiver's own field instance.
Any other attempt to mutate the field fails analysis with an interface
policy violation.

In analyzed code, a call to a method defined by `I` on a receiver whose
static type implements `I` is governed by this policy. The method must be
selected through `I`. If the receiver expression has a different static
type, convert it to `I` before selecting the method, for example
`I(foo).M()`. A direct call such as `foo.M()`, or a call through a method
value selected as `foo.M`, is an interface policy violation, even if a
surrounding invocation would otherwise permit the mutation. An expression
already typed as `I` may select `M` directly. The conversion and call must
be valid Go.

These policies cover the field and its owned modeled contents, including
changes made through aliases or by replacing an enclosing value. For
example, the contents of a tree referenced by an annotated field are
covered, but independent objects merely referenced by entries in the tree
are not thereby covered. Initializing a new struct instance establishes its
initial state; subsequent changes to an existing instance remain subject to
its policies. An abstract collection state update does not itself grant
permission to mutate the corresponding field or its owned contents.

A known policy violation invalidates policy-dependent analysis. If
compliance cannot be established, including because aliasing or ownership
cannot be resolved, report `UNKNOWN` rather than assuming compliance.

## Abstract collection semantics

An abstract collection (AC) is declared with a kind (`set` or `list`), an
element name, and a Go element type. Its state is associated with each
instance of the Go type annotated by `@=` and starts empty. AC membership is
purely abstract: it is not initialized from, or automatically kept in sync
with, a Go field or a data-model field. A `state` annotation explicitly
describes each membership update at its source site.

A state annotation may occur only on a method declared for the Go type that
declares the named AC, or on a statement in that method's body. It may not
occur in a nested function literal or a different function. The update
applies to the named AC associated with the actual receiver instance for
that method invocation, including when the receiver is accessed through an
alias. For example, `state[S]` in a `PriceSpanSet` method updates `S` for
that invocation's receiver. A state annotation outside the required method
context is a specification error.

A state annotation updates the named AC as if by assignment:

```text
AC = AC operator operand
```

Classify each operand from its statically resolved Go type; do not infer its
role from runtime behavior:

- If the operand's type is compatible with the AC element type, interpret it
  as one element, i.e. a singleton operand.
- Otherwise, an operand may be interpreted as a collection only when its
  static type is a supported array, slice, or vector type and its element
  type is compatible with the AC element type. A vector type is supported
  only when its element type and ordered contents are explicitly available
  from its declaration or declared model.
- Do not interpret maps, structs, interfaces, iterators, or other aggregate
  types as collection operands.
- If the operand's type or element type cannot be statically resolved well
  enough to classify it, reject it as insufficiently defined. If its type is
  fully resolved but is not a compatible element or supported collection,
  reject it as incompatible. Do not silently coerce either case.

For set ACs, `∪`, `∩`, and `\` use ordinary set union, intersection, and
difference. Duplicates are discarded and order is irrelevant. Set elements
must have a defined equality relation; for this Go-oriented semantics,
require a comparable element type and use Go `==`.

For list ACs:

- `∪` appends the operand sequence to the current list; a singleton operand
  appends one element.
- `∩` retains the longest common prefix of the current list and operand
  sequence. A singleton operand is a one-element sequence.
- `\` removes every occurrence in the current list of each element in the
  operand sequence; a singleton operand removes every occurrence of that
  element. For example, `[1,2,1,3,1,4,1,5] \ [3,1,3]` is `[2,4,5]`.

List element equality is Go `==` under the same comparability requirement.
The source expression's slice or vector order and multiplicity are
preserved when forming its operand sequence.

## Go expressions in annotations

Identifiers in a `<go-expression>` or `<go>` fragment resolve in the Go scope
at the annotation site. Function calls in `<go>` are ordinary Go calls and
are checked against their declarations. A `.{model}` projection is resolved by
the type-directed rule above; it is not available in `<go-expression>` where
the BNF prohibits it.

A `<go-expression>` must meet the restrictions in the BNF. Its identifiers
must resolve in scope, and it must have no side effects, variable assignments,
function calls, or conversions of the form `T(x)`.
For each incoming value flow, prove that every pointer dereferenced by a
selector is non-nil. If this cannot be established, stop analysis with an
`unknown value flow` error. Every subscripted variable must resolve to the
same base collection kind on all value-flow paths: array, slice, or map.
For each path, establish that array and slice subscripts are in bounds;
array size and slice length may differ between paths. Slice bounds use
length, not capacity. A missing map key, including a lookup in a nil map,
produces the map value type's zero value, as in Go.

Do not silently assume any of these properties. Any resolution failure
stops analysis with an `unknown value flow` error; report `UNKNOWN` when a
proof outcome is required. An expression known to violate a restriction is
not valid. The same collection kind does not exempt the expression from
Go's type-checking rules.

## Why this is not encoded in the BNF

BNF can describe the shape of an identifier token, but it cannot by itself
express that a declaration's identifier has not appeared before, or that a
later reference must equal the spelling of a particular earlier
declaration. Those are contextual, cross-occurrence constraints. A grammar
tool may enforce them with semantic actions, symbol-table checks, or an
attribute grammar, but they are specified here rather than encoded as
ordinary productions.

## Return-statement conditions

An element annotation directly attached to a Go `return` statement must not
contain a postcondition. A postcondition on a return statement is a
specification error; report it and fail evaluation. This does not prohibit
function-level postconditions or loop-head postconditions on an exit caused
by a return.

## Loop-head conditions

For an annotation labeled `loophead`, evaluate its preconditions once per
loop execution, before entering the loop, not again on each iteration.
Evaluate its postconditions once at each loop exit, including an exit
without executing the body and exits via `break`, `return`, or panic.
A `continue` that remains within the loop is not an exit. A loop that does
not exit has no exit evaluation.

These are entry and exit conditions, not implicitly inductive loop
invariants. Proving an exit condition may require a separate invariant
established at entry and preserved on every iteration.

Parsing still requires the source annotation to conform to the productions
in `symbolic-abstraction.bnf`. The naming rules do not relax syntactic
requirements or make a malformed annotation valid.
