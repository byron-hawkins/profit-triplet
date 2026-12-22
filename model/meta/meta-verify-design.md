# `meta verify` design outline

## Status and scope

This is an initial, expandable design for role and access analysis in
`meta verify`, based on the reference-style role case in
[`main.go`](../../cmd/profit-triplet/main.go). It is not a complete design for
all `meta verify` features. The
[symbolic grammar](./symbolic-abstraction.bnf) and
[symbolic semantics](./symbolic-semantics.md) are authoritative; this outline
does not redefine them.

Unlike [`meta build`](./meta-build-design.md), which checks selected annotation
content from the Go compiler's perspective, `meta verify` must evaluate
annotations against concrete program flow. Successful verification must not
be confused with successful compilation, execution, or proof of properties
outside the supported analysis.

Analyze concrete uses in the selected compilation scope. Do not add
speculative checks for unused declarations or hypothetical call paths. Mark
unsupported analysis as `NYI` rather than converting implementation limits
into semantic restrictions.

## Initial case: reference-style `PriceSpanSet` role

Relevant declarations and use sites:

- [`dag-model.go`](../../internal/profit-triplet/dag-model.go) declares the
  reference-style role `singular` for `&PriceSpanSet`.
- [`main.go`](../../cmd/profit-triplet/main.go) constructs `set`, applies
  `&set becomes singular`, then calls `set.GraphWalk(input)`.
- [`dag.go`](../../internal/profit-triplet/dag.go) defines
  `NewPriceSpanSet`, `GraphWalk`, `graphStep`, and the helpers called by
  `graphStep`.

### Expected evaluation trace

1. **Resolve the declaration and role target.** Resolve `singular` as a
   reference-style role on a pointer to `PriceSpanSet`. In `main`, `&set`
   denotes the reference being tracked; the role is on that reference, not on
   the `PriceSpanSet` contents.
2. **Handle construction and initialization.** `NewPriceSpanSet()` returns a
   `PriceSpanSet` value and is called before the declared variable is in
   scope. It receives no role-bearing argument or receiver, and the reference
   role does not propagate through a return value under the call rule. Apply
   the declaration's role once `set` is in scope. The initial write is
   permitted even with a read-only role.
3. **Apply the access constraint.** Interpret `@= read` on the declaration as
   the access constraint for the `&set` reference, as specified for an
   `&v` role transition. `singular` permits reads of the reference; the
   omitted write constraint admits no roles. This forbids rebinding the
   reference, not mutation of the object it points to.
4. **Transfer into `GraphWalk`.** The call `set.GraphWalk(input)` uses
   `&set` as its pointer receiver. Because `GraphWalk` is defined in
   compilation scope, the reference-style role is sticky to its receiver.
   The method's explicit `&set is singular` agrees with the incoming role;
   it is not a conflicting transition.
5. **Follow in-scope receiver calls.** `GraphWalk` calls `set.graphStep(&i)`.
   The receiver role is sticky into `graphStep` even though that method has no
   explicit receiver-role annotation. Calls in `graphStep` to
   `set.newSpan`, `set.newTwin`, and `set.matchProxy` transfer the receiver
   role in the same way. An explicit conflicting role in a callee is an
   analysis error.
6. **Check effects at each relevant point.** Check reads and writes to each
   receiver binding against its effective access constraints. Do not treat
   writes through that reference, such as updates to `PriceSpanSet` fields or
   collections, as writes to the reference itself. The inspected receiver
   bindings are not reassigned in these methods.
7. **Respect the call boundary.** `fmt.Println(set)` is a call to code outside
   compilation scope, so the in-scope call-propagation rule does not transfer
   the role into `fmt`. Do not infer effects from the external implementation.
   Any indirect dispatch through external code is a separate scope question.

**Case result:** `singular` is not a role of the constructor call or its return
value. It is established for `&set` after initialization, then propagates to
the `GraphWalk` receiver and through its in-scope receiver calls. The
read-only constraint restricts rebinding those reference variables, while
leaving mutations of the referenced object to other applicable rules.

## General role and access evaluation

For each concrete annotated function or statement, the analysis should:

