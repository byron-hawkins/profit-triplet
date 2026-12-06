# Project conversation history - concretized models and meta lint

Summary of the discussion following
[December 5](./conversation-history.2026-12-05.md), recorded December 6,
2026. Re-read the current [BNF](../model/meta/symbolic-abstraction.bnf),
[semantic rules](../model/meta/symbolic-abstraction-rules.md), and source
before acting; the user may have edited them since this discussion.

## Scope and concretization

- The current discussion is limited to `meta build` and features it depends
  on. Invariant analysis is deferred until the user reintroduces it.
- The [concretization draft](../model/draft/concretized-annotation-models.md)
  records an earlier design. Later conversation supersedes its explicit
  data-model field marker and matching-constructor resolution; do not
  implement those superseded parts.
- Summary annotations label Go declarations: `data-model` labels a type;
  `constructor` labels a package-level function; `accessor` and
  `modification` label model methods. Their declarations and bodies define
  the model. Goal annotations label ordinary Go functions.
- A represented Go type has at most one applicable data model. Resolve
  `e.{model}` using the static type of `e`, including generic instantiation,
  and preserve pointer indirection. A missing or ambiguous model is an
  error. Model declarations can be in separate files of the same Go package;
  ordinary package scope and file-scoped imports apply.
- `model{E as F(...)}` explicitly associates a source expression with the
  named constructor invocation. `F` must resolve to a package-level
  function labeled `constructor`; arguments use ordinary Go call rules in
  scope. Do not search for or match a constructor to the source expression
  or a model signature. Resolution failure is a `meta build` error.
- The `@== data-model: ...` marker and `@== as Collection` association were
  dropped. Abstract collection declarations remain, with membership updated
  explicitly by state annotations. The grammar-wide `*-name` convention
  applies to name nonterminals; element IDs are a separate concept.
- The assistant updated
  [symbolic-abstraction-rules.md](../model/meta/symbolic-abstraction-rules.md)
  for these decisions and preserved applicable existing collection, field,
  return, and loop rules.

## Annotation coverage review

- The assistant reviewed
  [dag.go](../internal/profit-triplet/dag.go) and
  [dag-model.go](../internal/profit-triplet/dag-model.go) and reported
  unresolved names, type and scope errors, legacy model references, missing
  goal declarations, and a missing `InOrderTraverse` model. It also noted
  that element-tag ownership resolution needs clarification. Source may have
  changed since that report, so re-check each finding rather than treating
  it as a current inventory.
- The user intends to leave some issues unfixed so that `meta build` has
  errors to report. Do not silently repair them as part of unrelated work.
- The goal annotation initially required brackets; after the review the
  user changed the BNF to match the unbracketed goal instances. The assistant
  initially misattributed the change to its own earlier mistake; the user
  clarified the sequence. Condition goal tags remain bracketed.

## Restricted expressions and lint

- The user clarified that `<go-expression>` is intended for simple,
  straight-line access, not function calls. The BNF now prohibits calls,
  `T(x)` conversions, and `.{model}` there. Constructor invocations are a
  separate production; their arguments are ordinary Go expressions.
- The assistant suggested renaming the restricted production
  `<access-path>` and expressing identifier/dot chains in BNF. The user
  chose to leave the grammar as it is for now and noted the suggestion. The
  current grammar still describes subscripts and permits other Go expression
  forms; do not assume the proposed narrower production was adopted.
- On request, the assistant updated the standalone
  [`meta lint`](../meta/README.md) parser for summary labels, goal
  annotations, explicit model bindings, and `.{model}` in Go fragments. It
  rejects removed annotation forms and calls or conversions in restricted
  expressions. Constructor resolution and other contextual checks remain
  outside syntax-only lint.
- JSON output is now version 2. It records summary labels, goal metadata,
  and source/constructor model bindings; it does not contain resolved
  symbols or Go ASTs.
- Validation: `go test ./...` and `go vet ./...` passed in `meta/`. A built
  linter checked 75 annotations in `./internal/profit-triplet` without
  syntax errors. This does not establish semantic correctness. The temporary
  validation executable was removed.
