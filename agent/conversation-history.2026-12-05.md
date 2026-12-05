# Project conversation history - meta and expanded annotations

Summary of the discussion following
[November 28](./conversation-history.2026-11-28.md), recorded December 5,
2026. Source and annotations may change between discussions. Read the
current [grammar](../model/meta/symbolic-abstraction.bnf) and
[semantic rules](../model/meta/symbolic-abstraction-rules.md) before acting.

## Data structure and abstract sets

- The user considered separating `Item` into concrete structures for spans
  and twins. Distinct types can eliminate some structural cases, but pointer
  copies, ownership, active-wrapper uniqueness, and logical transfers still
  require reasoning; a Go pointer copy is not a move.
- The discussion favored retaining per-instance abstract collections `N`,
  `S`, and `T` to express logical membership, while separately reasoning
  about aliases and ownership. No complete tree/twin exclusivity proof was
  established.
- A semantic rule was added requiring a `state[_]` annotation to occur on a
  method of the type declaring that collection, or on a statement in that
  method, and binding the update to the invocation's actual receiver.
  Nested function literals are excluded.

## Standalone syntax linter

- The user requested a small independent Go module under
  [`meta/`](../meta/), initially limited to syntax checking, with optional
  annotation JSON rather than invariant evaluation. `meta lint` discovers
  packages with `go list`, reports source diagnostics, and writes JSON only
  after a successful check. Read the [README](../meta/README.md) for its
  current usage and limits. It does not resolve symbols or verify proofs.
- The grammar was changed to allow grouped abstract-model parameters and an
  optional space before an element annotation closes. The semantic rule
  gives each explicitly typed parameter's type to preceding untyped
  parameters in that group; a trailing untyped parameter is invalid.
  `meta` and its tests were updated accordingly.
- An element ID is not required to be a Go identifier: `#return` is valid.
  The parser was fixed to accept it while retaining function signatures
  containing spaces. The source line may be a return statement.
- A directly attached postcondition on a return statement was later made a
  specification error. The current syntax-only linter does not enforce this
  contextual rule. It does not prohibit function-level or loop-head
  postconditions on an exit involving a return.

## Compiler-assisted checking proposal

- The user proposed expanding annotations into temporary Go source and a
  line map, then compiling the expansion to check names, scopes, and types.
  The expanded source would represent data models and summaries, abstract
  models, abstract collections, conditions, and state updates. The generated
  checks are for compilation, not execution or invariant proof.
- Data models and summaries are self-defining. Synthetic model types and
  methods describe the modeled world; they are not checked against the
  modeled component's concrete API or implementation. The user explicitly
  reiterated this project-wide boundary, and asked not to repeatedly raise
  concrete implementation conformance as a caveat. See
  [the proof strategy](../model/meta/induction-proof-strategy.md#modeling-boundary).
- Specializing generic models for actual type arguments is acceptable.
  Model selection and references still need to be resolved under the
  annotation rules. Simply putting postcondition blocks after source lines
  is insufficient: use Go statement boundaries and account for function,
  loop, and control-flow contexts.
- A design and explicit pre-implementation questions are recorded in
  [the compiler-assisted checker draft](../model/draft/compiler-assisted-annotation-checking.md).
  No such checker was implemented in this discussion. Future changes can
  extend that draft or create an explicitly linked successor.
