# `meta scheme`: property-first analysis outline

## Status and scope

This is a proposed design, not an implemented command or an extension of the
current annotation grammar. The proof-scheme syntax, semantics, artifact
format, and division of work between `meta scheme` and later `meta` stages
are **pending**. The existing [grammar](./symbolic-abstraction.bnf) and
[semantics](./symbolic-semantics.md) remain authoritative.

The initial objective is to generate a source-linked proof plan and local
analysis obligations for concrete goals in the selected compilation scope.
Start with the smallest fully defined subset needed for an actual goal; do
not first build a general Go dataflow abstraction. Unsupported encountered
constructs should result in source-located `NYI` or unresolved obligations,
not new semantic restrictions or silently omitted behavior.

`meta scheme` is distinct from the compile-only checks in
[`meta build`](./meta-build-design.md) and from the role and access analysis
outlined for [`meta verify`](./meta-verify-design.md). Whether local
obligations are partially discharged by `meta scheme` or entirely by later
stages is pending. No stage should describe an unresolved plan as a proof.

## Property-first workflow

For each selected property `X`, analyze changes to the state on which `X`
depends, rather than first modeling every behavior of every statement.

1. **Identify the footprint.** Resolve the relevant objects, locations,
   abstract-collection membership, and values read by `X`. Record the
   program points and object instances to which they refer. A property may
   depend on a binding as well as a field, or on all members of a collection;
   include changes that alter which locations the property observes.
2. **Trace possible aliases on demand.** Starting with those objects and
   locations, follow relevant assignments, arguments, receivers, returns,
   interfaces, containers, and other concrete operations as needed. Track
   possible aliases conservatively across the selected paths and calls.
   The initial implementation may handle only a small subset; an unresolved
   flow remains an obligation or `NYI`.
3. **Identify potential writers.** Find concrete operations that could affect
   the footprint through the objects or their possible aliases. Include
   abstract-collection state updates and effects of calls. Reuse verified
   role/access facts where available, but do not assume that a role
   constraint alone identifies all writes or controls collection updates.
4. **Apply a CFG litmus test.** At each relevant step `S`, determine whether
   its effects can intersect the footprint. Classify `S` as preserving `X`,
   potentially changing `X`, or unknown. A potentially changing step needs
   further analysis to establish its effect; it is not itself a
   counterexample.
5. **Generate proof obligations.** Record the event ordering, base and step
   cases, frame continuity, and all unresolved local checks needed for the
   goal. Later analysis can refine the footprint and alias candidates on
   demand rather than requiring complete answers at the outset.

This orientation is an analysis strategy, not an assumption that all aliases
or writers can be enumerated cheaply. A search that cannot rule out an alias
must preserve that uncertainty; absence of a discovered alias is not proof
of absence. Include effects of operand evaluation and indirect calls where
relevant. Any explicitly unsupported feature encountered on a required path,
such as `defer` in an initial subset, must not be silently skipped.

For example, if `X` depends only on the integer field `c.Index`, an
`append` assigning a slice to an unrelated local variable does not itself
write that field. If evaluating its operands has no relevant side effects,
and the slice binding, backing array, and membership are outside `X`'s
footprint, the step preserves `X` without exploring every slice element.
This conclusion does not apply when the property or a relevant alias does
depend on those slice effects.

## Control flow and proof boundaries

Use source-linked CFG regions to establish ordering and path coverage for
the selected events. A region can represent one entry and multiple exits
without enumerating every path. Preserve relevant branches, calls, normal
returns, and exceptional exits. A path or call may be summarized as
frame-preserving only when analysis or a trusted model establishes the
required frame; otherwise retain an obligation.

Loops require explicit treatment: cutpoints and obligations must cover
entry and preservation over every iteration, not just loop-free paths
through the body. `break`, `continue`, return, and panic have distinct
control-flow effects. The goal must specify which exits and reachable states
it covers. CFG sharing can avoid explicit path enumeration, but does not
guarantee that alias analysis, joins, or solver queries are inexpensive.

