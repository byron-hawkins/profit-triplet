# Proof sketch: node IDs are strictly sequential

## Goal

For every call to `PriceSpanSet.graphStep` reached from `main()` through
`PriceSpanSet.GraphWalk`, at call entry:

1. Distinct nodes in the receiver's abstract set `N` have distinct `index`
   values.
2. The abstract cardinality of `N` equals `set.ItemIndex`.

The proof uses the established `&set becomes singular` role to identify the
receiver throughout this call path. That role does not establish either
property about `N` or `ItemIndex`.

**Status:** This is a proof sketch; the obligations below have not yet been
fully discharged.

## Strengthened induction invariant

The two goal properties alone do not ensure that the next assigned index is
unused. Strengthen them to:

> The mapping `n ↦ n.index` is a bijection from `N` onto
> `{0, 1, …, set.ItemIndex − 1}`.

For `set.ItemIndex == 0`, the range is empty. This invariant implies both
goal properties and ensures the next assigned index is fresh among existing
node indices.

## Base case: first `graphStep` call

The abstract collections declared on `PriceSpanSet` start empty, so
`N == ∅` for a fresh instance. `NewPriceSpanSet` omits `ItemIndex` from its
struct literal, so Go initializes it to zero. The index mapping is therefore
a bijection from the empty `N` onto the empty range.

`GraphWalk` reaches `graphStep` only from its input loop. Thus the base case
establishes the goal at the first call reached from `main()`.

## Preservation across one `graphStep`

Assume the strengthened invariant at the start of a `graphStep` call, and
write `i` for the current `set.ItemIndex`.

### Effects before node creation

`graphStep` first calls `set.tree.AllIntersections`. Its declared
`ActivePriceTree` model reads the model set and constructs a result slice; it
does not change `N` or `ItemIndex`.

The function then takes one of two paths:

- `set.newTwin`, which calls `set.newNode`; or
- `set.newSpan`, which also calls `set.newNode`.

Thus every path that proceeds past node creation invokes `newNode` exactly
once.

### `newNode` transition

At entry to `newNode`, the induction hypothesis says the existing node
indices are exactly the range `0` through `i − 1`. The constructor assigns
the new node `index: set.ItemIndex`, so its index is `i`. Its `(+)state[N]`
annotation adds that node to `N`; the subsequent `set.ItemIndex++` changes
the counter to `i + 1`.

The new node has a fresh pointer identity, and its index `i` is not in the
old range. Therefore the updated index mapping is a bijection from the
updated `N` onto `{0, 1, …, i}`. This re-establishes the strengthened
invariant with the updated `ItemIndex`.

The `newNode` guard prevents incrementing beyond `math.MaxInt32`. If the
guard panics, `graphStep` does not return to the `GraphWalk` loop for another
call.

### Remaining `graphStep` effects

After the `newNode` call, the remaining code in `graphStep` does not update
`N` or `ItemIndex`. In particular, `makeTwin` creates a `Twin` using an
existing `source.node`; it does not allocate another `Node` or add one to
`N`. Other role, tree, root, and graph-link operations do not update these
two components.

If `newSpan`'s tree insertion returns an error, `graphStep` panics and does
not return to the loop for another call. Every normal return therefore
preserves the strengthened invariant for the next iteration.

## Induction over the `GraphWalk` loop

The first call is covered by the base case. For each subsequent call, the
previous `graphStep` returned normally and preserved the strengthened
invariant; the loop proceeds to its next input and calls `graphStep` again.
By induction, the strengthened invariant holds at the start of every
`graphStep` call reached from `main()` through this loop.

## Conclusion

At each such call entry, the node indices form a bijection with
`{0, 1, …, set.ItemIndex − 1}`. Hence distinct nodes in `N` have distinct
indices, and the cardinality of `N` is `set.ItemIndex`.

## Source and semantic dependencies

- [`main.go`](../../cmd/profit-triplet/main.go): establishes the
  `PriceSpanSet` instance and calls `GraphWalk`.
- [`dag.go`](../../internal/profit-triplet/dag.go): declares `N`, initializes
  `ItemIndex`, implements `newNode`, and contains the `GraphWalk` to
  `graphStep` call path.
- [`dag-model.go`](../../internal/profit-triplet/dag-model.go): defines the
  `AllIntersections` model operation used by `graphStep`.
- [`symbolic-semantics.md`](../meta/symbolic-semantics.md): specifies that
  each abstract collection starts empty and that state annotations update
  that collection.
