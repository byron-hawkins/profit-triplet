package dag

import (
 "slices"
 "math"
 "github.com/rdleal/intervalst/interval"

	"demo/profit-triplet/pkg/util"
)

/* artificial null use of import */ var _ *interval.SearchTree[*Span,int]

type Indexed interface {
  id() int
}
func NodeIdComparator[E Indexed](a, b E) int {
  return a.id() - b.id()
}

/* @== roles: &PriceSpanSet {singular} */

type SpanSetComparator = func(int, int) int

/* @+ActivePriceTree: data-model
 *   (=)binding: interval.SearchTree[*Span,int]
 */
type SpanSet struct {
  set []*Span
  compare SpanSetComparator
}

/* @+ActivePriceTree: constructor
 *   (=)binding: interval.NewSearchTree[*Span,int]()
 */
func NewSpanSet(compare SpanSetComparator) (*SpanSet) {
  return &SpanSet{ set: make([]*Span, 0), compare: compare }
}

/* @+ActivePriceTree: accessor */
func (ss *SpanSet) AllIntersections(a, b int) ([]*Span, bool) {
  m := make([]*Span, 0)
  for _, s := range ss.set {
    if ss.compare(s.Price, b) <= 0 && ss.compare(s.Bound, a) >= 0 {
      m = append(m, s)
    }
  }
  return m, len(m) > 0
}

/* @+ActivePriceTree: accessor */
func (ss *SpanSet) Find(a, b int) (*Span, bool) {
  for _, s := range ss.set {
    if ss.compare(s.Price, a) == 0 && ss.compare(s.Bound, b) == 0 {
      return s, true
    }
  }
  return nil, false
}

/* @+ActivePriceTree: accessor */
func (ss *SpanSet) containsBound(a, b int) (bool) {
  for _, s := range ss.set {
    if ss.compare(s.Price, a) == 0 && ss.compare(s.Bound, b) == 0 {
      return true
    }
  }
  return false
}

/* @+ActivePriceTree: accessor */
func (ss *SpanSet) containsItem(id int) (bool) {
  for _, s := range ss.set {
    if s.id() == id {
      return true
    }
  }
  return false
}

/* @+ActivePriceTree: modification
 *   (?)pre-condition: s.Price < s.Bound && a == s.Price && b == s.Bound
 *   (?)pre-condition: !slices.Contains(ss.set, s)
 */
func (ss *SpanSet) Insert(a, b int, s *Span) (error) {
  ss.set = append(ss.set, s)
  slices.SortFunc(ss.set, compare_items); return nil
}

/* @+ActivePriceTree: modification
 *   (?)post-condition: !ss.containsBound(a, b)
 */
func (ss *SpanSet) Delete(a, b int) {
  ss.set = slices.Collect( func(yield func(*Span) bool) {
    for _, s := range ss.set {
      if ss.compare(s.Price, a) != 0 || ss.compare(s.Bound, b) != 0 {
        if !yield(s) {
          return
        }
      }
    }
  })
}

type NodeSet = map[*Node]struct{}

  // (import) "sort"; "iter"
  // ----
  // var list []E
  // slices.AppendSeq(list, s)
  // sort.Slice(list, func(i, j int) bool { return list[i].id() > list[j].id() })
  // for i, e := range list {
// func IsCompleteSequence[E Indexed](length int, list iter.Seq[E]) bool {
//   for i, e := range slices.SortedFunc(list, NodeIdComparator[E]) {
//     if i != e.id() { return false }
//     length--
//   }
//   return length == 0
// }

/* @^goal: iCS
 *   (-)base: B => H
 *   (+)transition: T[2]
 *   (?)step increment: H => sequence(T.0, T.1) => C
 *   (!)frame: H <= C
 */
func IsCompleteSequence(length int, nodes NodeSet) bool {
  if length != len(nodes) { return false }
  sequence := make([]bool, length)
  for node, _ := range nodes {
    if node == nil || node.index < 0 || node.index >= length || sequence[node.index] { return false }
    sequence[node.index] = true
  }
  return true
}

/* @^goal: SoT
 *   (-)base: B => H
 *   (+)transition: T[6]
 *   (?)step input: H => sequence(T.0, T.1, cases[must](T.2, T.3), T.4, cases[may](T.5)) => C
 *   (!)frame: H <= C
 */