For calls outside compilation scope, use the declared data model as the
trusted analysis contract; do not inspect the modeled implementation to
validate it. A missing model or a model that does not establish a needed
effect or frame leaves the affected obligation unresolved. In-scope calls
need body analysis or justified summaries. Exact compilation-scope and
call-summary rules are pending.

## Example: `IsCompleteSequence`

The experimental `ICS` scheme in
[`dag-model.go`](../../internal/profit-triplet/dag-model.go) and its
annotations in [`dag.go`](../../internal/profit-triplet/dag.go) suggest a
concrete first target. They are a draft, not an already valid proof scheme.

The property footprint includes `set.ItemIndex`, the membership of `set.N`,
and the `index` values of nodes in `N`. The base is the constructor's
empty collection and zero counter. The proposed transition includes adding
the freshly constructed node to `N` and incrementing the counter. The
analysis must establish their ordering and effects on every covered step
path, as well as the relation between the hypothesis at `graphStep` entry
and its conclusion at `CheckMatches`.

The conclusion occurs before the remainder of `graphStep`. A separate frame
obligation must therefore cover the path from that conclusion to the next
applicable hypothesis, including intervening calls and loop control. Treat
panic paths according to the stated proof scope, not as normal returns.
Resolving collection ordering, comparator semantics, freshness, integer
bounds, and the precise induction scheme remains proof work; role checking
alone does not establish these facts.

## Artifacts, diagnostics, and later stages

An initial scheme artifact can use versioned JSON to retain source and build
context, goal/component references, declared relationships, assumptions,
and deferred obligations. Preserve enough information for later stages to
detect stale source or configuration. Artifact details and whether to split
the scheme and local-analysis results into separate files are pending.

Structurally invalid or ambiguous annotations must be diagnosed; a partial
artifact, if produced, must say it is incomplete. Include an obligation to
establish that all relevant paths and effects are covered: a list of known
obligations is not evidence that no others exist. For an unresolved alias or
effect, report the property, CFG location, known relevant object or location,
and the specific unresolved flow. Do not claim that a list of known aliases
is exhaustive when analysis stopped early.

Keep the proof representation backend-neutral. Z3 is a likely initial
backend while schemes remain relatively simple: a later verifier can
translate discharged local facts and remaining obligations to its solver
language. A proof assistant such as Lean or Rocq may provide a better
interface for more complex induction schemes, including quantified
hypotheses, well-founded induction, and dependent goals. The backend choice
does not eliminate the need for a faithful translation of Go and annotations;
the interface and encodings remain pending.

`PROVED` requires complete, sound coverage and discharge of the obligations
under the recorded assumptions; unsupported constructs, missing facts, or
solver `unknown` remain `UNKNOWN`. A solver counterexample must be
distinguished from an abstract counterexample that still needs validation.

## Initial implementation milestones

1. **Scheme extraction:** agree on the minimal goal/component syntax; parse
   concrete annotations and emit an explicitly unverified, source-linked
   scheme with deferred coverage and local-analysis obligations.
2. **Event-order pivot:** construct the small CFG region around the selected
   `ICS` transition events, preserving branches and exits, before expanding
   into general expression or solver support.
3. **Property-first litmus:** support direct locals and fields and the
   concrete `ICS` collection update; report unresolved alias and call flows
   explicitly. Add further cases only when a concrete goal requires them.
4. **Later verification:** discharge frame, coverage, and induction
   obligations with supported local analysis and a solver. The interface,
   exact supported subset, and solver encoding are pending.

Focused tests should exercise each newly supported effect or alias case,
including an unrelated operation that preserves the footprint, an actual
write through an alias, a branch or loop requiring coverage, and an
unsupported or unresolved case that must not produce a successful proof.

## Pending design decisions

- The goal-bound component grammar and its semantics, including B/H/T/C
  composition, alternative paths, repeated components, and induction scope.
- Precise footprint and alias representations, call/context sensitivity,
  role/access integration, and the supported Go and abstract-collection
  operations for the first concrete goal.
- CFG region, loop-cutpoint, exceptional-exit, and event-timing semantics.
- Scheme/local-analysis artifact schemas, source identity, status and
  diagnostics, and the division between `meta scheme` and later stages.
- Solver interface, state/collection encodings, proof budgets, and
  treatment of inconclusive results.
