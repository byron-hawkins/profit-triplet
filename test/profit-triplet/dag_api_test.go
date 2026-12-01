package dag_test

import (
  "fmt"
	"testing"

	"demo/profit-triplet/pkg/util"
	"demo/profit-triplet/internal/profit-triplet"
)

func TestFoo(test *testing.T) {
 	set := dag.NewPriceSpanSet()

	inputs := util.Generate(5)
  for i, input := range inputs {
  	span, e := set.NewSpan(&input)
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

