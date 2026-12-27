# Conditional induction providers

## Status and motivation

This is a design proposal, not current grammar or implemented behavior. It
extends the induction ideas in [symbolic-induction-scheme.md](./symbolic-induction-scheme.md);
the existing [grammar](./symbolic-abstraction.bnf) and
[semantics](./symbolic-semantics.md) remain authoritative.

The `SpanOrTwin` (`SoT`) sketch illustrates the problem. An outer induction
follows input processing through `graphStep`. Inside that step, the match
loop may call `matchProxy` repeatedly, temporarily removing a node from `S`
before restoring it to `S` or moving it to `T`. An outer step that describes
only node creation cannot account for those changes by itself.

One option is to describe both inductions under `SoT`; another is a separate
inner goal. Sharing a goal does not eliminate the proof that outer facts
establish the inner base or that inner results establish the outer conclusion.
A separate, conditional provider makes this interface explicit and may be
reused. It does not automatically make verification cheaper.

## Proposed contract

Let a hypothetical goal `MatchesMayTwin` (`MMT`) assert:

- `S` and `T` are disjoint.
- `N` is the union of `S` and `T`.

A provider exports a conditional fact about a specified program region:

```text
requires: MMT(N, S, T) at region entry
ensures:  MMT(N, S, T) at region exit
```

The base is an **assumption for the provider's conditional proof**, not an
unconditional program fact. The provider proves that its exported conditions
hold at the covered exits, assuming its requirements at entry. A consumer
proves those requirements at its application site, then may use the proved
exit conditions. Proof dependencies must not justify an unconditional result
by assuming that same result; using the outer induction hypothesis to
establish an inner contract's requirements is a conditional application.

The provider can declare multiple requirements and exports. Each export is
an independent proof obligation: it may follow from the induction, a
separately established result, or a proved frame. Declaring a fact does not
prove it. The consumer may use any exported facts and ignore the rest.
Nothing else is presumed preserved without a proved frame or other evidence.

## Example interface

For illustration, take the contract region to be the match loop, **after**
the new node and its span or twin have been created. The following is
conceptual notation, not current annotation syntax; additional requirements
may be necessary for this loop:

```text
MMT.preserveMatches(set):
  requires MatchesMayTwin(set.N, set.S, set.T)
  requires IsCompleteSequence(set.ItemIndex, set.N)
  ensures  MatchesMayTwin(set.N, set.S, set.T)
  ensures  IsCompleteSequence(set.ItemIndex, set.N)
```

The common vocabulary is ordinary typed predicate functions. At application,
the consumer binds `set` to the relevant receiver. The same object is
referenced throughout, but its collections and fields are read in the entry
state for requirements and in the exit state for exports. Entry snapshots
needed for relational facts must be explicit; they are not implied by
passing a mutable collection.

At the same state, `MMT` and `IsCompleteSequence` together imply the current
`SpanOrTwin` predicate. Thus, if the consumer establishes the requirements,
it can combine the two exports to substantiate its conclusion. Alternatively,
it could prove the sequence property separately and use only the `MMT`
export. An `apply` is proof composition, not a Go call returning values.

The current `SpanOrTwin` predicate alone does **not** establish `MMT`: it
checks the length of `N` but not that its members are in `S` or `T`.
Consequently, a consumer that requires `MMT` needs additional evidence. The
example contract also does not claim that its requirements are sufficient
to prove the actual match loop.

## Binding and composition

The existing annotation containers may be reused:

- A `<goal-annotation>` could declare a conditional base and name an export.
- An `<element-annotation>` could supply entry requirements as
  preconditions and exported exit facts as postconditions.
- The consumer's transition expression could refer to the named export;
  an application binds the provider's parameters and program region.

For example, `(-)assume: B => H` and
`(?)export preserve: PriceSpanSet.graphStep#EachMatch` are possible new
rules, **not valid syntax today**. One simple export convention would include
all preconditions and postconditions of the selected element. If consumers
should not inherit every precondition, individual conditions need a way to
be selected. Adding conditional bases, exports, and applications requires
grammar and semantics extensions even if no new top-level annotation kind
is introduced.

A summary is a region-level proof result, not an ordinary one-line state
transition. Its entry, exits, parameter bindings, and covered state changes
must be defined so the outer scheme can use it without hiding interference.
If `MMT` begins at `graphStep` entry, its summary includes node creation as
well as the match loop; an outer traversal must not count that region twice.
If the summary covers only the match loop, the outer proof must establish
its requirements after node creation.

The inner induction must handle its iteration paths, including `continue`.
Under current loophead semantics, preconditions are evaluated once on loop
entry and postconditions at each loop exit, including panic; `continue`
within the loop is not an exit. A loop inside a conditional is not entered
at all on the bypass path, which the consumer must also cover. The contract
must specify its actual exit coverage consistently with those rules.

## Validation and verification

`meta scheme` can check the structure, references, bindings, and supported
composition without proving the provider or dispatching verification.
Verification must establish the provider's conditional result, the
consumer's entry requirements, and the implication from exports to the
consumer's conclusion. The current simplified induction semantics do not yet
define this composition; the unfinished equivalence-set semantics are not
a substitute for a conditional preservation contract.
