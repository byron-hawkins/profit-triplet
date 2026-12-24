# Value selector constraints

## Overview

This design extends `meta build` to enforce two restrictions on
`<go-value-selector>`: function-typed expressions and generic syntax are
prohibited. The checks apply to both sides of a `<state-change-expression>`:
the abstract collection selector and the operand. They descend into
subexpressions, not just the outer expression.

Use `go/types` to identify statically function-typed values, and compile-only
Go probes to distinguish generic instantiation from ordinary indexing. Reuse
the existing package type information, insertion positions, synthetic
collection metadata, and source-location mapping. Generated probes are never
executed. `meta lint` remains syntactic; this design does not add pointer,
bounds, or value-flow analysis.

This is a plan for later implementation. The current
[symbolic kinds](./symbolic-kinds.md) explicitly elide these checks; update
them and the `meta` documentation when the implementation changes that
behavior.

## Function-type cases

- Parse each selector and inspect its value subexpressions in their actual Go
  scope. Include identifiers, ordinary field and method selectors, indexed
  values, and parenthesized expressions. Inspect nested expressions as well:
  the outer expression may have a non-function type even when a subexpression
  has a function type.
- Use `go/types` information for the parsed expression. For each resolved
  value expression, an underlying `*types.Signature` identifies a function
  type, including a named function type or alias. Report an analysis error at
  the annotation's source line. Do not infer the result from a failed call
  probe or parse compiler diagnostic text.
- The package's existing type information covers the original Go source,
  not expressions inside annotation comments. Check the annotation
  expression at its insertion position, for example with `types.CheckExpr`
  and a populated `types.Info`, or use equivalent existing resolution. Do not
  mistake selector names, package names, or type expressions for independently
  evaluated values.
- Synthetic collection fields have known map or slice types and permitted
  element types; they do not themselves need function-type checks. If an
  expression being resolved contains such a field, make its known type
  available to the type checker or resolve around it. Continue checking
  ordinary subexpressions, including indices and subsequent selectors.
- A value statically typed as an interface is not rejected merely because
  its dynamic value could be a function. Such contents are prohibited by
  assumption: do not inspect, trace, execute, or otherwise handle them.
  An interface carrying a function remains unsupported and may produce invalid
  results. Generic type-parameter resolution in surrounding Go code also
  remains outside this change.
- Surface an actual failure to resolve a required expression explicitly;
  do not silently classify an unknown type as non-function. Avoid rejecting
  other expressions based on hypothetical unresolved cases.
- Add focused tests for function-valued identifiers, fields, methods, indexed
  values, parentheses, nested expressions, and named function types, along
  with ordinary values and interface-typed values that must remain accepted.

## Generic cases

Go's `ast.IndexExpr` represents both `X[Y]` indexing and a single-argument
generic instantiation. For each occurrence in a value selector, generate this
statement in the appropriate source scope:

```go
_, _ = X[Y], interface{}(X)
```

For valid ordinary indexing, `X` is a value and both expressions compile. For
a generic instantiation, `X` is an uninstantiated generic function or type;
using it as a value in `interface{}(X)` fails compilation. Keeping `X[Y]` in
its original indexing context also avoids misclassifying indices such as
`nil` map keys or large constants that need the map key's type.

- Walk nested expressions and parentheses. Handle `ast.IndexListExpr` in the
  same way using its complete `X[Y, Z, ...]` form; valid ordinary Go indexing
  has no multi-index counterpart.
- Insert the statements into the existing unreachable overlay at the
  annotation's effective scope, including the synthetic collection fields
  needed by the expression. Associate compiler diagnostics with the source
  annotation line. Do not execute a probe or infer runtime values.
- Ensure probes are generated even when another check reports a problem with
  the same expression. Preserve ordinary compiler failures rather than
  interpreting an unexpected failure as proof of a generic instantiation.
- Ordinary indexing generates no artificial compiler errors, so it does not
  consume the compiler's error budget. If many actual prohibited uses occur,
  preserve their diagnostics without hiding unrelated build failures; do not
  parse compiler error wording as a stable classification API.
- Check generic syntax in the selector itself, not whether an ordinary
  variable's type was instantiated elsewhere. Do not add generic resolution
  or reject surrounding Go declarations merely because they use generics.
- Add focused tests for generic function and type instantiations, nested and
  parenthesized forms, and multi-argument instantiations. Confirm ordinary
  array, slice, and map indexing remains accepted, including `nil` map keys
  and large constants in their original key context.
