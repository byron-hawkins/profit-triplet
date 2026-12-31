/* symbol table:
   • using Є as ∈
 */
package dag

import (
  "fmt"
 "strings"
 "slices"
 "math"
 "maps"
 "github.com/rdleal/intervalst/interval"

	"demo/profit-triplet/pkg/util"
)

/* artificial null use of import */ var _ = maps.All[map[int]int]

const MaxPrice = 10000

/* @== roles: {fresh, attached, detached, twinned} */
type Item interface {
  id() int
  Node() *Node
  Span() *Span
  Enable(to Item)
}

/* @== roles: {active} */
type Node struct {
	index  int  /* @= read */

	Margin int     /* @= read */
	Best   [3]int  /* @= read, write */

	in  []Item  /* @= read, write */
	out []Item  /* @= read, write */
}

func (self *Node) id() int { return self.index }  /* interface Indexed */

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
  node *Node    /* @= read */
	twins []*Twin /* @= read */

  Price int /* @= read */
  Bound int /* @= read, write {detached} */
}

func (self *Span) String() string {
  return fmt.Sprintf("%v [%v - %v]", self.node, self.Price, self.Bound)
}

func (self *Span) id() int { return self.node.index }
func (self *Span) Node() *Node { return self.node }
func (self *Span) Span() *Span { return self }

func (self *Span) Bounded() (bool) { return self.Bound < unbounded }

type Twin struct {
  node *Node  /* @= read */
  span *Span  /* @= read, write {detached} */
}

func (self *Twin) String() string { return self.span.String() }

func (self *Twin) id() int { return self.node.index }
func (self *Twin) Node() *Node { return self.node }
func (self *Twin) Span() *Span { return self.span }

/* @-Span.Link():
 *   (=)role: span is detached
 */
func (span *Span) Link(proxy Item) {
  /* @-Span.Link#Truncate:
   *   (?)pre-condition: { { span.Bound > proxy.Span().Price } }
   */
  span.Bound = proxy.Span().Price
  /* @-Item.Link#Walk: loophead, predicate */
  for _, ego := range span.twins {
		/* @-Item.Link#Enable: call
     *   (?)pre-condition[LRGR: (?)C]: { ego.id() < proxy.id() }
     *   (?)pre-condition: { ego.span.Price == ego.span.Price }
     *   (?)post-condition[LRGR: (?)C]: PurchaseStepwiseReachable(ego, proxy)
     */
    ego.Enable(proxy)
  }
}

type PriceScope interface {
  matchProxy(Item, Item) (error)
}

const unbounded = math.MaxInt32

// Note: unsafe for concurrent execution

/* @== roles: {idle,input,expanding,integrating} */
/* @={N *Node}
 * @={S *Node}
 * @={T *Node}
 */
type PriceSpanSet struct {
  ItemIndex int /* @= read, write {expanding} */
  roots []Item  /* @= read, write {input} */
  tree *interval.SearchTree[*Span,int] /* @= read, write {integrating} */
}

func (set *PriceSpanSet) contains(span *Span) bool {
  _, found := set.tree.Find(span.Price, span.Bound)
  return found
}

func compare (a, b int) int { return a - b }
func compare_items[I Item] (a, b I) int { if a.Span().Price == b.Span().Price { return a.Span().Bound - b.Span().Bound } else { return a.Span().Price - b.Span().Price; } }

// TODO: fresh needs an access annotation because &PriceSpanSet has roles

/* @-NewPriceSpanSet() */
func NewPriceSpanSet() (*PriceSpanSet) {
  /* @-NewPriceSpanSet#Construct:
   *   (?)post-condition[iCS: (-)B]: { fresh.ItemIndex == 0 && len(fresh.N) == 0 }
   *   (?)post-condition[SoT: (-)B]: { fresh.ItemIndex == 0 && len(fresh.N) == 0 && len(fresh.S) == 0 && len(fresh.T) == 0 }
   *   (=)role: fresh becomes idle
   */
  fresh := &PriceSpanSet { roots: make([]Item, 0), tree: interval.NewSearchTree[*Span,int](compare) } /* @= read */
  /* @-NewPriceSpanSet#return */
  return fresh
}

/* @-newNode():
 *   (?)pre-condition: { (set.ItemIndex < math.MaxInt32) && (set.ItemIndex >= 0) }
 *   (=)role: set is input
 */
