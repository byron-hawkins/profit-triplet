# Compiler-assisted annotation checking: draft 1

Status: design proposal, not implemented. This draft records the selected
scope and the decisions still needed before implementation. The authoritative
annotation syntax and semantics remain the current
[BNF](../meta/symbolic-abstraction.bnf) and
[semantic rules](../meta/symbolic-abstraction-rules.md). The existing
[`meta lint`](../../meta/README.md) is a syntax-only checker, not this pass.

Future work may append to this document or create a linked, versioned
successor. Identify changes to the supported subset and compatibility
contract explicitly; do not silently reinterpret an existing annotation or
present an older check as covering new semantics.

## Purpose and boundary

Use Go's compiler to check selected annotation contexts: variable scope,
names, selectors, argument and result types, and boolean condition types.
Transform annotated Go into temporary, ordinary Go source plus a source
map, compile the transformed package, and report errors against the original
source. This is a checking pass, not invariant evaluation or a proof.

Data models and summaries define the modeled world. Generate and check
synthetic representations of them; do not require modeled methods or
members to exist in the concrete modeled component, compare summaries to
its API, or check its implementation. Model selection and annotation-local
generic binding still follow the applicable annotation rules. For example,
a model and its summaries can describe `Find` for a validly tagged
`vector.Vector` even if that concrete type has no `Find`.

The compiled expansion is a **faux compile**: do not run the generated
checks or execute project code to evaluate annotations. Successful
compilation does not prove a condition, policy, or state correspondence.

## Inputs and outputs

- Discover the selected Go packages and files using Go's build selection
  and the caller's package patterns and build flags, consistent with the
  existing linter's documented behavior. Parse annotations against the
  current BNF before expansion.
- Preserve the original source files. Produce temporary expanded Go files,
  plus a mapping from expanded locations to original source or annotation
  locations. Multiple files and packages require the corresponding set of
  expanded files and mappings, not just one file for the whole project.
- Compile in the original package/module context, including its other
  selected source files and imports. `go build -overlay` is a candidate for
  substituting transformed files without editing the project; validate its
  behavior for the chosen supported package and file kinds.
- Map diagnostics from generated fragments to their originating annotation,
  ideally its particular line and column. Keep diagnostics from unchanged
  original code identifiable as ordinary Go errors. Generated-helper errors
  that have no source origin must be reported as checker errors, not
  attributed arbitrarily to a user annotation.
- Regenerate the expanded files and maps after relevant source, annotation,
  model, build-flag, or dependency changes; do not reuse stale mappings or
  outputs. A failed parse, transformation, compile, or unsupported required
  construct must produce a clear diagnostic and nonzero status, not a
  successful result.

The existing JSON report records annotation-level locations and fragment
text, but not a source span for each invariant, substitution, or model
fragment. Precise mapping may require extending the internal parse result or
the report format; do not infer fragment locations from a stale report.

## Selected expansion

The following are goals of this first checker, subject to the implementation
gates below. The checker must state exactly what it covers.

1. **Data models and summaries.** Turn each data-model declaration into a
   synthetic Go representation, and each associated summary into a
   corresponding synthetic function or method. Translate model-member
   references and summary receivers into that representation. Resolve model
   association by the annotation rules, not by inspecting the modeled
   implementation. Handle type parameters and pointer matching; concrete
   specialization is permitted and avoids requiring a template to type-check
   for every possible type argument.
2. **Abstract models.** Emit a matching top-level boolean function with the
   declared parameters and body. Translate annotation model calls in
   expression positions and handle the grammar's implicit-return form.
   Preserve the annotation rules' same-source-file model-reference scope,
   even though ordinary Go package declarations have wider visibility.
3. **Abstract collections.** Represent each declared set or list as a
   synthetic field on its annotated type, or as an equivalent checked
   representation if a literal field is not viable. Preserve per-instance
   association and the declared element type.
4. **Conditions.** Emit a Go boolean check for each selected precondition
   and postcondition in the correct checking scope. For instance, an
   ordinary statement postcondition may need names introduced by the
   statement. Attach to complete Go constructs, not text lines. A
   postcondition directly on a `return` is a specification error and fails
   evaluation under the semantic rules.
5. **State updates.** Emit a corresponding type-checkable statement or
   equivalent check for each selected state update. Resolve the declared
   collection and the applicable receiver; preserve the distinction
   between singleton and supported collection operands. Do not silently
   reinterpret an incompatible operand as valid.

