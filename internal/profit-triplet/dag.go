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

/* @+interval.SearchTree[V,R]: data-model SpanSet []V */
/* @+interval.SearchTree[V,R].AllIntersections(a R, b R):
 *   alias func (tree *interval.SearchTree[V,R]) AllIntersections(a, b R) ([]V, bool) { m := make([]V, 0); for _, s := range tree.SpanSet { if s.Price <= b && s.Bound >= a { m = append(m, s) } }; return m, len(m) > 0 }
 */
/* @+interval.SearchTree[V,R].Find(a R, b R):
 *   alias func (tree *interval.SearchTree[V,R]) Find(a, b R) (V, bool) { for _, s := range tree.SpanSet { if s.Price == a && s.Bound == b { return s, true } }; return nil, false }
 */
/* @+interval.SearchTree[V,R].Contains(a, b R):
 *   alias func (tree *interval.SearchTree[V,R]) Contains(a, b R) (bool) { for _, s := range tree.SpanSet { if s.Price == a && s.Bound == b { return true } }; return false }
 */
/* @+interval.SearchTree[V,R].Contains(id int):
 *   alias func (tree *interval.SearchTree[V,R]) Contains(id int) (bool) { for _, s := range tree.SpanSet { if s.id() == id { return true } }; return false }
 */
/* @+interval.SearchTree[V,R].Insert(a R, b R, s V):
 *   alias func (tree *interval.SearchTree[V,R]) Insert(a, b R, s V) (error) { tree.SpanSet = append(tree.SpanSet, s); slices.SortFunc(tree.SpanSet, compare_items); return nil }
 *   (?)pre-condition: s.Price < s.Bound && a == s.Price && b == s.Bound
 *   (?)pre-condition: !slices.Contains(tree.SpanSet, s)
 */
/* @+interval.SearchTree[V,R].Delete(a, b R):
 *   alias func (tree *interval.SearchTree[V,R]) Delete(a, b R) { tree.SpanSet = slices.Collect( func(yield func(V) bool) { for _, s := range tree.SpanSet { if s.Price != a || s.Bound != b { if !yield(s) { return } } } } ) }
 *   (?)post-condition: !Contains(a, b)
 */

/******** TreeUniqueSpans [TUS] */

/* @^TreeUniqueSpans[TUS](set *PriceSpanSet):
       for i, left := range set.tree.SpanSet {
         for _, right := range set.tree.SpanSet[i+1:] {
           if left.Price == right.Price { return false }
         }
       }
       return true
 */

/* @^TreeExcludesTwins(set *PriceSpanSet, span *Span):
       if !slices.Contains(set.tree.SpanSet, span) { return false }
       for ego := range span.twins {
         if set.Contains(ego.id()) { return false }
       }
       return true
 */

/******** TwinChainsUnique [TCU] */

/* @^TwinChainsUnique[TCU](set *PriceSpanSet):
       for _, s := range set.tree.SpanSet {
         if !@TwinChainUnique(s) { return false }
       }
       return true
 */

/* @^TwinChainUnique(span *Span):
        unique := make(map[int]*Twin)
        for ego := range span.twins {
          if unique[ego.id()] != nil { return false }
          unique[ego.id()] = ego
        }
        return true
 */

/******** [LRGR] */

/* @^LesserRootsGraphReachable[LRGR](set *PriceSpanSet, i *Item):
       for _, root := range set.roots {
         if root.id() < i.id() && root.Span().Price < i.Span().Price {
           if !@PurchaseStepwiseReachable(root, i) { return false }
         }
       }
       return true
 */

/* @^TwinsProxied(span *Span, frontier *Item):
       if span == nil { return true }
       for ego := range span.twins {
         if !slices.Contains(ego.out, frontier) { return false }
         if ego.Span().Price >= frontier.Span().Price || ego.Span().Bound != frontier.Span().Price { return false }
       }
       return true
 */

/* @^PurchaseStepwiseReachable(a, b *Item):
       stack := NewStack()
       for _, o := range a.out { stack.push(o) }
       visited := make(map[int]*Item)
       for stack.size() > 0 {
         i := stack.pop()
         if visited[i.id()] != nil { continue }
         if i == b { return true }
         visited[i.id()] = i
         if i.id() < b.id() && i.Span().Price < b.Span().Price {
           for _, o := range i.out { stack.push(o) }
         }
       }
       return false
*/

