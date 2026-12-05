package dag

import (
  "fmt"
 "strings"
 "slices"
 "math"
 "github.com/rdleal/intervalst/interval"

	"demo/profit-triplet/pkg/util"
)

const MaxPrice = 10000

type Item interface {
  id() int
  Node() *Node
  Span() *Span
  Enable(to Item)
}

type Node struct {
	index  int

	Margin int
	Best   [3]int

	in  []Item
	out []Item
}

func (self *Node) String() string {
	edges := func (v []Item) string {
		if len(v) == 0 {
			return ""
		}
		list := make([]string, len(v))
		for i := range len(v) {
			list[i] = fmt.Sprintf("%v", v[i].id())
		}
		return strings.Join(list, ",")
  }
	return fmt.Sprintf("%v: %v in[%v] x out [%v]", self.index, self.Margin, edges(self.in), edges(self.out))
}

type Span struct {
  node *Node
	twins []*Twin

  Price int
  Bound int
}

func (self *Span) String() string {
  return fmt.Sprintf("%v [%v - %v]", self.node, self.Price, self.Bound)
}

func (self *Span) id() int { return self.node.index }
func (self *Span) Node() *Node { return self.node }
func (self *Span) Span() *Span { return self }

func (self *Span) Bounded() (bool) { return self.Bound < unbounded }

type Twin struct {
  node *Node
  span *Span
}

func (self *Twin) String() string { return self.span.String() }

func (self *Twin) id() int { return self.node.index }
func (self *Twin) Node() *Node { return self.node }
func (self *Twin) Span() *Span { return self.span }

// TODO: no `set` or `proxy` here for the annotations

/* @-Span.Link() */
func (span *Span) Link(proxy Item) {
  /* @-Item.Link#Truncate:
   *   (?)pre-condition: span.Bound > proxy.Span().Price
   */
  span.Bound = proxy.Span().Price
  /* @-Item.Link#Walk: loophead, predicate */
  for _, ego := range span.twins {
		/* @-Item.Link#Enable: call
     *   (?)pre-condition[LRGR]: ego.id() < proxy.id()
     *   (?)pre-condition: ego.Price == ego.Price
     *   (?)post-condition[LRGR]: PurchaseStepwiseReachable(ego, proxy)
     */
    ego.Enable(proxy)
  }
}

type PriceScope interface {
  MatchProxy(Item, Item) (error)
}

const unbounded = math.MaxInt32

// Note: unsafe for concurrent execution

/* @={N *Node}
 * @={S *Node}
 * @={T *Node}
 */
type PriceSpanSet struct {
  ItemIndex int
  roots []Item
  all []*Node     /* @== as N */
  tree *interval.SearchTree[*Span,int]   /* @== data-model: SpanSet */
}

func (set *PriceSpanSet) Contains(span *Span) bool {
  _, found := set.tree.Find(span.Price, span.Bound)
  return found
}

func compare (a, b int) int { return a - b }
func compare_items[I Item] (a, b I) int { if a.Span().Price == b.Span().Price { return a.Span().Bound - b.Span().Bound } else { return a.Span().Price - b.Span().Price; } }

// TODO: somehow alias to NewSpanSet() to refresh its data-model
/* @-NewPriceSpanSet() */
func NewPriceSpanSet() (PriceSpanSet) {
  /* @-NewPriceSpanSet#Construct: alias tree.{model} */
  return PriceSpanSet { roots: make([]Item, 0), tree: interval.NewSearchTree[*Span,int](compare) }
}

/* @-Node#Constructor:
 *   (?)pre-condition[IIP]: (set.ItemIndex < math.MaxInt32) && (set.ItemIndex >= 0)
 */
func (set *PriceSpanSet) NewNode(margin int) (*Node) {
  /* @-NewNode#WatermarkBound */
  if set.ItemIndex == math.MaxInt32 { panic("Error: PriceSpanSet.ItemIndex overflow") }

  /* @-NewNode#Construct:
   *   (?)post-condition: node.Margin == margin && node.best == [3]int{ margin, 0, 0 } && len(node.in) == 0 && len(node.out) == 0
   *   (+)state[N]: ∪ node
   */
  node := &Node {
		set.ItemIndex,
		margin,
		[3]int{ margin, 0, 0 },
		make([]Item, 0),
		make([]Item, 0),
	}
  set.ItemIndex++
  /* @-NewNode#UniverseAppend: call */
  set.all = append(set.all, node)
  return node
}

