package scheme

import (
	"fmt"
)

type AnnotatedLine {
	File   string `json:"file"`
	Line   int    `json:"line"`
}

type Transition struct {
	Tag        string           `json:"tag"`
	Index      string           `json:"index,omitempty"`
  Location   *AnnotatedLine   `json:"location,omitempty"`
}

func (self *Transition) IsCase() bool { return true }
func (self *Transition) IsFrame() bool { return true }

type Frame interface {
  IsFrame() bool
}

func (self *Frame) IsCase() bool { return true }

type Sequence struct {
  Frames    []Frame     `json:"frames,omitempty"`

}

type Case interface {
  IsCase() bool
}

func (self *Case) IsFrame() bool { return true }

type Cases struct {
  must      bool      `json:"must"`
  Cases     []Case    `json:"cases,omitempty"`
}

type Transform struct {
  entrypoint   any    `json:"entrypoint"`
}