/* @^ExcludedReachProxy(set *PriceSpanSet, proxies []*Span, item *Item):
       for _, s := range set.tree.SpanSet {
         if s.Price < item.Span().Price {
           if !@ProxyPurchaseStepwiseReachable(s, proxies) { return false }
         }
       }
       return true
 */

/* @^HasAlterEgo(span *Span, egoid int):
       for _, i := range span.twins:
         if i.id() == ego { return true }
       }
       return false
 */

/* @^HasAlterEgoAt(set *PriceSpanSet, ego *Span):
       span, found := set.tree.Find(ego.Price, ego.Bound)
       if !found { return false }
       return @HasAlterEgo(span, ego.id())
 */

/******** GreaterRootsGraphUnreachable [GRGU] */

/* @^GreaterRootsGraphUnreachable[GRGU](set *PriceSpanSet, i *Item):
       for _, root := range set.roots {
         if root.id() >= i.id() || root.Span().Price >= i.Span().Price {
           if @PurchaseStepwiseReachable(root, i) { return false }
         }
       }
       return true
 */

/******** MinimalPriceCompatibleIntersection [MPCI] */

/* @^MinimalPriceCompatibleIntersection[MPCI](set *PriceSpanSet, matches []*Span, item *Item):
       for _, s := range set.tree.SpanSet {
         if slices.Contains(matches, s) {
           if !@PriceCompatibleItems(s, item) { return false }
           for _, o := range s.out {
             if @PriceCompatibleItems(o, item) { return false }
           }
         } else if !@PriceCompatibleItems(s, item) {
           if @ProxyPurchaseStepwiseReachable(s, matches) { return false }
         } else if !@ProxyPurchaseStepwiseReachable(s, matches) {
           return false
         }
       }
       return true
 */

/******** DirectedMonotonicGraph [DMG]  */

/* @^DirectedMonotonicGraph[DMG](set *PriceSpanSet) <=> {DMSG}:
       visited := make(map[int]*Item)
       stack := NewStack()
       for _, root := range set.roots { stack.push(root) }
       for stack.size() > 0 {
         i := stack.pop()
         for _, o := range i.Node().out {
           if (i.id() >= o.id()) { return false }
           if (i.Span().Price >= o.Span().Price) { return false }
           if visited[o.id()] != nil { continue }
           visited[o.id()] = o
           stack.push(o)
         }
       }
       return true
 */

/* @^DirectedMonotonicSubGraphs[DMSG](pivot *Item):
       visited := make(map[int]*Item)
       stack := NewStack()
       stack.push(pivot)
       for stack.size() > 0 {
         i := stack.pop()
         for _, o := range i.Node().out {
           if (i.id() >= o.id()) { return false }
           if (i.Span().Price >= o.Span().Price) { return false }
           if visited[o.id()] != nil { continue }
           visited[o.id()] = o
           stack.push(o)
         }
       }

       visited = make(map[int]*Item)
       stack.push(pivot)
       for stack.size() > 0 {
         o := stack.pop()
         for _, i := range o.Node().in {
           if (o.id() <= i.id()) { return false }
           if (o.Span().Price <= i.Span().Price) { return false }
           if visited[i.id()] != nil { continue }
           visited[i.id()] = i
           stack.push(i)
         }
       }

       return true
 */

/******** ItemIndexProgress [IIP] */

/* @^ItemIndexProgress[IIP](set *PriceSpanSet):
       max := set.ItemIndex
       for _, s := range set.tree.SpanSet {
         if s.id() >= max { return false }
       }
       return true
 */

/******** [untagged]  */

/* @^PriceBounds(input []util.Input):
       for _, i := range input {
         if i.Price <= 0 || i.Price >= MaxPrice { return false }
       }
       return true
*/

/* @^InputSizeBounds(set *PriceSpanSet, input []util.Input):
       (len(input) < math.MaxInt32) &&
       (set.ItemIndex < (math.MaxInt32 - len(input))) &&
       (set.ItemIndex >= 0)
*/

/* @^PurchasableTrio(a *Item, b *Item, c *Item):
       return a.id() < b.id() && b.id() < c.id() && a.Span().Price < b.Span().Price && b.Span().Price < c.Span().Price
 */

/* @^PurchasableTriosOnPaths(set *PriceSpanSet):
	     indexer := func(a, b *Item) int {
	     	return int(a.index - b.index)
	     }

       if len(set.all) < 3 { return true }

       for i, item1 := range set.all[ :len(set.all)-2] {
         for j, item2 := range set.all[i+1 : len(set.all)-1] {
           for _, item3 := range set.all[i+j+2 : len(set.all)] {
             trio := [3]*Item { item1, item2, item3 }
             slices.SortFunc(trio[:], indexer)
             c := @PurchaseStepwiseReachable(trio[0], trio[1]) && @PurchaseStepwiseReachable(trio[1], trio[2])
             if c != @PurchasableTrio(trio[0], trio[1], trio[2]) { return false }
           }
         }
       }
       return true
 */

