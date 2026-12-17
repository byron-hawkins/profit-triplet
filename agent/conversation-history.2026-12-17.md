# Project conversation history - model bindings and collaboration

Summary of discussion after the December 13 journal,
[conversation-history.2026-12-13.md](./conversation-history.2026-12-13.md),
recorded December 17, 2026. That journal describes designs that were
subsequently replaced. Re-read the current
[BNF](../model/meta/symbolic-abstraction.bnf),
[kinds](../model/meta/symbolic-kinds.md), and
[semantics](../model/meta/symbolic-semantics.md) before relying on any
historical description.

## Model associations and constructors

- A `data-model` summary names the model and binds its top-annotated model
  type `M` to a Go type `T`. There is at most one data model per Go type;
  Go aliases resolve to the same type. Every summary names its data model.
- The previous variable-level model associations and `model{...}` syntax
  were dropped from the active grammar. `.{model}` resolves through the
  represented type and its associated model.
- A `T` instance has a parallel `M`. Pointer assignments carry the
  associated model pointer; struct copies receive copies of the model.
  Model association and role propagation are distinct: role states do not
  remain automatically synchronized across variables.
- The proposed first-assignment freshness rule was abandoned. Association
  can happen at construction before assignment. Constructor bindings assert
  freshness by contract; analysis does not verify the original constructor.
- The `initializer` binding covers `new(T)`, struct literals and
  zero-initialized structs. Its model function accepts `*T` and returns
  `M`; analysis supplies the model pointer for `new(T)`. For `&T{...}`,
  the literal constructs `T` before the address operation.
- The original bound constructor is opaque to analysis. Analysis uses the
  corresponding model instead of checking the original implementation.

## Summary bindings and operations

- Summary bindings may be explicit; accessors and modifications may imply
  a same-named method. A missing data-model type or implicit constructor
  reference is an error. Bindings need not be exhaustive: failure is raised
  when analysis actually needs a missing binding. An evaluated `T{}` needs
  its initializer binding even if its value is unused.
- Go does not overload functions by parameter types. The grammar's
  scope-qualified callable can identify an external package function or a
  method. Go's formal function signature excludes the name and receiver.
- An access to `T.f` maps to the like-named `M.f`; absence is an analysis
  error when the access is encountered. Accessors and modifications
  correspond to read and write access respectively.
- Model return-type correspondence is expressed in declared types, not by
  enumerating dynamic implementations. A result declared as interface `I`
  remains `I`; no inspection of `I`'s implementations is required for
  that rule. A `T` result corresponds to `M` with matching pointer depth.
- Do not infer input transformations from a replacement parameter's type.
  Where an incoming model transformation is desired, it is specified
  externally using `.{model}`.
- Potential mismatches are not rejected merely because they might cause a
  later problem. Continue until an actual mismatch blocks analysis.

## Trust boundary and implementation limitations

- Data models are trusted as correct contracts, including their effects.
  Analysis does not compare the model's behavior with the original
  implementation; the original's internal operations and effects are opaque.
  The current global constraints are in
  [symbolic-semantics.md](../model/meta/symbolic-semantics.md).
- The proposed once-and-for-all-abstract-model constraint (`OFAM`) is an
  implementation shortcut, not a semantic restriction. Cases the
  implementation cannot handle, including path stability and untracked
  values, are `NYI (OFAM)` when encountered.
- The user requested that review findings be cross-checked from at least
  three perspectives before reporting them. Several earlier findings were
  withdrawn after they overlooked these trust and lazy-failure rules.

## Current files and tooling

- In another session, some semantic-rules work was started and stopped. The
  December 17 model commit moved goal, element and collection semantics
  into the trio; the supplementary
  [rules file](../model/meta/symbolic-abstraction-rules.md) still contains
  older model and field-policy material. Check the current files before
  continuing that revision; do not assume it is complete.
- `meta lint` is still the earlier syntax-only implementation. It has not
  been updated for role declarations, access constraints, role transitions,
  or current summary bindings, and still accepts obsolete forms. Its JSON
  output is version 2. Contextual resolution and model execution are not
  part of the existing linter.
- The user recorded roughly eight minutes for the original linter build.
  An earlier 8-16 hour estimate for updating it was inappropriate because
  it estimated human work rather than the assistant's work. Later timing
  estimates were speculative; none is a completion guarantee.
- The user requested a session self-refresh procedure. Start from
  [agent-bootstrap.md](../model/meta/agent-bootstrap.md) and follow
  [collaboration-refresh.md](../model/meta/collaboration-refresh.md),
  including its active-work refresh interval and correction process.
  There is no background timer.