1. **Resolve annotation context.** Associate annotations with Go declarations,
   variable introductions, statements, and call sites. Resolve role
   declarations by type identity and distinguish type-style from
   reference-style roles.
2. **Seed role state.** Track the role of each relevant pointer/reference at
   program points. Apply transitions at their specified time, including the
   declaration-scope timing and initial-write exception. Preserve conditional
   roles and their conditions where the semantics require them.
3. **Propagate through dataflow.** Implement the specified assignment,
   conversion, and call transitions. At an in-scope call:
   - a reference-style role is sticky for corresponding arguments and
     receivers; reject a conflicting role explicitly assigned by the callee;
   - a type-style role requires an explicit matching role on the callee's
     corresponding parameter or receiver.
   Role transfer does not by itself establish ongoing correlation between
   differently named variables; continue tracking only where subsequent
   dataflow requires it.
4. **Join control-flow paths.** Evaluate relevant branches, loops, and exits.
   Require unambiguous role state at joins; report conflicts as analysis
   errors under the semantics. Do not assume one path's transition applies to
   all paths.
5. **Evaluate access effects.** Classify Go effects as reads and/or writes
   using Go semantics, then apply the effective access constraints:
   - for reference-style roles, inspect effects on the pointer binding itself;
     do not count mutation of reachable members as rebinding the pointer;
   - for type-style roles, inspect effects on the annotated type's direct
     members and do not count reassignment of a pointer to that type as a
     member write;
   - propagate access rules across implicit transitions; where rules
     conflict, use their lowest common denominator.
6. **Report bounded results.** Distinguish semantic violations from
   unsupported or unresolved cases. Keep diagnostics tied to the source
   annotation and concrete Go operation. Do not claim that unchecked
   annotations or out-of-scope callees were verified.

## Relationship to solver-backed induction proofs

The following is a hypothetical future integration, not a claim that the
current `meta` command has an SMT backend. Suppose `meta verify` both
discharges proof obligations with an SMT solver (or proof assistant) and
performs accurate, whole-scope role-based access checking. The role analysis
could export source-linked write-site facts as frame conditions for the
proof.