/* @-PriceSpanSet.NewSpan() */
func (set *PriceSpanSet) NewSpan(input *util.Input) (*Span, error) {
	/* @-PriceSpanSet.NewSpan#Construct:
   *   (+)state[S]: ∪ span.node
   */
  span := &Span { set.NewNode(input.Margin), make([]*Twin, 0), input.Price, unbounded }
	/* @-PriceSpanSet.NewSpan#Insert: call
   *   (!)pre-condition[TUS]: !set.ContainsItem(item)
   *   (?)post-condition[TUS]: e != nil || slices.Contains(set.tree.SpanSet, span)
   *   (?)post-condition[MPCI]: e != nil || MatchIncludes(set.tree.{model}, span)
   */
  e := set.tree.Insert(input.Price, unbounded, span)
	/* @-PriceSpanSet.NewSpan#return */
  return span, e
}

/* @-PriceSpanSet.NewTwin() */
func (set *PriceSpanSet) NewTwin(input *util.Input, span *Span) (*Twin) {
	/* @-PriceSpanSet.NewTwin#Construct:
   *   (+)state[T]: ∪ twin.node
   */
  twin := &Twin { set.NewNode(input.Margin), span }
	/* @-PriceSpanSet.NewTwin#Join */
  span.twins = append(span.twins, twin)
	/* @-PriceSpanSet.NewTwin#return */
  return twin
}

/* @-PriceSpanSet.MakeTwin() */
func (set *PriceSpanSet) MakeTwin(source *Span, span *Span) {
	/* @-PriceSpanSet.MakeTwin#Construct:
   *   (+)state[T]: ∪ source.node
   */
  twin := &Twin { source.node, span }
  span.twins = append(span.twins, twin)
  span.twins = append(span.twins, source.twins...)
  for _, incoming := range source.node.in {
    index := -1
    for i, o := range incoming.Node().out {
      if o.id() == twin.id() {
        index = i
        break
      }
    }
    if index < 0 { panic("DAG edge destination not found in edge source list") }
    incoming.Node().out[index] = twin
  }
}

// (?)post-condition: len(to.out) == 0 && slices.Contains(from.out, to) && slices.Contains(to.in, from)

/* @-Span.Enable():
 *   (?)pre-condition[DMSG]: len(to.out) == 0 && from != to && from.index < to.index && from.Span().Price < to.Span().Price
 *   (?)pre-condition[DMG]: DirectedMonotonicSubGraphs(from)
 *   (?)post-condition[DMG]: DirectedMonotonicSubGraphs(from)
 */
func (from *Span) Enable(to Item) {
	/* @-Item.Enable#out: call */
	from.node.out = append(from.node.out, to)
	/* @-Item.Enable#in: call */
	to.Node().in = append(to.Node().in, from)
}

/* @-Twin.Enable():
 *   (?)pre-condition[DMSG]: len(to.out) == 0 && from != to && from.index < to.index && from.Span().Price < to.Span().Price
 *   (?)pre-condition[DMG]: DirectedMonotonicSubGraphs(from)
 *   (?)post-condition[DMG]: DirectedMonotonicSubGraphs(from)
 */
func (from *Twin) Enable(to Item) {
	/* @-Item.Enable#out: call */
	from.node.out = append(from.node.out, to)
	/* @-Item.Enable#in: call */
	to.Node().in = append(to.Node().in, from)
}

func (set *PriceSpanSet) String() string {
	lines := []string { fmt.Sprintf("• PriceSpanSet:") }
	set.tree.InOrderTraverse(func (base int, bound int, span *Span) error {
		lines = append(lines, fmt.Sprintf("• %v", span))
  	return nil
  })
	return strings.Join(lines, "\n")
}

/* @-PriceSpanSet.GraphWalk():
 *   (?)pre-condition: PriceBounds(input)
 *   (?)pre-condition: InputSizeBounds(set.ItemIndex, set.tree.{model}, input)
 *   (?)pre-condition: set.ItemIndex > 0 || len(set.tree.SpanSet) == 0
 *   (?)post-condition: PurchasableTriosOnPaths(set.all)
 *   (?)post-condition: AllPathTriosPurchasable(set.tree.{model})
 */
func (set *PriceSpanSet) GraphWalk(input []util.Input) {
	/* @-PriceSpanSet.GraphWalk#EachInput: loophead, predicate
   *   (?)pre-condition: TreeUniqueSpans(set.tree.{model})
   *   (!)post-condition: TreeUniqueSpans(set.tree.{model})
   */
	for _, i := range input {
		/* @-PriceSpanSet.GraphWalk#Step: call
     *   (!)pre-condition: TreeUniqueSpans(set.tree.{model})
     */
    set.GraphStep(&i)
	}

	fmt.Println(set)
}

