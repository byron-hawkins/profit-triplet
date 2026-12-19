# Symbolic-abstraction naming and semantic rules

This document supplements
[`symbolic-abstraction.bnf`](./symbolic-abstraction.bnf). The BNF describes
the annotation's surface syntax; the rules here define naming conventions
and constraints that ordinary BNF cannot express.

## Names and Go declaration resolution

The BNF's `*-name` convention denotes an author-chosen Go identifier in the
namespace of the construct using it; it is not a literal production name.
Declaration freshness, where required, applies when a declaration introduces
a name. References resolve to that declaration and reuse its spelling.
Element IDs are separate source labels and are governed by their own BNF
definition.

Go declarations and references use ordinary Go package name resolution.
They may be placed in different files of the same selected Go package.
Imports remain file-scoped as in Go. Function calls in annotation fragments
use ordinary Go call syntax; there is no `@` call prefix or same-file
restriction.

## Concretized data models and summaries

A summary annotation names its data model using `<data-model-name>`. A
`data-model` summary annotates the model type and binds it to the represented
Go type using a summary binding. `constructor`, `modification`, and
`accessor` summaries name the same data model and bind its operations as
specified in [`symbolic-semantics.md`](./symbolic-semantics.md).

The `.{model}` projection resolves the represented type and its associated
model instance as specified in [`symbolic-kinds.md`](./symbolic-kinds.md).
Model instances and their bindings follow program dataflow; the projection
does not create an association.

Data models are trusted contracts. Do not compare their behavior with the
represented implementation or inspect that implementation to validate the
model. Resolve members and report blocking conditions according to the
global constraints in `symbolic-semantics.md`.

## Roles and access

Role declarations, access constraints, and role transitions use the syntax in
the BNF and the semantics in `symbolic-semantics.md`. The `is` transition
checks a role; `becomes` changes it. Optional `as` conditions use Go type
assertion semantics. The retired `immutable`, `under`, and `model{...}`
annotation forms do not define policies or associations.

## Abstract collection state context

AC membership is purely abstract: it is not initialized from, or
automatically kept in sync with, a Go field or a data-model field.

A collection selector resolves to the synthetic member specified in
[`symbolic-kinds.md`](./symbolic-kinds.md). Its expression restrictions,
per-instance association, and collection operations are specified in
[`symbolic-semantics.md`](./symbolic-semantics.md).

A state annotation may occur only on a method declared for the Go type that
declares the selected AC, or on a statement in that method's body. It may not
occur in a nested function literal or a different function. The selector must
identify the AC associated with the actual receiver instance for that method
invocation, including when the receiver is accessed through an alias. For
example, `state[set.S]` in a `PriceSpanSet` method with receiver `set`
updates that receiver's `S`. A state annotation outside the required method
context is a specification error.

## Why this is not encoded in the BNF

BNF can describe the shape of an identifier token, but it cannot by itself
express that a declaration's identifier has not appeared before, or that a
later reference must equal the spelling of a particular earlier
declaration. Those are contextual, cross-occurrence constraints. A grammar
tool may enforce them with semantic actions, symbol-table checks, or an
attribute grammar, but they are specified here rather than encoded as
ordinary productions.

Parsing still requires the source annotation to conform to the productions
in `symbolic-abstraction.bnf`. The naming rules do not relax syntactic
requirements or make a malformed annotation valid.
