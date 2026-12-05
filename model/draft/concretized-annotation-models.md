# Concretized annotation models: agreed design

Status: design record for the `meta build` type-checking and model-extraction
work. The source refactor and BNF update are in progress. After those are
complete, verify each agreement here against the BNF, add remaining semantic
rules, and implement the required behavior in `meta`. This document records
the agreed target; it does not assert that the current grammar or parser
already implements it.

Future compatible refinements may append detail here or create a linked,
versioned successor. Preserve the decisions and bindings below unless a
successor explicitly revises them.

## Scope boundary

This design covers `meta build` and features required by it: parsing and
resolving the annotation forms described here, extracting their Go model
declarations, expanding summarized-type references, and type-checking the
result in the selected Go package context.

## Concrete declarations define the models

- A `data-model` annotation labels a concrete Go type that defines the
  parallel data-model type. Its fields and Go types define the model's
  structure.
- A summary annotation labels a concrete Go member function of that model
  type. The function's Go signature and body define the summarized operation.
- A `constructor` annotation labels a concrete Go function that constructs
  the data-model type. Its signature and body define the model constructor.
- An abstract-model annotation labels a concrete Go function. Its Go
  declaration supplies the function name, parameters, result, and body;
  annotation metadata such as induction-goal and equivalence tags remains
  associated with that declaration.
- Calls to these functions in ordinary Go declarations use ordinary Go call
  syntax and normal package scope. Annotation expressions that refer to
  abstract-model functions use the function name and arguments; the
  declaration's annotation identifies its model role.
- Model declarations may be placed in another source file of the same Go
  package. Resolve declarations using ordinary Go package name resolution.
  Imports remain file-scoped and are resolved according to Go.

The Go declarations and their bodies define the modeled world. Model
association is determined by their annotations and Go types, not by requiring
the represented type to declare matching members.

## Generic specialization and summarized types

- A model annotation may specialize a generic represented type, for example
  `interval.SearchTree[*Span,int]`. Bind its type arguments to the
  corresponding generic parameters when resolving the model type, summary
  signatures, constructors, and references.
- Specialization is permitted when checking model declarations. Resolve a
  summarized type from its annotation and selected instantiation rather
  than requiring a model declaration to be valid for every possible
  generic instantiation.
- Use the explicit `.{model}` projection when an annotation expression
  needs the data-model type associated with a source field. For example,
  `set.tree.{model}` refers to the model attached to the `tree` field;
  ordinary Go expressions retain their ordinary Go types unless this
  projection is written.
- The projection is valid only on the exact field explicitly annotated as
  a data-model field. Resolve the field in the current Go scope, then resolve
  that field's unique data-model annotation. An absent or non-unique
  association is an error.
- The projected model preserves the source field's pointer indirection:
  a pointer field projects to a pointer to the data-model type.
- A projection denotes the corresponding model value for that field. General
  tracking of assignments and aliases between program values and model
  values is not part of this design.

## Data-model fields and collections

- A field annotation of the form `@== data-model: ModelType` marks that
  particular field as having the named parallel data model. The annotation
  identifies the model type; the field's Go type and associated model
  declaration determine the specialized type and pointerness.
- Remove the `@== as CollectionName` field-association form.
- Retain `@={CollectionName ElementType}` declarations for abstract
  collections. Collection membership is represented by explicit state
  annotations at the relevant update sites; do not infer collection
  membership solely from a data-model field association.

## Constructor resolution for a projected model

When an annotation uses `alias tree.{model}` on a constructor's return
statement:

1. Resolve the alias against the annotated return statement's returned
   composite literal and select its `tree` field initializer.
2. Resolve the field's explicit data-model annotation and its specialized
   model type.
3. Resolve the unique `constructor` declaration associated with that model
   and whose signature supplies the projected model value with the required
   pointer indirection.
4. Use the constructor's declared model body as the model value for that
   construction.

The constructor label and signature, rather than a function-name convention,
identify a model constructor. If no unique matching constructor can be
resolved, `meta build` reports an error. For the current constructor form,
the alias selects the model constructor without supplying constructor
arguments; therefore the matching model constructor must be callable in
that form.

For example, `NewSpanSet() *SpanSet`, labeled as the constructor for the
specialized `interval.SearchTree[*Span,int]` model, provides the value
selected by `alias tree.{model}` for an annotated `tree` field. Resolution
uses the `SpanSet` model constructor; it does not derive that model value
from the concrete implementation of the represented type.

## Required `meta build` behavior

- Resolve annotations and Go declarations across the selected files in the
  same package, including the model function labels and explicit field
  projections described above.
- Type-check specialized data-model types, summary methods, constructors,
  abstract-model functions, and expressions using Go's compiler or type
  checker.
- Require a unique model association and constructor resolution wherever
  the syntax requests one. Report missing, ambiguous, or incompatible
  resolution as an error with the originating source location.
- Preserve source locations through any generated or expanded files so
  diagnostics for model declarations and annotation expressions can be
  attributed to their original source.
