
# Symbolic annotation kinds

## Global operators

In fragments of golang code within annotations, language syntax is extended with operations that resolve to
abstract symbolic components. For each specific extension, syntax and semantics are described in this section,
and referenced by name from the symbolic kinds section.

### Model Projection

Meta keyword `.{model}` selects a summary model as follows:
- resolve the receiver type of `.{model}` to type `T`, removing any `*` but accounting for its starness
- obtain the <data-model-name> `M` from the matching <summary-annotation> `A`, where:
  - <summary-label> of `A` is `data-model`
  - a <summary-binding-source> of `A` matches `T`
  - analysis fails if no such `data-model` can be found
- resolve `.{model}` to the instance of `M` that has been associated by its <summary-binding>
  - in case of `T` starness, translated operations apply to `M*`

### Abstract Collection Selector

For any golang type `T` defined with an <abstract-collection-annotation>, when referenced within annotation
golang fragments, `T` implicitly contains each <abstract-collection> as a field `F` taking (a) its name from
the <abstract-collection-name> and (b) its type corresponding to outlines in <abstract-data-structure>. Any
reference to such a synthetic field resolves to the abstract collection and is limited to its operations.
- name collisions between an abstract collection name and a name of any `T` member raises analysis error

## Symbolic kinds

Grammar locators for the following list of symbolic kinds are imported by `symbolic-abstraction.bnf`.

### <go> Block of free-form golang code

**Grammar Locator:**

Free-form inline golang, non-empty, excluding newline and "*/",  subject to the following:
- constraints according to context:
  - **<alias>**: for analysis purposes, the <go> block acts as a substitute for the top-annotated source
                 line; analysis should proceed as if that line were lexically replaced with the alias
    - analysis should accordingly account for side effects, including assignments to local variables
  - **<invariant>**:
    - if the <go> block defines an anonymous function, it must return `bool`, and analysis calls it
      - golang capture rules apply, just as for ordinary apanonymous functions
      - parameters are prohibited on such a function (raise analysis error)
    - else the <go> block must be a golang expression having a `bool` result
    - in either case, side effects are not permitted, even at analysis scope (e.g., abstract collections)
- interpretation:
  - a Model Projection is resolved according to the global rule
  - an Abstract Collection Selector is resolved according to the global rule

### <go-type> A golang type reference

**Grammar Locator:**

any valid single-line golang reference to an existing type, (i.e., defined elsewhere)

### <go-interface> A golang interface

**Grammar Locator:**

name of any golang interface in scope

### <go-value-selector> A trivial golang expression identifying a value in scope

**Grammar Locator:**

a valid golang expression with the following limitations:
- identifiers must occur in the scope of the invocation
- type expressions:
  - any form of cast expression is prohibited
  - any collection type or composite type appearing as an explicit type expression is prohibited
    - prohibited collection types include everything possible, even strings and modeled vectors
    - prohibited forms include named collection litersls and named composite literals
  - any form of generic syntax is prohibited, whether it occurs in a type expression or elsewhere
    - resolution will be elided during early analysis phases `meta lint` and `meta build`
- indirection:
  - any presence of function-typed constructs is implicitly prohibited
    - explicit use of the `func` keyword, or direct reference to a statically declared function, is prohibited
    - otherwise, analysis will not attempt to explicitly identify or reject function-typed elements
      - for any such implicit use of function-typed syntax, semantics or values, accept these consequences:
        - ambiguity with other prohibited constructs may result in analysis error
        - analysis may produce invalid results where unsupported function-type constructs are implicitly used
- no side effects or variable assignments are allowed
  - all function calls of any kind, along with panic, are prohibited
  - conversions of the form `T(x)` and `x.(T)` are prohibited to avoid ambiguity
- operators:
  - arithmetic and bitwise operators are prohibited
  - address expressions of the form `&v` for variable `v` are prohibited
- pointers:
  - dereference with `*` is prohibited
  - every dot-dereferenced pointer must be proven non-nil, otherwise raise "unknown value flow" error
    - non-nil evaluation will be elided during early analysis phases `meta lint` and `meta build`
- selectors:
  - summary selector form `.{model}` is prohibited
  - an Abstract Collection Selector is resolved according to the global rule
- every subscripted variable must be resolved to the same kind of collection on all value flow paths, limited
  to base kinds { array, slice, map }, where:
  - array size and slice length may differ per value flow path
  - array/slice subscript(s) must resolve within bounds per path
  - missing map values resolve to the map value type's zero value
  - any resolution failure results in "unknown value flow"
  - resolution will be elided during early analysis phases `meta lint` and `meta build`

### <go-variable> A golang variable declaration

**Grammar Locator:**