For illustration, a data model `SpanSet []V` for a tree instantiated with
`V = *Span` could be represented by a fresh synthetic struct containing
`SpanSet []*Span`. A specialized summary would use that struct as its
receiver. This is illustrative rather than a prescribed generated API:
real translations must also handle references to the modeled member from
other annotations and avoid collisions with project names.

## Scope and control flow

The pre/post placement problem is not solved by inserting text immediately
before and after a line:

- A statement can span multiple lines, and a function annotation precedes a
  declaration rather than a statement inside its body.
- An annotated declaration can introduce a variable used by its
  postcondition; the precondition and postcondition therefore have
  different scopes.
- A `loophead` postcondition applies on exits including `return` and panic.
  A check placed after an infinite loop can also make an otherwise valid
  value-returning function fail Go's terminating-statement check. Return,
  break, continue, goto, labels, and nested functions require deliberate
  handling.
- This pass only needs a faithful **type-checking context**, not runtime
  instrumentation. It must not change the result of original Go
  type-checking merely because of synthetic placement. Full runtime or
  proof semantics require separate work.

Generated names must not shadow or collide with user names, and added
synthetic fields or declarations must not inadvertently invalidate
original code, including unkeyed struct literals. Preserve file-level
imports, generic instantiations, and lexical scopes. Report unsupported
cases rather than guessing a binding or accepting a weaker context.

## What this pass does not establish

The Go compiler does not by itself check annotation formatting or placement,
element-tag and label meaning, uniqueness and model binding, induction-goal
tags or equivalence sets, condition modes, pre/post proof obligations,
alias/substitution semantics, collection correspondence and operations,
`immutable`/`under` policies, or state-update permissions. Parsing and any
explicitly selected contextual checks must handle their own requirements.

It also cannot establish model-call acyclicity, argument purity, non-nil
dereferences, subscript safety, collection ownership, invariant truth, or
other value-flow and proof obligations merely by compiling. Preserve the
metadata needed for later passes; a successful selected check is not a
claim that these properties hold.

## Decisions required before implementation

1. **Coverage and CLI:** Which annotation forms and edge cases must the
   first release support without an unsupported error, and what command,
   flags, and success message distinguish it from existing `meta lint`?
   In particular, decide treatment of `alias`, `%values` substitutions,
   substitution invariants, `@==` qualifiers, and uninstantiated generic
   models. The selected forms above must not be silently skipped.
2. **Model lowering:** How are data-model values, synthetic methods, and
   modeled selectors represented and bound across all relevant files and
   instantiations? Define how summary aliases, including inline Go and
   model-call forms, are transformed. Resolve multiple model members and
   potentially conflicting synthetic method names without checking the
   concrete API.
3. **Collection lowering:** Choose a representation and type-checking
   strategy for sets, lists, and singleton versus collection operands,
   including non-comparable element types and modeled vector operands.
   Define which existing contextual rules this pass enforces.
4. **Checking contexts:** Specify Go-AST-based placement or alternative
   probes for function conditions, statement declarations, loops, labeled
   statements, return and other control transfers, and multiple exits.
   Define which variables are in scope at each pre/post point and how to
   avoid altering original Go validity.
5. **Package and diagnostics:** Specify overlay handling for multiple files,
   cgo and other build-selected inputs, imports used only by annotations,
   generated helpers, compiler diagnostic remapping, and handling of an
   already-invalid original package. Decide the map format and how
   line/column precision and unsupported compiler diagnostics are reported.
6. **Intermediate contract:** Decide whether to extend the existing
   versioned annotation JSON or use an internal representation and
   separate map. Preserve source spans, untouched annotation metadata,
   source hashes, build inputs, and enough information for later checkers;
   specify compatibility if an externally consumed format changes.

## Acceptance criteria once decisions are resolved

- Existing `meta lint` behavior remains available; failures and unsupported
  constructs cannot be reported as full validation success.
- Focused fixtures cover in-scope and out-of-scope names, shadowing,
  declarations and postconditions, return restrictions, function and
  loop-head conditions, labels/control flow, and multiline statements.
- Fixtures cover specialized models and summaries, including a modeled
  method absent from the concrete type, member references, model calls,
  collections and state operands, and invalid or ambiguous associations.
- Package fixtures exercise multiple files, build selection, imports,
  diagnostic mapping, regeneration after edits, and nonzero failures.
  Unchanged project source and generated checks are never executed as part
  of annotation evaluation.