/* @^AllPathTriosPurchasable(set *PriceSpanSet):
       for _, item := range set.all {
         for _, i := range item.in {
           if i.index >= item.index || i.Span().Price >= item.Span().Price { return false }
         }
         for _, o := range item.out {
           if o.index <= item.index || o.Span().Price <= item.Span().Price { return false }
         }
       }
       return true
 */

/* @^OrderedIntersection(matches []*Item):
       c := len(matches)
       if c < 2 { return true }
       for i := range (c - 1) {
         if matches[i].Price.Base > matches[i+1].Price.Base { return false }
         if matches[i].Price.Base == matches[i+1].Price.Base {
           if matches[i].Price.Bound >= matches[i+1].Price.Bound { return false }
         }
       }
       return true
*/

/* @^GraphAnyReachable(a *Item, b []*Item):
       stack := NewStack()
       for _, o := range a.out { stack.push(o) }
       visited := make(map[int]*Item)
       for stack.size() > 0 {
         i := stack.pop()
         if slices.Contains(b, i) { return true }
         visited[i.index] = i
         for _, o := range i.out {
           if visited[o.index] == nil { stack.push(o) }
         }
       }
       return false
*/

/* @^UniqueTwins(item *Item):
       cover := make(map[int]*Twin)
       for ego := range item.Span().twins {
         if cover[ego.id()] != nil { return false }
         cover[ego.id()] = ego
       }
       return true
 */

/******** [generic] */

/* @^ProxyPurchaseStepwiseReachable(span *Span, proxies []*Span):
       if slices.Contains(proxies, span) { return true }

       threshold := 0
       for _, s := range proxies { threshold = max(s.Span().Price, threshold) }

       step:
       for _, o := range span.Node().out {
         if slices.Contains(proxies, o.Span()) { return true }
         if o.Span().Price < threshold {
           span = o
           goto step
         }
       }
       return false
 */

/* @^PriceCompatibleItems(a *Item, b *Item):
       return a.id() < b.id() && a.Span().Price < b.Span().Price
 */

/* @^PriceCompatibleRange(set *PriceSpanSet, i *Item, plow int, phigh int):
       if phigh > MaxPrice { phigh = MaxPrice }
       return i.id() < set.ItemIndex && i.Span().Price < plow && i.Span().Bound > phigh
 */

/* @^MatchIncludes(set *PriceSpanSet, span *Span)
       low := span.Price
       x, _ := set.tree.AllIntersections(low, low)
       if !slices.Contains(x, span) { return false }

       high := min(MaxPrice, span.Bound)
       x, _ = set.tree.AllIntersections(high, high)
       return slices.Contains(x, span)
 */

type Stack struct {
  items []*Item
}

func NewStack() (Stack) {
  return Stack { items: make([]*Item, 0) }
}

func (s *Stack) size() int {
  return len(s.items)
}

func (s *Stack) push(i *Item) {
  s.items = append(s.items, i)
}

func (s *Stack) pop() *Item {
  if len(s.items) == 0 { return nil }
  i := s.items[len(s.items)-1]
  s.items = s.items[:len(s.items)-1]
  return i
}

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

	in  []*Item
	out []*Item
}