a golang instance selector within the annotated statement that represents (1) a variable
declaration, (2) a golang identifier, (3) a golang selector chained from an identifier
exclusively with `.`, or in any function declaration (4) a parameter declaration, or in
a member function declaration (5) the receiver

### <go-line-variable> A golang variable declaration (right-annotated)

**Grammar Locator:**

a golang identifier within the right-annotated source code line representing
either a local variable declaration or a struct field declaration, where:
- semantics apply throughout the scope of the declared variable
  - in a loop head or body, semantics apply to each iteration separately
- any appearance of this token on a multi-scope line causes analysis failure

### <scope-qualified-function> uniquely identifies a function

**Grammar Locator:**

reference to a declared callable, interpreted under the annotation's compile scope, identifying:
- a package-level function by namea, optionally prefixed by an external package name (dot-delimited)
- a method by receiver type and method name, dot-delimited
- optional generic type specifiers, as required by the named function
- optional empty parentheses may follow the function or method name (without deimiter or space)

### <summary-invocation> Abstract model invocation

**Grammar Locator:**

simple invocation of a package level function F, where:
- F must have a <summary-annotation> labeled "constructor"
- arguments to F are valid golang expressions to be resolved in scope

### <element-id> Element identifier

**Grammar Locator:**

An arbitrarily chosen name, referring to the <source-line> of the enclosing <element-annotation>, which must
be unique within the enclosing <scope-qualified-function> (else raise analysis error).

### <positive-integer> a natural number

**Grammar Locator:**

A positive integer, spelled with no sign and no leading zeros

### <index-literal> an index into a sequence

**Grammar Locator:**

A non-negative integer, spelled with no sign and no leading zeros

### <subgoal-invocation-clause> reference bound invocation of a goal function within an invariant

**Grammar Locator:**

An invocation of a goal function, possibly associated with a tag. Within a subgoal binding, a reference
to a <subgoal-invocation-clause> may specify either (a) the name of the goal function or (b) its tag.
- in some cases only the tag may be used; see the grammar locator for <subgoal-invocation>.

### <subgoal-predicate> names a goal function or corresponding tag

**Grammar Locator:**

Identifies a goal function within compile scope for purposes of subgoal binding. Interface semantics differ
by grammatical context of the <subgoal-predicate>:
- <subgoal-base-predicates>
  - only valid within an <invariant> that declares a base component under some <induction-goal-tag> `BT`
  - names a prerequisite goal function of the induction scheme identified by `BT`
  - must be unique within `BT` (a goal function wrapper can be used if necessary for duplication)
- <subgoal-attach>
  - clause terms:
    - specifies an <induction-goal-tag> `AT`
    - refers to a <subgoal-invocation-clause> resolving to goal function `AF`
  - only valid within an <invariant> that declares a transition atom
  - `AF` corresponds to a prerequisite goal function of the induction scheme identified by `AT`
- <subgoal-conclusion-predicates>
  - mode `giving`
    - only valid within an <invariant> declaring a conclusion component under some <induction-goal-tag> `CT`
    - referes to a <subgoal-invocation-clause> `CP` from the containing <invariant>
  - mode `detach`
    - clause terms:
      - specifies an <induction-goal-tag> `DT`
      - specifies a <subgoal-predicate> `DP` declared by the conclusion <invariant> of `DT`
        - reference form is defined in the <subgoal-invocation-clause> grammar locator
    - only valid within an <invariant> that declares a transition or conclusion atom
    - `DP` corresponds to a `CP` declared under the conclusion <invariant> of induction scheme `DT`

Additional interface semantics are defined in the subgoal section of symbolic-induction-scheme.md.

### <subgoal-invocation>

**Grammar Locator:**

Direct invoation of goal function `GF` having no free-from golang expressions, with arguments limited
as in <go-value-selector>. Where multiple invocations of `GF` occur within the same <go-predicate-list>:
- a <subgoal-predicate-tag> is required on each invocation
- reference from any <subgoal-predicate> must specify the tag instead of the goal function name

### <subgoal-predicate-tag> alias for reference purposes in the induction subgoal interface

**Grammar Locator:**

A golang identifier with constraints specific to induction subgoal semantics:
- <subgoal-predicate-tag> `PT` is associated with <induction-goal-tag> `GT` of its enclosing <invariant> `GI`
  - defining `PT` in an <invariant> having no `GT` raises analysis error
- reference scope of `PT` is restricted to:
  - <subgoal-attach> may reference `PT` of its enclosing `GI`
  - <subgoal-conclusion-predicates> by mode:
    - `detach` with clause <induction-goal-tag> `DT` may reference `PT` of the `DT` conclusion atom
    - `giving` may reference `PT` of its enclosing `GI`
- any ambiguity between `PT` and a goal function within compile scope, or with any other `PT` defined under
  an <invariant> of `GT`, raises analysis error

