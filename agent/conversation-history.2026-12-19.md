# Project conversation history - reference roles and sequential node IDs

Summary of discussion after the
[December 17 journal](./conversation-history.2026-12-17.md), recorded
December 19, 2026. Re-read the current
[BNF](../model/meta/symbolic-abstraction.bnf) and
[semantics](../model/meta/symbolic-semantics.md) before relying on earlier
descriptions; these are the authority and may be amended.

## Access constraints and call propagation

- The amended reference-style access rule distinguishes rebinding a pointer
  from mutating its referent. It observes effects on the pointer itself and
  ignores effects on members reachable through it. Thus a readonly reference
  may still be used to mutate the referenced object, subject to other
  applicable constraints.
- Call propagation now differs by role style. For a call to a function in
  compilation scope, a reference-style role is sticky for corresponding
  arguments and receivers; a conflicting role explicitly assigned by the
  callee is an analysis error. Type-style roles require an explicit matching
  callee role.
- In `main.go`, `NewPriceSpanSet()` returns a value and receives no role-bearing
  argument or receiver. `&set becomes singular` applies after `set` is in
  scope. The role then reaches `GraphWalk`'s receiver; its explicit
  `&set is singular` agrees. The role also reaches `graphStep` and its
  in-scope receiver calls without requiring explicit receiver-role
  annotations there.
- The initial
  [`meta verify` design outline](../model/meta/meta-verify-design.md) records
  this case and general role/access evaluation steps. Its effort estimates
  remain pending.

## Sequential node-ID proof sketch

- The requested goal is scoped to the start of each `graphStep` call reached
  from `main()` through the `GraphWalk` input loop: IDs are unique in `N`, and
  the cardinality of `N` equals `set.ItemIndex`.
- The established `singular` role identifies the receiver through this call
  path but does not establish either state property.
- The proof sketch strengthens the induction invariant: `n ↦ n.index` is a
  bijection from `N` onto `{0, 1, …, set.ItemIndex − 1}`. This makes the next
  assigned index fresh and implies both requested properties.
- The base case uses the abstract-collection rule that `N` starts empty and
  Go's zero initialization of the constructor's omitted `ItemIndex` field.
  Each normal `graphStep` path creates exactly one node through `newNode`,
  whose index is the old `ItemIndex`, adds it to `N`, then increments the
  counter. `makeTwin` reuses an existing node and does not add another `N`
  member. A normal return therefore preserves the strengthened invariant for
  the next loop iteration.
- The sketch is recorded in
  [`node-id-strictly-sequential.md`](../model/proof/node-id-strictly-sequential.md)
  and is explicitly not marked as a completed proof.

## Changes and validation

- Added the two design/proof documents linked above. No Go source was changed.
- These were documentation-only changes; no tests were run.
