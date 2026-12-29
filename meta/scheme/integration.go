package scheme

import (
  "errors"
	"fmt"
)

func push[T any, Onto []*T](t *T, onto Onto) { onto = append(onto, t) }

type AnnotatedLine {
	File   string `json:"file"`
	Line   int    `json:"line"`
  atoms  []Atom
}

func (self *AnnotatedLine) key() string { return fmt.Sprintf("%s:%d", self.File, self.Line) }
func makeKey(file string, line int) string { return fmt.Sprintf("%s:%d", file, line) }

type Transition struct {
  scheme     *Scheme          `json:"scheme"` // only the id though
	tag        string           `json:"tag"`
	index      int           `json:"index,omitempty"`
  location   *AnnotatedLine   `json:"location,omitempty"`
}

func (self *Transition) IsCase() bool { return true }
func (self *Transition) IsCell() bool { return true }
func (self *Transition) Scheme() *Scheme { return self.scheme }
func (self *Transition) Tag() string { return self.tag }
func (self *Transition) Index() int { return self.index }
func (self *Transition) Location() *AnnotatedLine { return self.location }
func (self *Sequence) Advance(tag string) (Node, error) {
  return nil, nil
}

type Cell interface {
  IsCell() bool
}

type Sequence struct {
  cells     []Cell     `json:"frames,omitempty"`
  // enabled   []EnabledAtoms  // not necessary, just use cells[9] if it's a Cases, else singleton
}

func (self *Sequence) IsCase() bool { return true }
func (self *Cases) Add(c Cell) { push(c, self.cells) } // parser gets these first from a goal annotation's scheme, but no location is there
func (self *Sequence) Advance(tag string) (Node, error) {
  for _, c := range self.cells {
    switch cell := c.(type) {
    case Cases:
      for _, e := range cell.enabled {
        for _, a := range e.set {
          if a.Tag() == tag {
            switch descend := a.(type) {
            case Sequence:
              push(descend)
              return descend.Advance(tag), nil
            case Transition:
              push(descend)
              return descend, nil
            }
          }
        }
      }
      if cell.must { return nil, nil }
    case Transition:
      push(cell)
      return cell, nil
    }
  }
  return nil, nil
}

type Case interface {
  IsCase() bool
}

type Cases struct {
  must      bool      `json:"must"`
  cases     []Case    `json:"cases,omitempty"`
  enabled   []EnabledAtoms
}

func (self *Cases) IsCell() bool { return true }
func (self *Cases) Add(c Case) { push(c, self.cases) }
func (self *Cases) Advance(tag string) (Node, error) {
  // check self.enabled for tag
  return errors.Hew("Cannot advance the conclusion")
}

type EnabledAtoms struct {
  this Case
  set  []Atom
}

type Hypothesis struct {
  scheme     *Scheme          `json:"scheme"` // only the id though
  tag        string
  location   *AnnotatedLine
}

func (self *Hypothesis) Scheme() *Scheme { return self.scheme }
func (self *Hypothesis) Tag() string { return self.tag }
func (self *Hypothesis) Location() *AnnotatedLine { return self.location }

type Conclusion struct {
  scheme     *Scheme          `json:"scheme"` // only the id though
  tag        string
  location   *AnnotatedLine
}

func (self *Conclusion) Scheme() *Scheme { return self.scheme }
func (self *Conclusion) Tag() string { return self.tag }
func (self *Conclusion) Location() *AnnotatedLine { return self.location }
func (self *Conclusion) Advance(tag string) (Node, error) { return errors.Hew("Cannot advance the conclusion") }

type Atom interface {
  Scheme() *Scheme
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
  goal                 string
  VerificationContext  *context

  hypothesis           *Hypothesis
  conclusion           *Conclusion
  entrypoint           Node


  // switch node := entrypoint.(type) {
  // case Cases: each node.enabled[i] has node.cases[i] plus descendant entry atoms
}

func (self *Scheme) BindHypothesis(file string, line int, tag string) (*Hypothesis, error) {
  if self.hypothesis != nil { return nil, errors.New("Cannot replace a bound hypothesis") }
  self.hypothesis = &Hypothesis { self, tag, self.context.annotated(file, line) }
  push(self.hypothesis, self.hypothesis.location.atoms)
  return self.hypothesis, nil
}

func (self *Scheme) BindConclusion(file string, line int, tag string) (*Conclusion, error) {
  if self.conclusion != nil { return nil, errors.New("Cannot replace a bound conclusion") }
  self.conclusion = &Conclusion { self, tag, self.context.annotated(file, line) }
  push(self.conclusion, self.conclusion.location.atoms)
  return self.conclusion, nil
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

type VerificationContext struct {
  schemes   map[string]*Scheme
  lines     map[string]*AnnotatedLine
}

func (self *VerificationContext) Scheme(goal string) *Scheme {
  if scheme, ok := self.schemes[goal]; !ok {
    scheme = &Scheme { goal: goal, context: self }
    self.schemes[goal] = scheme
  }
  return scheme
}

func (self *VerificationContext) annotated(goal string) *AnnotatedLine {
  key := makeKey(file, line)
  if a, ok := self.lines[key]; !ok {
    a = &AnnotatedLine { file, line, make([]Atom, 0) }
    self.lines[key] = a
  }
  return a
}