func (set *PriceSpanSet) newNode(margin int) (*Node) {
  /* @-newNode#WatermarkBound */
  if set.ItemIndex == math.MaxInt32 { panic("Error: PriceSpanSet.ItemIndex overflow") }

  /* @-newNode#Construct:
   *   (?)post-condition: { node.Margin == margin && node.Best == [3]int{ margin, 0, 0 } && len(node.in) == 0 && len(node.out) == 0 }
   *   (=)role: node becomes active
   *   (+)state[iCS: (+)T.0]: set.N ∪ node
   *   (+)state[SoT: (+)T.0]: set.N ∪ node
   */
  node := &Node {
		set.ItemIndex,
		margin,
		[3]int{ margin, 0, 0 },
		make([]Item, 0),
		make([]Item, 0),
	}
  /* @-newNode#nextIndex:
   *   (?)post-condition[iCS: (+)T.1]: { set.ItemIndex == (Indexed(node).id() + 1) && set.ItemIndex == len(set.N) }
   *   (?)post-condition[SoT: (+)T.1]: { set.ItemIndex == (Indexed(node).id() + 1) && set.ItemIndex == len(set.N) }
   *   (=)role: set becomes expanding
   */
  set.ItemIndex++
  /* @-newNode#return:
   *   (=)role: set becomes input
   */
  return node
}

/* @-PriceSpanSet.newSpan():
 *   (=)role: set is input
 */
func (set *PriceSpanSet) newSpan(input *util.Input) (*Span, error) {
	/* @-PriceSpanSet.newSpan#Construct:
   *   (=)role: span becomes fresh
   *   (+)state[SoT: (+)T.2]: set.S ∪ span.node
   */
  span := &Span { set.newNode(input.Margin), make([]*Twin, 0), input.Price, unbounded }
	/* @-PriceSpanSet.newSpan#Insert: call
   *   (!)pre-condition[TUS: (?)C]: !set.tree.{model}.containsItem(span.id())
   *   (?)post-condition[TUS: (?)C]: { e != nil || set.tree.{model}.containsItem(span.id()) }
   *   (?)post-condition[MPCI: (?)C]: { e != nil || MatchIncludes(set.tree.{model}, span) }
   *   (=)role: set becomes integrating
   *   (=)role: span becomes attached
   */
  e := set.tree.Insert(input.Price, unbounded, span)
	/* @-PriceSpanSet.newSpan#return:
   *   (=)role: set becomes input
   */
  return span, e
}

/* @-PriceSpanSet.newTwin():
 *   (=)role: set is input
 *   (=)role: span is attached
 */
func (set *PriceSpanSet) newTwin(input *util.Input, span *Span) (*Twin) {
	/* @-PriceSpanSet.newTwin#Construct:
   *   (=)role: twin becomes twinned
   *   (+)state[SoT: (+)T.3]: set.T ∪ twin.node
   */
  twin := &Twin { set.newNode(input.Margin), span }
	/* @-PriceSpanSet.newTwin#Join */
  span.twins = append(span.twins, twin)
	/* @-PriceSpanSet.newTwin#return */
  return twin
}

/* @-PriceSpanSet.makeTwin():
 *   (=)role: source is detached
 *   (=)role: span is attached
 */