// • price bound can't increase
// • every existing item is either ignored (unmatched), base-matched at item.Span().Price, or proxied at item.Span().Price
// •

/* induction goals:
   • MPCI
   • MPCG
   • GRGU
 */

/* @-PriceSpanSet.GraphStep():
 *   (?)pre-condition: func () bool { for _, e := range set.tree.SpanSet { for t := e; t != nil; t = t.twin { if t.index >= item.index { return false } } }; return true }()
 *   (?)pre-condition: DirectedMonotonicGraph(set.roots)
 */
func (set *PriceSpanSet) GraphStep(input *util.Input) {
	/* @-PriceSpanSet.GraphStep#TreeQuery: call
   *   (?)post-condition[TUS]: !slices.Contains(matches, item)
   */
	matches, matched := set.tree.AllIntersections(input.Price, input.Price)

  var tail *Span
  end := len(matches)-1
	/* @-PriceSpanSet.GraphStep#TreeQueryMatchCheck: predicate */
	if matched { tail = matches[end] }

  var item Item
  if tail != nil && tail.Price == input.Price && !tail.Bounded() {
    matches = matches[:end]
		/* @-PriceSpanSet.GraphStep#Splice: call
     *   (?)post-condition[TUS]: HasAlterEgo(match, item.id())
     *   (?)post-condition[TCU]: TwinChainUnique(match)
     *   (?)post-condition[TUS]: TreeExcludesTwins(set, match)
     */
    item = set.NewTwin(input, tail)
  } else {
    var e error
    item, e = set.NewSpan(input)
    if e != nil {
      fmt.Println("Error: failed to insert a new Span for input ", input.Price, " @ ", input.Margin)
      panic(e)
    }
  }

  /* @-PriceSpanSet.GraphStep#CheckMatches:
   *   (?)pre-condition: MinimalPriceCompatibleIntersection(set.tree.{model}, matches, item)
   */
  if len(matches) > 0 {
	  /* @-PriceSpanSet.GraphStep#EachMatch: loophead, predicate
     *   (?)pre-condition[LRGR]: ExcludedReachProxy(set.tree.{model}, matches, item)
     */
		for _, match := range matches {
	    /* @-PriceSpanSet.GraphStep#FauxMatch: predicate */
      if match.Bound == input.Price {
	      /* @-PriceSpanSet.GraphStep#SkipFauxMatch:
         *   (?)pre-condition[GRGU]: func () bool { if len(match.Node().out) == 0 { return false }; for _, o := range match.Node().out { if o.Span().Price == input.Price { return true } }; return false }()
         */
        continue
      }
			/* @-PriceSpanSet.GraphStep#MatchBoundCheck: predicate
       *   (?)pre-condition[GRGU]: !slices.Contains(set.roots, match) || match.Span().Price < item.Span().Price
       */
			if input.Price > match.Price {
				e := error(nil)
        // TODO: kind of weird to post-condition a match that may now have been transformed in MakeTwin()
				/* @-PriceSpanSet.GraphStep#MatchProxy: call
         *   (?)post-condition: match.Bound == input.Price
         *   (?)post-condition: HasAlterEgoAt(set.tree.{model}, match)
         */
				e = set.MatchProxy(match, item)   // S => T: MatchProxy never performs T ∪ i | i ∈ ∅
				/* @-PriceSpanSet.GraphStep#MatchReplaceErrorCheck: predicate */
				if e != nil {
					/* @-PriceSpanSet.GraphStep#MatchReplaceError: panic */
					panic(e)
				}
			} else {
				/* @-PriceSpanSet.GraphStep#CheckSameInterval: predicate
         *   (?)pre-condition: input.Price == match.Price
         */
        /* @-PriceSpanSet.GraphStep#ForkSamePriceCheck: predicate, call */
        if len(match.Node().in) == 0 {
          /* @-PriceSpanSet.GraphStep#ForkSamePriceRoot: call
           *   (?)pre-condition: slices.Contains(set.roots, match)
           *   (?)pre-condition[MPCI]: len(set.roots) > 0 && set.roots[len(set.roots)-1] == match
           *   (?)post-condition[MPCI]: PriceCompatibleRange(set.ItemIndex, item, item.Span().Base + 1, item.Span().Bound)
           *   (?)post-condition[MPCG]: func() bool { for _, i := range set.roots { if @PriceCompatibleItems(i, item) { return false } }; return true }()
           */
          set.roots = append(set.roots, item)
        } else {
          /* @-PriceSpanSet.GraphStep#ForkSamePrice: loophead, predicate, call */
          for _, ego := range match.twins {
            for _, predecessor := range ego.Node().in {
              /* @-PriceSpanSet.GraphStep#ForkSamePriceSuperseded */
              ptail := predecessor.Node().out[len(predecessor.Node().out)-1]
              if ptail.Span().Bound < input.Price {
                /* @-PriceSpanSet.GraphStep#SkipSamePriceProxied:
                 *   (?)pre-condition[LRGR]: predecessor.Span().Bound < item.Span().Price && ptail.Span().Price < item.Span().Price
                 *   (?)pre-condition[LRGR]: PurchaseStepwiseReachable(ptail, item)
                 */
                continue /* already proxied by a subsequent lesser price */
              }
              if ptail == ego {
                /* @-PriceSpanSet.GraphStep#BranchSamePrice: call
                 *   (!)pre-condition[LRGR]: predecessor.Span().Price < item.Span().Price && predecessor.Span().Bound == item.Span().Price
                 */
                predecessor.Enable(item)
              } else { /* `ptail` must be some other ego */
                /* @-PriceSpanSet.GraphStep#SkipSamePriceDuplicate:
                 *   (?)pre-condition[LRGR]: HasAlterEgo(match, ptail.id())
                 */
                _ = ptail
              }
            }
          }
        }
			}
		}
	} else {
	  /* @-PriceSpanSet.GraphStep#Root:
     *   (?)pre-condition[MPCI]: len(set.roots) == 0 || set.roots[len(set.roots)-1].Span().Price > item.Span().Price
     *   (?)post-condition[MPCI]: PriceCompatibleRange(set.ItemIndex, item, item.Span().Price + 1, item.Span().Bound)
     *   (?)post-condition[MPCG]: func() bool { for _, i := range set.roots { if @PriceCompatibleItems(i, item) { return false } }; return true }()
     *   (?)pre-condition[GRGU]: func () bool { for _, root := range set.roots { if root.Span().Price <= item.Span().Price { return false } }; return true }()
     */
    set.roots = append(set.roots, item)
  }
  /* @-PriceSpanSet.GraphSet#exit:
   *   (?)post-condition: LesserRootsGraphReachable(set.roots, item)
   *   (?)post-condition: GreaterRootsGraphUnreachable(set.roots, item)
   */
  _ = item
}