func (self *Node) String() string {
	edges := func (v []*Item) string {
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

// TODO: state[T] needs ∪ {head..tail}
// TODO: no `set` or `proxy` here for the annotations

/* @-Span.Link() */
func (proxy *Span) Link(span *Span) {
  /* @-Item.Link#Walk: loophead, predicate
   */
  for _, ego := range span.twins {
    /* @-Item.Link#Step:
     *   (?)pre-condition: ego.Price.Bound > proxy.Price
     */
    ego.Span().Bound = proxy.Price
		/* @-Item.Link#Enable: call
     *   (?)pre-condition[LRGR]: ego.id() < proxy.id()
     *   (?)pre-condition: ego.Price == ego.Price
     *   (?)post-condition[LRGR]: PurchaseStepwiseReachable(ego, proxy)
     */
    ego.Enable(proxy)
  }
}

type PriceScope interface {
  Fresh(*Item) (error)
  MatchProxy(*Item, *Item) (error)
}

const unbounded = math.MaxInt32

// Note: unsafe for concurrent execution

/* @={N *Node}
 * @={S *Span}
 * @={T *Twin}
 */
type PriceSpanSet struct {
  ItemIndex int
  roots []*Item
  all []*Node     /* @== as N */
  tree *interval.SearchTree[*Span,int]   /* @== SpanSet as S under PriceScope */
}

func (set *PriceSpanSet) Contains(span *Span) bool {
  _, found := set.tree.Find(span.Price, span.Bound)
  return found
}

func compare (a, b int) int { return a - b }
func compare_items[I Item] (a, b I) int { if a.Span().Price == b.Span().Price { return a.Span().Bound - b.Span().Bound } else { return a.Span().Price - b.Span().Price; } }

/* @-NewPriceSpanSet(): alias func NewPriceSpanSet() (PriceSpanSet) { return PriceSpanSet{ tree: { make([]*Item, 0) } } } */
func NewPriceSpanSet() (PriceSpanSet) {
  return PriceSpanSet { roots: make([]*Item, 0), tree: interval.NewSearchTree[*Span,int](compare) }
}

/* @-Node#Constructor:
 *   (?)pre-condition[IIP]: (set.ItemIndex < math.MaxInt32) && (set.ItemIndex >= 0)
 */
func (set *PriceSpanSet) NewNode(margin int) (*Node) {
  /* @-NewNode#ConstructorWatermark */
  prior := set.ItemIndex
  /* @-NewNode#WatermarkBound */
  if set.ItemIndex == math.MaxInt32 { panic("Error: PriceSpanSet.ItemIndex overflow") }

  /* @-NewNode#Construct:
   *   (?)post-condition[IIP]: node.index < set.ItemIndex && i.index == prior
   *   (?)post-condition: node.Margin == margin && node.best == [3]int{ margin, 0, 0 } && len(node.in) == 0 && len(node.out) == 0
   */
  node := &Node {
		set.ItemIndex,
		margin,
		[3]int{ margin, 0, 0 },
		make([]*Item, 0),
		make([]*Item, 0),
	}
  set.ItemIndex++
  /* @-NewNode#UniverseAppend: call
   *   (+)state[N]: ∪ node
   */
  set.all = append(set.all, node)
  return node
}

/* @-PriceSpanSet.NewSpan() */
func (set *PriceSpanSet) NewSpan(input *util.Input) (*Twin) {
	/* @-PriceSpanSet.NewSpan#Construct */
  span := &Span { set.NewNode(input.Margin), make([]*Twin, 0), input.Price, input.Bound }
	/* @-PriceSpanSet.NewSpan#Insert: call
   *   (!)pre-condition[TUS]: !set.Contains(item)
   *   (?)post-condition[TUS]: e != nil || slices.Contains(set.tree.SpanSet, span)
   *   (?)post-condition[MPCI]: e != nil || MatchIncludes(set, span)
   *   (+)state[S]: ∪ span
   */
	e = set.tree.Insert(input.Price, input.Bound, span)
	/* @-PriceSpanSet.NewSpan#return */
  return span, e
}

/* @-PriceSpanSet.NewTwin() */
func (set *PriceSpanSet) NewTwin(input *util.Input, span *Span) (*Twin) {
	/* @-PriceSpanSet.NewTwin#Construct */
  return &Twin { set.NewNode(input.Margin), span }
}

/* @-PriceSpanSet.MakeTwin() */
func (set *PriceSpanSet) MakeTwin(twin *Span, span *Span) (*Twin) {
	/* @-PriceSpanSet.MakeTwin#Construct */
  return &Twin { twin.Node(), span }
}

// (?)post-condition: len(to.out) == 0 && slices.Contains(from.out, to) && slices.Contains(to.in, from)

/* @-Span.Enable():
 *   (?)pre-condition[DMSG]: len(to.out) == 0 && from != to && from.index < to.index && from.Price.Base < to.Price.Base
 *   (?)pre-condition[DMG]: DirectedMonotonicSubGraphs(from)
 *   (?)post-condition[DMG]: DirectedMonotonicSubGraphs(from)
 */
func (from *Span) Enable(to *Item) {
	/* @-Item.Enable#out: call */
	from.node.out = append(from.node.out, to)
	/* @-Item.Enable#in: call */
	*to.Node().in = append(*to.Node().in, from)
}

/* @-Twin.Enable():
 *   (?)pre-condition[DMSG]: len(to.out) == 0 && from != to && from.index < to.index && from.Price.Base < to.Price.Base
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
 *   (?)pre-condition: InputSizeBounds(set, input)
 *   (?)pre-condition: set.ItemIndex > 0 || len(set.tree.SpanSet) == 0
 *   (?)post-condition: PurchasableTriosOnPaths(set)
 *   (?)post-condition: AllPathTriosPurchasable(set)
 */
func (set *PriceSpanSet) GraphWalk(input []util.Input) {
	/* @-PriceSpanSet.GraphWalk#EachInput: loophead, predicate
   *   (?)pre-condition: TreeUniqueSpans(set)
   *   (!)post-condition: TreeUniqueSpans(set)
   */
	for _, i := range input {
		/* @-PriceSpanSet.GraphWalk#Step: call
     *   (!)pre-condition: TreeUniqueSpans(set)
     */
    set.GraphStep(&i)
	}

	fmt.Println(set)
}

/* @-PriceSpanSet.Fresh() */
func (set *PriceSpanSet) Fresh(item *Item) (error) {
	return set.tree.Insert(item.Price.Base, item.Price.Bound, item)
}

// • price bound can't increase
// • every existing item is either ignored (unmatched), base-matched at item.Price.Base, or proxied at item.Price.Base
// •

/* induction goals:
   • MPCI
   • MPCG
   • GRGU
 */

/* @-PriceSpanSet.GraphStep():
 *   (?)pre-condition: func () bool { for _, e := range set.tree.SpanSet { for t := e; t != nil; t = t.twin { if t.index >= item.index { return false } } }; return true }()
 *   (?)pre-condition: DirectedMonotonicGraph(set)
 */
func (set *PriceSpanSet) GraphStep(input *util.Input) {
	/* @-PriceSpanSet.GraphStep#TreeQuery: call
   *   (?)post-condition[TUS]: !slices.Contains(matches, item)
   */
	matches, matched := set.tree.AllIntersections(input.Price, input.Price)

  twinned := false
  end := len(matches)-1
	/* @-PriceSpanSet.GraphStep#TreeQueryMatchCheck: predicate */
	if matched {
    tail := matches[end]
    twinned = (tail.Price == input.Price && !tail.Bounded())
  }

  var item *Item
  if twinned {
    matches = matches[:end]
		/* @-PriceSpanSet.GraphStep#Splice: call
     *   (?)post-condition[TUS]: HasAlterEgo(match, item.id())
     *   (?)post-condition[TCU]: TwinChainUnique(match)
     *   (?)post-condition[TUS]: TreeExcludesTwins(set, match)
     *   (+)state[T]: ∪ item
     */
    item = set.NewTwin(input, match)
  } else {
    item, e := set.NewSpan(input) // TODO: error
    if e != nil { panic(e) }
  }

  /* @-PriceSpanSet.GraphStep#CheckMatches:
   *   (?)pre-condition: MinimalPriceCompatibleIntersection(set, matches, item)
   */
  if len(matches) > 0 {
	  /* @-PriceSpanSet.GraphStep#EachMatch: loophead, predicate
     *   (?)pre-condition[LRGR]: ExcludedReachProxy(set, matches, item)
     */
		for _, match := range matches {
	    /* @-PriceSpanSet.GraphStep#FauxMatch: predicate */
      if match.Bound == input.Price {
	      /* @-PriceSpanSet.GraphStep#SkipFauxMatch:
         *   (?)pre-condition[GRGU]: func () bool { if len(match.node().out) == 0 { return false }; for _, o := range match.node().out { if o.Span().Price == input.Price { return true } }; return false }()
         */
        continue
      }
			/* @-PriceSpanSet.GraphStep#MatchBoundCheck: predicate
       *   (?)pre-condition[GRGU]: !slices.Contains(set.roots, match) || match.Price.Base < item.Price.Base
       */
			if input.Price > match.Price {
				e := error(nil)
        // TODO: kind of weird to post-condition a match that may now have been transformed in MakeTwin()
				/* @-PriceSpanSet.GraphStep#MatchProxy: call
         *   (?)post-condition: match.Bound == input.Price
         *   (?)post-condition: HasAlterEgoAt(set, match)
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
        if len(match.node().in) == 0 {
          /* @-PriceSpanSet.GraphStep#ForkSamePriceRoot: call
           *   (?)pre-condition: slices.Contains(set.roots, match)
           *   (?)pre-condition[MPCI]: len(set.roots) > 0 && set.roots[len(set.roots)-1] == match
           *   (?)post-condition[MPCI]: PriceCompatibleRange(set, item, item.Span().Base + 1, item.Span().Bound)
           *   (?)post-condition[MPCG]: func() bool { for _, i := range set.roots { if @PriceCompatibleItems(i, item) { return false } }; return true }()
           */
          set.roots = append(set.roots, item)
        } else {
          /* @-PriceSpanSet.GraphStep#ForkSamePrice: loophead, predicate, call */
          for _, ego := range match.twins {
            for _, predecessor := range ego.node().in {
              /* @-PriceSpanSet.GraphStep#ForkSamePriceSuperseded */
              ptail := predecessor.node().out[len(predecessor.node().out)-1]
              if ptail.Span().Bound < input.Price {
                /* @-PriceSpanSet.GraphStep#SkipSamePriceProxied:
                 *   (?)pre-condition[LRGR]: predecessor.Span().Bound < item.Span().Price && ptail.Span().Price < item.Span().Price
                 *   (?)pre-condition[LRGR]: PurchaseStepwiseReachable(ptail, item)
                 */
                continue /* already proxied by a subsequent lesser price */
              }
              if ptail == ego {
                /* @-PriceSpanSet.GraphStep#BranchSamePrice: call
                 *   (!)pre-condition[LRGR]: predecessor.Price.Base < item.Price.Base && predecessor.Price.Bound == item.Price.Base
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
     *   (?)pre-condition[MPCI]: len(set.roots) == 0 || set.roots[len(set.roots)-1].Price.Base > item.Price.Base
     *   (?)post-condition[MPCI]: PriceCompatibleRange(set, item, item.Price.Base + 1, item.Price.Bound)
     *   (?)post-condition[MPCG]: func() bool { for _, i := range set.roots { if @PriceCompatibleItems(i, item) { return false } }; return true }()
     *   (?)pre-condition[GRGU]: func () bool { for _, root := range set.roots { if root.Price.Base <= item.Price.Base { return false } }; return true }()
     */
    set.roots = append(set.roots, item)
  }
  /* @-PriceSpanSet.GraphSet#exit:
   *   (?)post-condition: LesserRootsGraphReachable(set, item)
   *   (?)post-condition: GreaterRootsGraphUnreachable(set, item)
   */
  _ = item
}

// possible induction goal: MinimalPriceCompatibleGraph (MPCG)
// - no forward edges
// - all paths price compatible
// - always price compatible on paths

/* @-PriceSpanSet.MatchProxy() */
func (set *PriceSpanSet) MatchProxy(match *Span, proxy *Item) (error) {
	/* @-PriceSpanSet.MatchProxy#Delete: call
   *   (!)pre-condition[TUS]: TreeExcludesTwins(set, match)
   *   (+)state[S]: \ match
   */
	set.tree.Delete(match.Price.Base, match.Price.Bound)
  /* @-PriceSpanSet.MatchProxy#FindSameInterval: call */
	existing, twinned := set.tree.Find(match.Price.Base, proxy.Span().Price)
	/* @-PriceSpanSet.MatchProxy#Link: call
   *   (?)pre-condition: !twinned || (existing.Price.Bound - existing.Price.Base) < (match.Price.Bound - match.Price.Base)
   *   (!)pre-condition[LRGR]: TwinsProxied(existing, proxy)
   *   (?)post-condition[LRGR]: TwinsProxied(match, proxy)
   */
  match.Link(proxy)
	/* @-PriceSpanSet.MatchProxy#CheckSameInterval: predicate */
	if twinned {
		/* @-PriceSpanSet.MatchProxy#MakeTwin: call
     *   (+)state[T]: ∪ match
     */
    set.MakeTwin(match, existing)
	  /* @-PriceSpanSet.MatchProxy#ElideSameInterval */
    return nil
  } else {
		/* @-PriceSpanSet.MatchProxy#Insert: call
     *   (?)pre-condition[TUS]: !set.Contains(match)
     *   (?)pre-condition[TUS]: match != proxy
     *   (+)state[S]: ∪ match
     */
		return set.tree.Insert(match.Price, match.Bound, match)
	}
}

func Purchasable(items []*Item) (bool) {
	switch len(items) {
	case 0:
		return false
	case 1:
		return true
	}

	indexer := func(a, b *Item) int {
		return int(a.index - b.index)
	}
	slices.SortFunc(items, indexer)
	for i := range (len(items)-1) {
		if items[i].Price.Base >= items[i+1].Price.Base {
			return false
		}
	}
  return true
}
