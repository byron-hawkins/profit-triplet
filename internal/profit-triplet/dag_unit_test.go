package dag

import (
	"fmt"
	"math/rand"
	"testing"

	"demo/profit-triplet/pkg/util"
)

func TestGraph(test *testing.T) {
	input := util.Generate(10)
	mutatedInputs, err := mutateInputs(input)
	if err != nil {
		test.Fatalf("Failed to generate mutated inputs: %v", err)
	}

	inputSets := append([][]util.Input{input}, mutatedInputs...)
	for i, inputSet := range inputSets {
		test.Run(fmt.Sprintf("input-%d", i), func(test *testing.T) {
			testGraphIsAcyclic(test, inputSet)
		})
	}
}

func mutateInputs(base []util.Input) ([][]util.Input, error) {
	const mutationCount = 10
	const priceDomain = 1000
	const priceAttempts = 100

	mutated := make([][]util.Input, mutationCount)
	for i := range mutated {
		input := append([]util.Input(nil), base...)

		if rand.Intn(2) == 0 && mutatePrice(input, priceDomain, priceAttempts) {
			mutated[i] = input
			continue
		}
		if swapInputs(input) {
			mutated[i] = input
			continue
		}
		if mutatePrice(input, priceDomain, priceAttempts) {
			mutated[i] = input
			continue
		}
		return nil, fmt.Errorf("input set %d cannot be mutated", i)
	}
	return mutated, nil
}

func mutatePrice(input []util.Input, priceDomain, attempts int) bool {
	for attempt := 0; attempt < attempts; attempt++ {
		index := rand.Intn(len(input))
		newPrice := rand.Intn(priceDomain)
		oldPrice := input[index].Price
		if newPrice == oldPrice {
			continue
		}

		relevant := false
		for otherIndex, other := range input {
			if otherIndex != index && relativePrice(oldPrice, other.Price) != relativePrice(newPrice, other.Price) {
				relevant = true
				break
			}
		}
		if relevant {
			input[index].Price = newPrice
			return true
		}
	}
	return false
}

func relativePrice(first, second int) int {
	difference := first - second
	if difference > 1 {
		return 1
	}
	if difference < -1 {
		return -1
	}
	return 0
}

func swapInputs(input []util.Input) bool {
	if len(input) < 2 {
		return false
	}

	for attempt := 0; attempt < len(input)*len(input); attempt++ {
		first := rand.Intn(len(input))
		second := rand.Intn(len(input))
		if first != second && input[first] != input[second] {
			input[first], input[second] = input[second], input[first]
			return true
		}
	}
	return false
}

func testGraphIsAcyclic(test *testing.T, input []util.Input) {
	test.Helper()

	set := NewPriceSpanSet()
  for _, i := range input { set.GraphWalk(&i) }
	defer func() {
		set.tree = nil
	}()

  fmt.Println("set.margin: ", set.margin)

	items := make([]Item, 0, set.tree.Size())
	set.tree.InOrderTraverse(func(_, _ int, span *Span) error {
    items = append(items, span)
    for _, ego := range span.twins { items = append(items, ego) }
		return nil
	})
	if len(items) != len(input) {
		test.Fatalf("Graph contains %d items; expected %d", len(items), len(input))
	}

	graphNodes := make(map[Item]struct{}, len(items))
	for _, item := range items {
		graphNodes[item] = struct{}{}
	}

	visited := make(map[Item]bool, len(items))
	inPath := make(map[Item]bool, len(items))
	var visit func(Item) bool
	visit = func(item Item) bool {
		visited[item] = true
		inPath[item] = true
		for i := range len(item.Node().out) {
			successor := item.Node().out[i]
			if _, exists := graphNodes[successor]; !exists {
				test.Fatalf("Node %d references a successor outside the graph", item.id())
			}
			if inPath[successor] {
				return false
			}
			if !visited[successor] && !visit(successor) {
				return false
			}
		}
		delete(inPath, item)
		return true
	}

	for _, item := range items {
		if !visited[item] && !visit(item) {
			test.Fatalf("Graph contains a cycle involving item %d", item.id())
		}
	}
}

func TestFoo(test *testing.T) {
 	set := NewPriceSpanSet()

	inputs := util.Generate(5)
  for i, input := range inputs {
  	span, e := set.newSpan(&input)
    if e != nil { panic(e) }
  	if span.Node().Margin != input.Margin {
  		test.Error("Item margin should be", input.Margin, ", but found %v", span.Node().Margin)
  	}
  	if span.Price != input.Price {
  		test.Error("Item margin should be", input.Price, ", but found %v", span.Price)
  	}
    fmt.Println("• ", i, ": ", span)
  }
}