func (set *PriceSpanSet) makeTwin(source *Span, span *Span) {
	/* @-PriceSpanSet.makeTwin#Transitive: loophead
   *   (=)role: twin becomes detached
   */
  for _, twin := range source.twins {
	  /* @-PriceSpanSet.makeTwin#TransitivelyRebind:
     *   (=)role: twin becomes attached
     */
    twin.span = span
	  /* @-PriceSpanSet.makeTwin#TransitivelyRelocate */
    span.twins = append(span.twins, twin)
  }

	/* @-PriceSpanSet.makeTwin#Construct:
   *   (=)role: source becomes zombie
   *   (+)state[MMT: (+)T.1]: set.T ∪ twin.node
   */
  twin := &Twin { source.node, span }
	/* @-PriceSpanSet.makeTwin#Bind:
   *   (=)role: twin becomes twinned
   */
  span.twins = append(span.twins, twin)
  for _, incoming := range twin.node.in {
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

// (?)post-condition: { len(to.out) == 0 && slices.Contains(from.out, to) && slices.Contains(to.in, from) }

/* @-Span.Enable():
 *   (?)pre-condition[DMSG: (?)C]: { len(to.Node().out) == 0 && from != to && from.id() < to.id() && from.Price < to.Span().Price }
 *   (?)pre-condition[DMG: (?)C]: DirectedMonotonicSubGraphs(from)
 *   (?)post-condition[DMG: (?)C]: DirectedMonotonicSubGraphs(from)
 *   (=)role: from is attached
 */
func (from *Span) Enable(to Item) {
	/* @-Item.Enable#out: call */
	from.node.out = append(from.node.out, to)
	/* @-Item.Enable#in: call */
	to.Node().in = append(to.Node().in, from)
}

/* @-Twin.Enable():
 *   (?)pre-condition[DMSG: (?)C]: { len(to.Node().out) == 0 && from != to && from.id() < to.id() && from.span.Price < to.Span().Price }
 *   (?)pre-condition[DMG: (?)C]: DirectedMonotonicSubGraphs(from)
 *   (?)post-condition[DMG: (?)C]: DirectedMonotonicSubGraphs(from)
 */
func (from *Twin) Enable(to Item) {
	/* @-Item.Enable#out: call */
	from.node.out = append(from.node.out, to)
	/* @-Item.Enable#in: call */
	to.Node().in = append(to.Node().in, from)
}

type PriceSpanString struct {
  lines []string
}

/* @-printPriceSpan():
 *   (=)role: span becomes attached
 */
func (s *PriceSpanString) add(base int, bound int, span *Span) error {
  s.lines = append(s.lines, fmt.Sprintf("• %v", span))
  return nil
}

/* @-PriceSpanSet.String():
 *   (=)role: &set is singular
 */
func (set *PriceSpanSet) String() string {
	s := &PriceSpanString { make([]string, 0, set.tree.Size()) }
  s.lines = append(s.lines, fmt.Sprintf("• PriceSpanSet:"))
	set.tree.InOrderTraverse(s.add)
	return strings.Join(s.lines, "\n")
}

/* @-PriceSpanSet.GraphWalk():
 *   (?)pre-condition: PriceBounds(input)
 *   (?)pre-condition: InputSizeBounds(set.ItemIndex, set.tree.{model}, input)
 *   (?)pre-condition: { set.ItemIndex > 0 || len(set.tree.{model}.set) == 0 }
 *   (=)role: set is idle
 *   (=)role: &set is singular
 */
func (set *PriceSpanSet) GraphWalk(input []util.Input) {
	/* @-PriceSpanSet.GraphWalk#EachInput: loophead, predicate
   *   (?)pre-condition: TreeUniqueSpans(set.tree.{model})
   *   (!)post-condition: TreeUniqueSpans(set.tree.{model})
   *   (=)role: set becomes input
   */
	for _, i := range input {
		/* @-PriceSpanSet.GraphWalk#Step: call
     *   (!)pre-condition: TreeUniqueSpans(set.tree.{model})
     */
    set.graphStep(&i)
	}

	/* @-PriceSpanSet.GraphWalk#PrintSelf:
   *   (=)role: set becomes idle
   */
	fmt.Println(set)
}

/* @-PriceSpanSet.graphStep():
 *   (!)pre-condition[iCS: (!)H]: IsCompleteSequence(set.ItemIndex, set.N)
 *   (!)pre-condition[SoT: (!)H]: SpanOrTwin(set.ItemIndex, set.N, set.S, set.T)
 *   (?)pre-condition: DirectedMonotonicGraph(set.roots)
 *   (=)role: set is input
 */
func (set *PriceSpanSet) graphStep(input *util.Input) {
	/* @-PriceSpanSet.graphStep#TreeQuery: call */
	matches, matched := set.tree.AllIntersections(input.Price, input.Price)

	/* @-PriceSpanSet.graphStep#TailHandle */
  var tail *Span
  end := len(matches)-1
	/* @-PriceSpanSet.graphStep#TreeQueryMatchCheck: predicate
   *   (=)role: tail becomes attached
   */
	if matched { tail = matches[end] }

  var item Item
	/* @-PriceSpanSet.graphStep#CheckInputTwin: predicate */
  if tail != nil && tail.Price == input.Price && !tail.Bounded() {
    matches = matches[:end]
		/* @-PriceSpanSet.graphStep#Splice: call
     *   (?)post-condition[TUS: (?)C]: HasAlterEgo(tail, item.id())
     *   (?)post-condition[TUS: (?)C]: TreeExcludesTwins(set.tree.{model}, tail)
     */
    item = set.newTwin(input, tail)
  } else {
    var e error
    /* @-PriceSpanSet.graphStep#InputDistinct */
    item, e = set.newSpan(input)
    if e != nil {
      fmt.Println("Error: failed to insert a new Span for input ", input.Price, " @ ", input.Margin)
      panic(e)
    }
  }

  // TODO: possible to establish readonly for `item` from here on?
  // - only if it simplifies roles and other analysis

  /* @-PriceSpanSet.graphStep#CheckMatches:
   *   (?)pre-condition[iCS: (?)C]: IsCompleteSequence(set.ItemIndex, set.N)
   *   (?)pre-condition[SoT: (+)T.4]: MatchesMayTwin(set.ItemIndex, set.N, set.S, set.T)
   *      (+)attach MMT giving {MatchesMayTwin}
   *   (?)pre-condition[MMT: (-)B]: { true }
   *      (-)taking {MatchesMayTwin}
   *   (?)pre-condition: MinimalPriceCompatibleIntersection(set.tree.{model}, matches, item)
   *   (=)role: set is input
   *   (=)role: item as *Twin is twinned
   *   (=)role: item as *Span is attached
   */
  if len(matches) > 0 {
	  /* @-PriceSpanSet.graphStep#EachMatch: loophead, predicate
     *   (?)pre-condition[LRGR: (?)C]: ExcludedReachProxy(set.tree.{model}, matches, item)
     *   (=)role: match is attached
     */
		for _, match := range matches {
	    /* @-PriceSpanSet.graphStep#FauxMatch: predicate
       *   (!)pre-condition[MMT: (!)H]: MatchesMayTwin(set.ItemIndex, set.N, set.S, set.T)
       */
      if match.Bound == input.Price {
	      /* @-PriceSpanSet.graphStep#SkipFauxMatch:
         *   (?)pre-condition[GRGU: (?)C]: { HasBoundAt(match, input.Price) }
         */
        _ = item
      } else {
  			/* @-PriceSpanSet.graphStep#MatchBoundCheck: predicate
         *   (?)pre-condition[GRGU: (?)C]: { !slices.Contains(set.roots, Item(match)) || match.Span().Price < item.Span().Price }
         */
  			if input.Price > match.Price {
  				e := error(nil)
          // TODO: kind of weird to post-condition a match that may now have been transformed in makeTwin()
  				/* @-PriceSpanSet.graphStep#matchProxy: call
           *   (?)post-condition: { match.Bound == input.Price }
           *   (?)post-condition: HasAlterEgoAt(set.tree.{model}, match)
           */
  				e = set.matchProxy(match, item)   // S => T: matchProxy never performs T ∪ i | i Є ∅
  				/* @-PriceSpanSet.graphStep#MatchReplaceErrorCheck: predicate */
  				if e != nil {
  					/* @-PriceSpanSet.graphStep#MatchReplaceError: panic */
  					panic(e)
  				}
  			} else {
  				/* @-PriceSpanSet.graphStep#CheckSameInterval: predicate
           *   (?)pre-condition: { input.Price == match.Price }
           */
          /* @-PriceSpanSet.graphStep#ForkSamePriceCheck: predicate, call */
          if len(match.Node().in) == 0 {
            /* @-PriceSpanSet.graphStep#ForkSamePriceRoot: call
             *   (?)pre-condition: { slices.Contains(set.roots, Item(match)) }
             *   (?)pre-condition[MPCI: (?)C]: { len(set.roots) > 0 && set.roots[len(set.roots)-1] == match }
             *   (?)post-condition[MPCI: (?)C]: PriceCompatibleRange(set.ItemIndex, item, item.Span().Price + 1, item.Span().Bound)
             */
            set.roots = append(set.roots, item)
          } else {
            /* @-PriceSpanSet.graphStep#TwinsToLink: loophead, predicate */
            for _, ego := range match.twins {
              /* @-PriceSpanSet.graphStep#TwinLinkIncoming: loophead, predicate
               *   (=)role: predecessor as *Span is attached
               *   (=)role: predecessor as *Twin is twinned
               */
              for _, predecessor := range ego.Node().in {
                /* @-PriceSpanSet.graphStep#ForkSamePriceSuperseded */
                ptail := predecessor.Node().out[len(predecessor.Node().out)-1]
                if ptail.Span().Bound < input.Price {
                  /* @-PriceSpanSet.graphStep#SkipSamePriceProxied:
                   *   (?)pre-condition[LRGR: (?)C]: { predecessor.Span().Bound < item.Span().Price && ptail.Span().Price < item.Span().Price }
                   *   (?)pre-condition[LRGR: (?)C]: PurchaseStepwiseReachable(ptail, item)
                   */
                  continue /* already proxied by a subsequent lesser price */
                }
                if ptail == ego {
                  /* @-PriceSpanSet.graphStep#BranchSamePrice: call
                   *   (!)pre-condition[LRGR: (?)C]: { predecessor.Span().Price < item.Span().Price && predecessor.Span().Bound == item.Span().Price }
                   */
                  predecessor.Enable(item)
                } else { /* `ptail` must be some other ego */
                  /* @-PriceSpanSet.graphStep#SkipSamePriceDuplicate:
                   *   (?)pre-condition[LRGR: (?)C]: HasAlterEgo(match, ptail.id())
                   */
                  _ = ptail
                }
              }
            }
          }
  			}
      }
      /* @-PriceSpanSet.graphStep#EachMatchEnd:
       *   (?)pre-condition[MMT: (?)C]: MatchesMayTwin(set.ItemIndex, set.N, set.S, set.T)
       *      (+)giving {MatchesMayTwin}
       */
      _ = item
		}
   /* @-PriceSpanSet.graphStep#EndMatch:
    *   (?)pre-condition[SoT: (+)T.5]: SpanOrTwin(set.ItemIndex, set.N, set.S, set.T)
    *      (+)detach MMT taking {MatchesMayTwin}
    */
   _ = item
	} else {
	  /* @-PriceSpanSet.graphStep#Root:
     *   (?)pre-condition[MPCI: (?)C]: { len(set.roots) == 0 || set.roots[len(set.roots)-1].Span().Price > item.Span().Price }
     *   (?)post-condition[MPCI: (?)C]: PriceCompatibleRange(set.ItemIndex, item, item.Span().Price + 1, item.Span().Bound)
     *   (?)pre-condition[GRGU: (?)C]: { func () bool { for _, root := range set.roots { if root.Span().Price <= item.Span().Price { return false } }; return true }() }
     */
    set.roots = append(set.roots, item)
  }
  /* @-PriceSpanSet.graphStep#exit:
   *   (?)pre-condition[SoT: (?)C]: SpanOrTwin(set.ItemIndex, set.N, set.S, set.T)
   *   (?)post-condition: LesserRootsGraphReachable(set.roots, item)
   *   (?)post-condition: GreaterRootsGraphUnreachable(set.roots, item)
   */
  _ = item
}

// possible induction goal: MinimalPriceCompatibleGraph (MPCG)
// - no forward edges
// - all paths price compatible
// - always price compatible on paths

// invariants:
// - an element of set.tree cannot have its bound modified

/* @-PriceSpanSet.matchProxy():
 *   (=)role: set is input
 *   (=)role: match is attached
 */
func (set *PriceSpanSet) matchProxy(match *Span, proxy Item) (error) {
	/* @-PriceSpanSet.matchProxy#Delete: call
   *   (!)pre-condition[TUS: (?)C]: TreeExcludesTwins(set.tree.{model}, match)
   *   (=)role: set becomes integrating
   *   (=)role: match becomes detached
   *   (+)state[MMT: (+)T.0]: set.S \ match.node
   */
	set.tree.Delete(match.Span().Price, match.Span().Bound)
  /* @-PriceSpanSet.matchProxy#FindSameInterval: call
   *   (=)role: set becomes input
   */
	existing, twinned := set.tree.Find(match.Price, proxy.Span().Price)
	/* @-PriceSpanSet.matchProxy#Link: call
   *   (?)pre-condition: { !twinned || (existing.Span().Bound - existing.Span().Price) < (match.Span().Bound - match.Span().Price) }
   *   (!)pre-condition[LRGR: (?)C]: TwinsProxied(existing, proxy)
   *   (?)post-condition[LRGR: (?)C]: TwinsProxied(match, proxy)
   */
  match.Link(proxy)
	/* @-PriceSpanSet.matchProxy#CheckSameInterval: predicate */
	if twinned {
		/* @-PriceSpanSet.matchProxy#makeTwin: call
     *   (=)role: existing is attached
     */
    set.makeTwin(match, existing)
	  /* @-PriceSpanSet.matchProxy#returnPathTwinned */
    return nil
  } else {
		/* @-PriceSpanSet.matchProxy#Reattach: call
     *   (?)pre-condition[TUS: (?)C]: !set.tree.{model}.containsItem(match.id())
     *   (?)pre-condition[TUS: (?)C]: { match != proxy }
     *   (=)role: set becomes integrating
     *   (=)role: match becomes attached
     *   (+)state[MMT: (+)T.2]: set.S ∪ match.node
     */
    e := set.tree.Insert(match.Price, match.Bound, match)
		/* @-PriceSpanSet.matchProxy#returnPathReattach: call
     *   (=)role: set becomes input
     */
    return e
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
