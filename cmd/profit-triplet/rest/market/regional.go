package market

import (
	"demo/profit-triplet/pkg/util"
	"demo/profit-triplet/internal/profit-triplet"
)

type next struct {
    model     util.Input
    finalize  chan error
}

/* @== roles: &regional {singular} */

type regional struct {
  queue    chan next         /* @= read */
  set     *dag.PriceSpanSet /* @= read */
}

/* @-NewQueue() */
func NewQueue() *regional {
  /* @-NewQueue#Construct:
   *   (?)post-condition: { len(market.set.N) == 0 && market.set.ItemIndex == 0 }
   *   (=)role: &market becomes singular
   */
  market := &regional {      /* @= read */
    make(chan next, 16),     /* nach 16 wartende Aufträge gehen sie verloren */
    dag.NewPriceSpanSet(),
  }
  return market
}

func (self *regional) route(input util.Input) error {
  // • errors
  // • refactor:
  //   • single input
  //   • result

  self.set.GraphWalk([]util.Input {input})
  return nil
}

func (self *regional) Start() chan next {
    go func() {
        for n := range self.queue {
            n.finalize <- self.route(n.model)  // or just self.set.GraphWalk(n.model)?
        }
    }()

    return self.queue
}

// func integrate(regional chan<- next, model util.Input) error {
func (self *regional) integrate(model util.Input) error {
    finalize := make(chan error, 1)
    self.queue <- next { model, finalize }
    return <-finalize
}
