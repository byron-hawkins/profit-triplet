package scheme

import (
  "errors"
	"fmt"
)

type AnnotatedLine {
	File   string `json:"file"`
	Line   int    `json:"line"`
}

type Transition struct {
	tag        string           `json:"tag"`
	index      string           `json:"index,omitempty"`
  location   *AnnotatedLine   `json:"location,omitempty"`
}

func (self *Transition) IsCase() bool { return true }
func (self *Transition) IsCell() bool { return true }
func (self *Transition) Tag() string { return self.tag }
func (self *Transition) Location() *AnnotatedLine { return self.location }
func (self *Sequence) Advance(tag string) (Node, error) {
  return nil, nil
}

type Cell interface {
  IsCell() bool
}

type Sequence struct {
  frames    []Cell     `json:"frames,omitempty"`
  enabled   []Atom

}

func (self *Sequence) IsCase() bool { return true }
func (self *Sequence) Advance(tag string) (Node, error) {
  // check self.enabled for tag
  return errors.Hew("Cannot advance the conclusion")
}

type Case interface {
  IsCase() bool
}

func (self *Case) IsCell() bool { return true }

type Cases struct {
  must      bool      `json:"must"`
  cases     []Case    `json:"cases,omitempty"`
  enabled   []Atom
}

func (self *Cases) Advance(tag string) (Node, error) {
  // check self.enabled for tag
  return errors.Hew("Cannot advance the conclusion")
}

type Conclusion struct {
  tag        string
  location   *AnnotatedLine
}

func (self *Conclusion) Tag() string { return self.tag }
func (self *Conclusion) Location() *AnnotatedLine { return self.location }
func (self *Conclusion) Advance(tag string) (Node, error) { return errors.Hew("Cannot advance the conclusion") }

type Hypothesis struct {
  tag        string
  location   *AnnotatedLine
}

func (self *Hypothesis) Tag() string { return self.tag }
func (self *Hypothesis) Location() *AnnotatedLine { return self.location }

type Atom interface {
  Tag() string
  Location() *AnnotatedLine
}

type Node interface {
  Advance(tag string)    (Node, error)
}

// ok, but need to return the immediate container of c... maybe all need a field `container`?
func findEnabled(tag string, candidates []Atom) Atom {
  for _, c := range candidates {
    if c.Tag() == tag { return c }
  }
  return nil
}

type Transform struct {
  entrypoint   any    `json:"entrypoint"`
}

type Frame struct {
  this Case
  index int
}

type Stack struct {
  context []Frame
}

type Scheme struct {
  hypothesis Hypothesis
  conclusion Conclusion
  entrypoint Node
}

func (self *Scheme) Walk() *Walk {
  walk := Walk { self, Stack { make([]Frame, 0, 0x10) } }
  // case entrypoint.(type):
  // Transition: singleton
  // Cases: how to handle?
  // Sequence: push frame
}

type Walk struct {
  scheme *Scheme
  stack Stack
}

func (self *Walk) Advance(tag string) Atom {
}