func SpanOrTwin(length int, nodes NodeSet, spans NodeSet, twins NodeSet) bool {
  if length != len(nodes) { return false }
  if (len(spans) + len(twins)) != length { return false }
  sequence := make([]bool, length)
  for s, _ := range spans {
    if _, ok := nodes[s]; !ok || s == nil || s.index < 0 || s.index >= length || sequence[s.index] { return false }
    sequence[s.index] = true
  }
  for t, _ := range twins {
    if _, ok := nodes[t]; !ok || t == nil || t.index < 0 || t.index >= length || sequence[t.index] { return false }
    sequence[t.index] = true
  }
  return true
}

/* @^goal: MMT
 *   (-)base: B => H
 *   (+)transition: T[3]
 *   (?)step proxy: H => cases[may](sequence(T.0, cases[must](T.1, T.2))) => C
 *   (!)frame: H <= C
 */
func MatchesMayTwin(length int, nodes NodeSet, spans NodeSet, twins NodeSet) bool {
  return SpanOrTwin(length, nodes, spans, twins)
}

/* @^goal: TUS */
func TreeUniqueSpans(ss *SpanSet) (bool) {
  for i, left := range ss.set {
    for _, right := range ss.set[i+1:] {
      if left.Price == right.Price { return false }
    }
  }
  return true
}

func TreeExcludesTwins(ss *SpanSet, span *Span) (bool) {
  if !slices.Contains(ss.set, span) { return false }
  for _, ego := range span.twins {
    if ss.containsItem(ego.id()) { return false }
  }
  return true
}

/* @^goal: LRGR */
func LesserRootsGraphReachable(roots []Item, i Item) (bool) {
  for _, root := range roots {
    if root.id() < i.id() && root.Span().Price < i.Span().Price {
      if !PurchaseStepwiseReachable(root, i) { return false }
    }
  }
  return true
}

func TwinsProxied(span *Span, frontier Item) (bool) {
  if span == nil { return true }
  for _, ego := range span.twins {
    if !slices.Contains(ego.Node().out, frontier) { return false }
    if ego.Span().Price >= frontier.Span().Price || ego.Span().Bound != frontier.Span().Price { return false }
  }
  return true
}

func PurchaseStepwiseReachable(a, b Item) (bool) {
  stack := NewStack()
  for _, o := range a.Node().out { stack.push(o) }
  visited := make(map[int]Item)
  for stack.size() > 0 {
    i := stack.pop()
    if visited[i.id()] != nil { continue }
    if i == b { return true }
    visited[i.id()] = i
    if i.id() < b.id() && i.Span().Price < b.Span().Price {
      for _, o := range i.Node().out { stack.push(o) }
    }
  }
  return false
}

func ExcludedReachProxy(ss *SpanSet, proxies []*Span, item Item) (bool) {
  for _, s := range ss.set {
    if s.Price < item.Span().Price {
      if !ProxyPurchaseStepwiseReachable(s, proxies) { return false }
    }
  }
  return true
}

func HasAlterEgo(span *Span, egoid int) (bool) {
  for _, i := range span.twins {
    if i.id() == egoid { return true }
  }
  return false
}

func HasAlterEgoAt(ss *SpanSet, ego *Span) (bool) {
  span, found := ss.Find(ego.Price, ego.Bound)
  if !found { return false }
  return HasAlterEgo(span, ego.id())
}

/* @^goal: GRGU */
func GreaterRootsGraphUnreachable(roots []Item, i Item) (bool) {
  for _, root := range roots {
    if root.id() >= i.id() || root.Span().Price >= i.Span().Price {
      if PurchaseStepwiseReachable(root, i) { return false }
    }
  }
  return true
}

func HasBoundAt(s *Span, price int) bool {
 if len(s.Node().out) == 0 { return false }
 for _, o := range s.Node().out {
   if o.Span().Price == price { return true }
 }
 return false
}

// TODO: might want this later:
// (?)post-condition[MPCG]: func() bool { for _, i := range set.roots { if PriceCompatibleItems(i, item) { return false } }; return true }()

