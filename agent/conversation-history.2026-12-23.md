# Project conversation history - compile checks and proof schemes

Summary of discussion after the
[December 19 journal](./conversation-history.2026-12-19.md), recorded
December 23, 2026. Re-read the current
[BNF](../model/meta/symbolic-abstraction.bnf),
[kinds](../model/meta/symbolic-kinds.md), and
[semantics](../model/meta/symbolic-semantics.md) before relying on this
history; the user has revised them repeatedly.

## Qualified collections and `meta build`

- Abstract collections became synthetic fields of their declaring types in
  annotation Go fragments. Qualified selectors such as `set.N` identify a
  particular instance's collection. The selector inherits the restrictions
  on `<go-expression>`.
- `meta lint` was extended to parse qualified state selectors, including
  nested subscripts. `meta build` gained owner-aware state probes, temporary
  synthetic fields, and compile-only lowering of collection operations to
  typed helpers. The implementation and limitations are documented in
  [`meta/README.md`](../meta/README.md).
- The `meta` tests and vet passed after that work; an application build then
  encountered a role-resolution `NYI`. The user subsequently reported a
  manual check passing. Later grammar revisions have not been established
  as supported by those earlier validations.
- `meta build` checks names, scopes, and types; it does not execute probes or
  prove invariants. It retains useful package, AST, type, annotation, and
  diagnostic-mapping structures in memory, but does not emit a persistent
  semantic proof IR. `meta lint` JSON is not a resolved Go program model.

## Induction schemes and verification

- The experimental `IsCompleteSequence` goal uses a constructor base, a
  hypothesis at `graphStep` entry, transitions in `newNode`, and a conclusion
  at `CheckMatches`. This is a draft proof scheme, not a completed proof.
  Continuity from that conclusion to the next hypothesis is a separate
  frame obligation.
- The user developed a goal-annotation sub-grammar for bases, transition
  groups, steps, and frames. Hypotheses and conclusions can use `all(...)`;
  transition expressions can use indexed events, `sequence(...)`, and
  `cases(...)`. Induction atoms link goal-bound conditions to scheme
  elements, and a state transition can link a state update to an indexed
  transition. Consult the current BNF for exact syntax.
- The trio is exactly the BNF, kinds, and semantics files linked above.
  A trio review must not expand to other documents unless requested. Scheme
  interpretation is intended to be specified separately in
  [`symbolic-induction-scheme.md`](../model/meta/symbolic-induction-scheme.md).
  The latest requested review explicitly excluded `<equivalence-set>`
  semantics.
- The proposed [`meta scheme` design](../model/meta/meta-scheme-design.md)
  emits a source-linked scheme and local obligations, not a proof. Begin
  with a small supported subset and retain unsupported encountered cases as
  explicit `NYI` or unresolved obligations. A later solver needs a sound
  program model and complete relevant path coverage; it cannot repair an
  unsound translation. Z3 is a likely initial backend for simple schemes;
  a proof assistant could later support more complex induction.
- The proposed analysis is property-first: identify the property's relevant
  objects and locations, trace potential aliases on demand, find potential
  writers, and check their intersection with relevant CFG steps. Unknown
  effects remain unknown, not evidence of preservation. Role/access facts
  may help establish frames but do not by themselves prove collection
  membership or induction. Data models remain trusted contracts.

## Collection equality and corrections

- Go maps compare pointer keys by pointer equality, not by dereferencing.
  Interface keys containing pointers also require matching dynamic types.
  Pointer keys permit nil; typed nils of different dynamic types and a nil
  interface are distinct interface keys.
- The current collection semantics restrict element types to avoid NaN in
  built-in membership equality, while user-defined comparators are the
  user's responsibility. Such comparators can still inspect NaN-valued
  fields through pointers; that does not change set membership equality.
- Two prior review findings were withdrawn: interface-valued fields do not
  need a separate role-access category merely to classify direct field
  reads and writes; and `pointer-to-field` describes `VI` as the pointer
  targeting a field, rather than the field itself.

## Latest review and pending work

The latest fresh trio review, excluding `<equivalence-set>` semantics and
assuming scheme interpretation is separately specified, reported these
points for later consideration:

1. Whether invariant `<go>` fragments must be Boolean expressions and
   whether effects are allowed.
2. The uniqueness scope and duplicate handling of element IDs such as
   `F#id`.
3. The timing of state updates attached to a loop-head line.
4. Whether an interface-valued collection element pointing to a collection,
   such as `any(&[]int{1})`, is covered by the collection prohibition.

These are review observations, not fixes or completed specifications. The
user said they are easy to fix later; no trio changes were requested here.
Continue to follow
[`collaboration-refresh.md`](../model/meta/collaboration-refresh.md),
including its refresh interval, trust boundary, and scope rules.
