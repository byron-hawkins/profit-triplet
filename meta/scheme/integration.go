//go:build scheme_draft

package scheme

import (
  "errors"
	"fmt"
)

type TagMap[T any] = map[string]*T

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

type TransitionGroup struct {
  tag string
  x   []*Transition
}

type Frame struct {
  this Case
  index int
}

type Stack struct {
  context []Frame
}

type Base struct {
  scheme               *Scheme
  tag                  string
  hypothesis           *Hypothesis
}

type Step struct {
  scheme               *Scheme
  tag                  string
  hypothesis           *Hypothesis
  conclusion           *Conclusion

  entrypoint           Node

  // switch node := entrypoint.(type) {
  // case Cases: each node.enabled[i] has node.cases[i] plus descendant entry atoms
}

type Scheme struct {
  goal                 string
  VerificationContext  *context

  bases                TagMap[Base]
  hypotheses           TagMap[Hypothesis]
  xgroups              TagMap[TransitionGroup]
  steps                TagMap[Step]
  conclusions          TagMap[Conclusion]
}

func (self *Scheme) Base(tag string, hypothesis *Hypothesis) *Base { return self.bases[tag] }
func (self *Scheme) BindBase(tag string) (*Base, error) {
  if _, ok := self.bases[tag]; ok { return nil, errors.New(Sprintf("Cannot replace base '%v'", tag)) }
  self.bases[tag] = &Base { self, tag, hypothesis }
  return self.bases[tag], nil
}

func (self *Scheme) Hypothesis(tag string) *Hypothesis { return self.hypotheses[tag] }
func (self *Scheme) BindHypothesis(file string, line int, tag string) (*Hypothesis, error) {
  if _, ok := self.bases[tag]; ok { return nil, errors.New(Sprintf("Cannot replace hypothesis '%v'", tag)) }
  self.hypotheses[tag] = &Hypothesis { self, tag, self.context.annotated(file, line) }
  return self.hypotheses[tag], nil
}

func (self *Schema) AddTransitionGroup(tag string, arity int) {
  push(&TransitionGroup { tag, make([]*Transition, arity) }, self.xgroups[tag].x)
}
func (self *Scheme) Transition(tag string, index int) *Transition { return self.xgroups[tag].x[index] }
func (self *Scheme) BindTransition(file string, line int, tag string, index int) (*Transition, error) {
  if group, ok := self.xgroups[tag]; !ok { return nil, errors.New(fmt.Sprintf("Cannot add a transition with undeclared tag '%v'", tag) }
  arity := len(group.x)
  if index >= arity { return nil, errors.New(Sprintf"Cannot add a transition #%v to group '%v' of size %v", index, tag, arity)) }
  if group.x[index] != nil { return nil, errors.New(Sprintf("Cannot replace transition %v.#%v", tag, index)) }
  group.x[index] = &Transition { self, tag, index, self.context.annotated(file, line) }
  push(group.x[index], group.x[index].location.atoms)
  return group.x[index], nil
}

func (self *Scheme) Step(tag string) *Step { return self.steps[tag] }
func (self *Scheme) BindStep(tag string, hypothesis *Hypothesis, conclusion *Conclusion) (*Step, error) {
  if _, ok := self.steps[tag]; ok { return nil, errors.New(Sprintf("Cannot replace step '%v'", tag)) }
  self.steps[tag] = &Step { self, tag, hypothesis, conclusion }
  return self.steps[tag], nil
}

func (self *Scheme) Conclusion(tag string) *Conclusion { return self.conclusions[tag] }
func (self *Scheme) BindConclusion(file string, line int, tag string) (*Conclusion, error) {
  if _, ok := self.bases[tag]; ok { return nil, errors.New(Sprintf("Cannot replace conclusion '%v'", tag)) }
  self.conclusions[tag] = &Conclusion { self, tag, self.context.annotated(file, line) }
  return self.conclusions[tag], nil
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
    scheme = &Scheme { goal, self, make(TagMap[Base]), make(TagMap[Hypothesis]), make(TagMap[TransitionGroup]), make(TagMap[Step]), make(TagMap[Conclusion]) }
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