For example, the induction around
[`IsCompleteSequence`](../../internal/profit-triplet/dag-model.go) relies on
the relationship between `set.N` and `set.ItemIndex` at
[`newNode`'s return point](../../internal/profit-triplet/dag.go). The role
checks on `Node.index` and `PriceSpanSet.ItemIndex` can help establish that
the analyzed program has no unaccounted writes to those fields: `Node.index`
is read-only after initialization, while `ItemIndex` writes require the
`expanding` role. If the role checker exports its complete write-site
inventory and role state, the proof front end can reuse that evidence instead
of independently repeating the corresponding mutation and frame analysis.

This reduces the mutation/frame portion of the front-end work, but does not
discharge the induction. The proof still needs the base case, the value and
ordering of the constructed node, the exact `N` membership update, the
single increment and its ordering relative to that update, freshness, and
preservation on every relevant path. In particular, role constraints on Go
fields do not by themselves establish the effects of abstract-collection
updates such as `set.N`; those effects must also be tracked and exported if
the proof is to rely on them.

The benefit is therefore meaningful but bounded: it can avoid duplicating
write-effect and frame reasoning for role-protected state, and shared
type/control-flow/effect representations can reduce front-end plumbing. It
does not remove the need for a sound Go-to-proof-IR translation or the core
inductive argument. This design assigns no numerical effort reduction; that
would depend on how much verified role-analysis evidence the proof pipeline
can reuse.

### CFG-derived event ordering and a proof pivot

Implement event ordering early as a small, source-mapped CFG capability for
the proof's selected events, rather than postponing it until after general
expression lowering or solver integration. It is the seam that lets the
induction be split into independently checkable transitions instead of
making event effects and proof obligations accidentally interdependent.

For `newNode`, use the program point immediately before `set.ItemIndex++` as
the pivot. It is after the `node` composite-literal statement and its attached
`(+)state[set.N]: ∪ node` update, but before the counter changes. The
annotation on the increment can name the intermediate obligation, for
example:

```go
/* @-newNode#CompleteBeforeIncrement:
 *   (?)pre-condition: IsCompleteSequence(set.ItemIndex + 1, set.N.sequence(NodeIdComparator))
 */
set.ItemIndex++
```

Let `i` and `N₀` be the counter and collection at `newNode` entry. The first
proof segment uses the entry induction hypothesis to establish at the pivot
that the new node has index `i`, `set.N` is exactly `N₀` plus that node, and
the sequence is complete through `i`. The second segment establishes that
the increment changes the counter to `i + 1` without changing the node or
`set.N`, which discharges the existing return condition
`IsCompleteSequence(set.ItemIndex, set.N.sequence(NodeIdComparator))`.
The pivot condition is an obligation to prove from the preceding segment,
not an assumed fact.

The CFG event trace for the normal-return path should therefore distinguish
the construction/state-update transition, the pivot, the increment, and the
return. Treat construction and the attached state update as one transition
unless the semantics explicitly define a meaningful order between them. The
overflow panic edge occurs before the pivot and is not a normal induction
step; its treatment remains explicit in the proof's exit scope.

Prioritize this capability as a first implementation milestone:

1. Give each selected event a source-mapped AST anchor and program-point
   phase; resolve the existing construct/state and return annotations, plus
   the pivot obligation.
2. Derive their ordering and path coverage from the CFG, including the
   pre-pivot panic edge. Do not infer execution order from annotation order
   or source line numbers alone.
3. Check that the pivot separates two proof obligations and add focused
   tests that fail if the increment is moved before the state update, an
   event is skipped, or an unsupported path prevents establishing the
   ordering.
4. Only then generalize event selection and feed the resulting transitions
   to broader AC-operation and solver support.

The pivot is a CFG program point, not a global event number: branches can
skip events and loops can execute the same static event repeatedly. For
future loop proofs, represent `break`, `continue`, `return`, and panic as
distinct CFG edges and reason about per-path event occurrences. Numeric event
labels may identify proof landmarks, but CFG-derived order and path coverage
remain authoritative.

## Initial implementation decomposition

The following work items are intentionally separable for later expansion and
effort estimation.

| Work item | Initial deliverable | Estimate |
| --- | --- | --- |
| Annotation/type resolution | Resolve role declaration style, annotated variables, and concrete call/assignment sites | TBD |
| Role-state representation | Track explicit, implicit, and conditional roles at Go program points | TBD |
| Reference-style call transfer | Transfer roles to in-scope arguments and receivers; diagnose explicit conflicts | TBD |
| Type-style call transfer | Require and compare explicit callee roles | TBD |
| Access-effect analysis | Classify pointer rebinding separately from referent mutation; enforce constraints | TBD |
| Control-flow integration | Propagate and join role/access state across supported branches and loops | TBD |
| Diagnostics and tests | Attribute results to source; cover this case and focused edge cases | TBD |

No duration estimate is assigned in this outline. When estimating, record
**assistant implementation and focused-testing effort**, not hypothetical
human development time. Re-estimate after inspecting the verifier's actual
parser, type information, control-flow representation, and diagnostic
infrastructure; update estimates with observed implementation results.

## Open design questions for later expansion

- Precisely define compilation-scope membership, including selected packages,
  imported packages, generated code, and build configurations.
- Decide how concrete indirect calls, interface dispatch, callbacks, and
  external functions are represented. Do not silently infer effects from
  implementations outside scope.
- Specify the supported Go control-flow and effect subset, and how `NYI`
  results interact with verification status.
- Define how conditional roles, aliases, pointer conversions, and access-rule
  merges are represented without losing source-level identity.
- Determine how to use existing `meta` package infrastructure for Go type
  information, control-flow analysis, source mapping, and diagnostics before
  adding new machinery.

## Focused acceptance checks

- In the `main.go` case, the constructor result is not assigned `singular`;
  the role begins after the local binding is initialized.
- `GraphWalk` receives `singular` from the receiver, and its matching
  explicit `is singular` is accepted.
- `graphStep` receives `singular` without an explicit receiver annotation.
- Reassigning a reference with a read-only role is rejected, while mutation
  through the reference is not rejected by that constraint alone.
- A conflicting explicit callee role is rejected; type-style propagation
  still requires an explicit matching callee role.