// possible induction goal: MinimalPriceCompatibleGraph (MPCG)
// - no forward edges
// - all paths price compatible
// - always price compatible on paths

/* @-PriceSpanSet.MatchProxy() */
func (set *PriceSpanSet) MatchProxy(match *Span, proxy Item) (error) {
	/* @-PriceSpanSet.MatchProxy#Delete: call
   *   (!)pre-condition[TUS]: TreeExcludesTwins(set, match)
   *   (+)state[S]: \ match.node
   */
	set.tree.Delete(match.Span().Price, match.Span().Bound)
  /* @-PriceSpanSet.MatchProxy#FindSameInterval: call */
	existing, twinned := set.tree.Find(match.Price, proxy.Span().Price)
	/* @-PriceSpanSet.MatchProxy#Link: call
   *   (?)pre-condition: !twinned || (existing.Span().Bound - existing.Span().Price) < (match.Span().Bound - match.Span().Price)
   *   (!)pre-condition[LRGR]: TwinsProxied(existing, proxy)
   *   (?)post-condition[LRGR]: TwinsProxied(match, proxy)
   */
  match.Link(proxy)
	/* @-PriceSpanSet.MatchProxy#CheckSameInterval: predicate */
	if twinned {
		/* @-PriceSpanSet.MatchProxy#MakeTwin: call */
    set.MakeTwin(match, existing)
	  /* @-PriceSpanSet.MatchProxy#ElideSameInterval */
    return nil
  } else {
		/* @-PriceSpanSet.MatchProxy#Insert: call
     *   (?)pre-condition[TUS]: !set.ContainsItem(match)
     *   (?)pre-condition[TUS]: match != proxy
     *   (+)state[S]: ∪ match.node
     */
		return set.tree.Insert(match.Price, match.Bound, match)
	}
}

func Purchasable(items []Item) (bool) {
	switch len(items) {
	case 0:
		return false
	case 1:
		return true
	}

	indexer := func(a, b Item) int {
		return int(a.id() - b.id())
	}
	slices.SortFunc(items, indexer)
	for i := range (len(items)-1) {
		if items[i].Span().Price >= items[i+1].Span().Price {
			return false
		}
	}
  return true
}
