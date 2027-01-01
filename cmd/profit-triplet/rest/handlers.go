package main

import (
	"demo/profit-triplet/pkg/util"
	"demo/profit-triplet/internal/profit-triplet"
)

type next struct {
    point     util.Input
    finalize  chan error
}

/* @== roles: &queue {singular} */

type queue struct {
  pipe    chan next         /* @= read */
  set     *dag.PriceSpanSet /* @= read */
}

/* @-NewQueue() */
func NewQueue() *queue {
  /* @-NewQueue#Construct:
   *   (?)post-condition: { len(q.set.N) == 0 && q.set.ItemIndex == 0 }
   *   (=)role: &q becomes singular
   */
  q := &queue { /* @= read */
    make(chan next, 16), /* nach 16 wartende Aufträge gehen sie verloren */
    dag.NewPriceSpanSet()
  }
  return q
}

func (self *queue) route(input util.Input) error {
  // • errors
  // • refactor:
  //   • single input
  //   • result

  self.set.GraphWalk(input)
}

func (self *queue) start() chan next {
    go func() {
        for n := range self.pipe {
            n.finalize <- self.route(n.point)  // or just self.set.GraphWalk(n.point)?
        }
    }()

    return self.pipe
}

// func integrate(queue chan<- next, point util.Input) error {
func (self *queue) integrate(point util.Input) error {
    finalize := make(chan error, 1)
    self.pipe <- next{point, finalize)
    return <-finalize
}