/* @^goal: MPCI */
func MinimalPriceCompatibleIntersection(ss *SpanSet, matches []*Span, item Item) (bool) {
  for _, s := range ss.set {
    if slices.Contains(matches, s) {
      if !PriceCompatibleItems(s, item) { return false }
      for _, o := range s.node.out {
        if PriceCompatibleItems(o, item) { return false }
      }
    } else if !PriceCompatibleItems(s, item) {
      if ProxyPurchaseStepwiseReachable(s, matches) { return false }
    } else if !ProxyPurchaseStepwiseReachable(s, matches) {
      return false
    }
  }
  return true
}

/* @^goal: DMG */
func DirectedMonotonicGraph(roots []Item) (bool) {
  visited := make(map[int]Item)
  stack := NewStack()
  for _, root := range roots { stack.push(root) }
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
}

/* @^goal: DMSG */
func DirectedMonotonicSubGraphs(pivot Item) (bool) {
  visited := make(map[int]Item)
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

  visited = make(map[int]Item)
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
}

/******** [untagged]  */

func PriceBounds(input []util.Input) (bool) {
  for _, i := range input {
    if i.Price <= 0 || i.Price >= MaxPrice { return false }
  }
  return true
}

func InputSizeBounds(index int, ss *SpanSet, input []util.Input) (bool) {
  return (len(input) < math.MaxInt32) &&
         (index < (math.MaxInt32 - len(input))) &&
         (index >= 0)
}

func PurchasableTrio(a Item, b Item, c Item) (bool) {
  return a.id() < b.id() && b.id() < c.id() && a.Span().Price < b.Span().Price && b.Span().Price < c.Span().Price
}

func OrderedIntersection(matches []*Span) (bool) {
  c := len(matches)
  if c < 2 { return true }
  for i := range (c - 1) {
    if matches[i].Price > matches[i+1].Price { return false }
    if matches[i].Price == matches[i+1].Price {
      if matches[i].Bound >= matches[i+1].Bound { return false }
    }
  }
  return true
}

func GraphAnyReachable(a Item, b []Item) (bool) {
  stack := NewStack()
  for _, o := range a.Node().out { stack.push(o) }
  visited := make(map[int]Item)
  for stack.size() > 0 {
    i := stack.pop()
    if slices.Contains(b, i) { return true }
    visited[i.id()] = i
    for _, o := range i.Node().out {
      if visited[o.id()] == nil { stack.push(o) }
    }
  }
  return false
}

func UniqueTwins(item Item) (bool) {
  cover := make(map[int]*Twin)
  for _, ego := range item.Span().twins {
    if cover[ego.id()] != nil { return false }
    cover[ego.id()] = ego
  }
  return true
}

/******** [generic] */

func ProxyPurchaseStepwiseReachable(span *Span, proxies []*Span) (bool) {
  if slices.Contains(proxies, span) { return true }

  threshold := 0
  for _, s := range proxies { threshold = max(s.Span().Price, threshold) }

  step:
  for _, o := range span.Node().out {
    if slices.Contains(proxies, o.Span()) { return true }
    if o.Span().Price < threshold {
      span = o.Span()
      goto step
    }
  }
  return false
}

func PriceCompatibleItems(a Item, b Item) (bool) {
  return a.id() < b.id() && a.Span().Price < b.Span().Price
}

func PriceCompatibleRange(index int, i Item, plow int, phigh int) (bool) {
  if phigh > MaxPrice { phigh = MaxPrice }
  return i.id() < index && i.Span().Price < plow && i.Span().Bound > phigh
}

func MatchIncludes(ss *SpanSet, span *Span) (bool) {
  low := span.Price
  x, _ := ss.AllIntersections(low, low)
  if !slices.Contains(x, span) { return false }

  high := min(MaxPrice, span.Bound)
  x, _ = ss.AllIntersections(high, high)
  return slices.Contains(x, span)
}

type Stack struct {
  items []Item
}

func NewStack() (Stack) {
  return Stack { items: make([]Item, 0) }
}

func (s *Stack) size() int {
  return len(s.items)
}

func (s *Stack) push(i Item) {
  s.items = append(s.items, i)
}

func (s *Stack) pop() Item {
  if len(s.items) == 0 { return nil }
  i := s.items[len(s.items)-1]
  s.items = s.items[:len(s.items)-1]
  return i
}
