# `meta build` design and implementation plan

This is a successor to the earlier
[compiler-assisted checker draft](../draft/compiler-assisted-annotation-checking.md).
The current [grammar](./symbolic-abstraction.bnf),
[kinds](./symbolic-kinds.md), and [semantics](./symbolic-semantics.md) take
precedence over that draft.

## Phase 1: Simple compiler-assisted checks

### Goal and estimate

Implement a deliberately limited `meta build` that checks annotation
expressions for Go names, scopes, and types, including simple `.{model}`
projections. It is a **faux compile**: never execute generated code or
claim that an invariant is true. Preserve `meta lint` as a separate command.

Estimated implementation and focused testing by this assistant: **12–20
minutes**, with low confidence until the first implementation is exercised.
The user recorded about **8 minutes** for the original linter; the recent
trio review plus linter/rules update took approximately **3 minutes 11
seconds** from request to recorded response. The extra work here is
compiler integration, contextual placement, model lookup, and diagnostic
mapping, not a human-development estimate. The estimate covers only the
subset below; the later work is not included.

After the initial attempt, deduct the time already spent from that maximum
and add **5 minutes** for library-only support. Stop again if further
complications arise.

### Supported subset and result

- Discover packages using the existing Go package selection and lint their
  annotations. Use the actual source and build flags from this invocation,
  not stale JSON. Keep the existing lint JSON contract unchanged; add
  build-only source spans internally.
- Support selected library packages as well as executable packages. An
  executable-only selection does not by itself select annotations in
  dependencies; do not imply those annotations were checked.
- Check single-line boolean expressions in function pre/postconditions
  whose names are in the function signature, and in pre/postconditions on
  ordinary block statements where the correct Go scope is available.
  Insert statement postcondition checks after declarations so their new
  variables are in scope. Preserve `(!)`, `(?)`, tags, and ordering as
  metadata; compilation checks their expressions, not their proof meaning.
- Check loop-head preconditions and postconditions before the loop when
  their names are available in that scope. These are compile-only probes;
  they do not evaluate conditions at loop entry or exits.
- Resolve simple projections on statically typed locals, parameters, and
  direct field selectors. Cover the current `set.tree.{model}` case:
  `*interval.SearchTree[*Span,int]` maps to `*SpanSet`. Keep generic
  arguments and pointer depth; distinguish packages and resolve imports in
  their file scopes. Use Go declarations/type information as needed, not
  raw type-name strings alone. Do not compare the model's behavior with
  the modeled implementation.
- For a concrete invocation of a constructor named by a `constructor`
  binding, emit a compile-only invocation of the bound model constructor at
  that site, using the concrete call's arguments. Let the Go compiler check
  the generated invocation; do not separately validate constructor
  compatibility or check unused bindings. Treat `data-model` bindings only
  as lookup metadata required by concrete projections, not as standalone
  checks or unchecked items.
- For each role declaration, generate a unique enum containing its declared
  roles plus the built-in `undefined` and `zombie` roles, and an empty map
  keyed by the declaration's role type. For each role transition, emit an
  unreachable lookup that references the named role for `is`, or an
  assignment to that role for `becomes`. Preserve the declaration style
  (type-style or reference-style), variable scope, and any type condition so
  the Go compiler checks names and types. These probes do not initialize or
  execute the maps, track role values, or validate transition semantics.
- Represent abstract collections as temporary synthetic fields, using
  `map[T]struct{}` for sets and `[]T` for lists. At each state detail, emit
  an unreachable probe at a scope where its qualified selector and operand
  are available. If the collection or operand type is unresolved or the
  operand form is uncertain, report it rather than guessing. These probes
  check Go names, scopes, and operand types only:
  they do not execute updates, track per-instance collection contents, or
  implement set/list union, intersection, or difference semantics.
- Lower the explicitly specified synthetic read operations with standalone
  package functions, grouped by operation, collection kind, and resolved
  element type. Define one helper set for each distinct group, not for each
  collection field: abstract collections with the same kind and element type
  have the same Go representation and can share helpers. For example, the
  `N`, `S`, and `T` set fields on `PriceSpanSet` all have type
  `map[*Node]struct{}` and can use one set of helpers. Keep list helpers
  separate because their representation is `[]E`.
  - Implement `containsEquivalent` and `sequence` from their semantic
    templates. `len` and ordinary read-only Go operations on a list use the
    native Go operations on the synthetic representation; they need no
    synthetic helper.
  - Rewrite each encountered synthetic method-style invocation to a call to
    the matching helper, passing the collection expression as its first
    argument. Let the compiler check the helper body, comparator, receiver,
    and arguments. These are compiler probes only; the helpers and calls are
    never executed.
  - Declare helpers where their element type and imports resolve, and add
    collision-free names and any imports required by the specified
    `maps`/`slices` templates. Do not build general operation discovery or
    value-flow analysis for this lowering.
- A `meta build` invocation may succeed only for the compiler checks it
  actually performs. Report annotation categories outside those checks as
  **not checked**, with counts; do not imply that the whole specification
  was checked.
  If a selected expression requires an unsupported scope, type, or
  transformation, report `NYI` for that feature at that annotation and
  return nonzero. Use `NYI (OFAM)` specifically for OFAM limitations.
  Report real syntax, name, or type errors distinctly.
- Actual loop-head exit evaluation, role propagation/flow analysis, access
  analysis, abstract collection updates, modeled-call lowering, and general
  value-flow tracking are outside this phase. Do not silently drop them or
  call their absence a semantic restriction.

### Implementation

1. Reuse lint's package discovery and parser. Associate each annotation with
   its Go declaration or complete statement, and record the original
   file, line, and column of **each detail**, rather than only the comment
   opening. Build a package-scoped map from each resolved represented type
   to its annotated model declaration; resolve only what a checked use
   actually needs. Unsupported or ambiguous encountered cases must not be
   guessed.
2. Obtain the receiver's declared type using lexical/type information,
   strip and remember pointer depth, find its model, then construct the
   corresponding model type. Resolve imports and generic arguments by Go
   identity; aliases beyond the supported resolution path are `NYI` when
   encountered. No inspection of modeled implementation behavior is needed.
3. Generate temporary replacement source in the original package context.
   For each supported condition, emit a dead `if false` block at the
   appropriate scope containing a boolean check. Replace each projection
   with a fresh, correctly typed placeholder, and separately type-check the
   original receiver expression. For example, a check of
   `TreeUniqueSpans(set.tree.{model})` can use:

   ```go
   if false {
       _ = set.tree
       var metaProjection0 *SpanSet
       if !(TreeUniqueSpans(metaProjection0)) {}
   }
   ```

   Generate collision-free names. The placeholder is only for type
   checking: it is not the bound model instance and must never be executed.
   Generate role enums and empty maps for declared role sets, then place each
   transition probe in a dead block where its variable is in scope. `is`
   probes compare the lookup to the role constant; `becomes` probes assign
   the constant into the map. Map each check to its original annotation line.
   Generate synthetic fields for abstract collections and insert map-index
   or `append` probes for state operands in dead blocks. Lower encountered
   `containsEquivalent` and `sequence` calls to standalone helpers grouped
   by operation, kind, and resolved element type; rewrite the call receiver
   as the helper's first argument. Build each helper from its semantic
   template, with collision-free package-level names and the required imports.
   Keep native `len` and ordinary read-only list operations native. These
   probes only make the compiler check types; do not model or execute
   collection updates or helper calls.
4. Invoke `go build -overlay` once per selected package with temporary
   replacement files and the applicable build flags. Direct each build to a
   distinct temporary **file**, not an output directory: this works for a
   library archive as well as an executable. Preserve the original package
   selection and remove all temporary outputs. Never overwrite source or
   publish the faux-build output as a runnable program. Translate diagnostics
   using the generated-source map, preserve original Go errors, and report
   unmappable helper errors explicitly. Remove temporary artifacts.
5. Add focused tests for scopes and shadowing, function and statement
   conditions, statement declarations, model pointer/generic matching,
   missing models, invalid Go expressions, source mapping, and unsupported
   forms. Verify unchanged lint behavior, run tests and vet, and exercise a
   library-only and executable package fixtures through the real overlay
   compiler.

### Source-line mapping

For the supported subset, enforce one **direct origin** per generated
physical line: one annotation detail, one original Go source line, or
synthetic scaffolding. Emit each annotation detail as its own set of
generated lines; do not concatenate fragments from different annotation or
source lines. A single annotation may generate several lines or copies.
Record model declarations and other dependencies as separate related
locations, not as a second direct origin for the generated line.

Keep an explicit generated-file/line-to-origin map. Preserve or split
original source text only at Go-safe boundaries; report unsupported
placement rather than alter scope or syntax. Track column spans for copied
expressions and generated replacements where possible; otherwise report the
correct original line without inventing a column. Synthetic helper
failures remain checker errors. Multiple locations in one compiler
diagnostic are translated independently.

This significantly simplifies line-level translation, but does **not**
eliminate a map, column-offset handling, or multi-location diagnostics.
An overlay probe confirmed that compiler errors can name the *replacement*
file rather than the original path, so map both compiler-visible paths and
generated positions. `//line` directives are optional, not a substitute
for this map. More difficult rewrites remain later-phase work; the
one-direct-origin property has not been established for all Go constructs.

### Current baseline

The current DAG package builds with `GOPROXY=off go build
./internal/profit-triplet`, and `meta lint` reports 86 annotations checked.
The model binding's `interval` import is now present in `dag-model.go`.
The generated checks may nevertheless reveal annotation errors: for
example, `len(set.tree.{model})` projects to `*SpanSet`, which is not a Go
slice or other `len`-compatible type. Do not alter the source to make the
design or checker pass.

## Phase 2: Complex tasks and general completion

These are separate from the Phase 1 estimate. Each item starts with the
limited version above and can be expanded independently where dependencies
permit; split this phase further when implementation experience justifies
it.

- **Control flow and placement:** extend from simple block statements to
  multiline and nested constructs, labels, `goto`, `break`, `continue`,
  panic, return, loop-head entry/exit conditions, and function exits.
  Preserve scope and terminating-statement behavior. Continue mapping every
  generated line to one direct origin where possible; report exceptions
  rather than misattribute diagnostics.
- **General model resolution:** extend direct, declared receiver types to
  aliases, inferred locals, imported or generic model types, nested
  projections, and ambiguous or unavailable bindings. Resolve by identity
  and only when needed. Do not turn implementation limitations into model
  restrictions or inspect modeled behavior.
- **Model operation lowering and dataflow:** extend typed projection probes
  to bound accessors/modifications, nested return shapes, pointer/struct
  copies, and model-instance association through dataflow. Constructor calls
  are compile-checked only at concrete uses as described in Phase 1; do not
  add speculative compatibility checks. Trust the declared models and
  report a missing binding only when a checked use needs it.
- **Abstract collections and state:** compile-only synthetic fields, state
  probes, and lowering of the explicitly specified read operations are in
  Phase 1. Later work can add per-instance association, set/list state-update
  semantics, vector models, and contextual restrictions. A compile check
  does not prove collection membership.
- **Role and access semantics:** the compile-only role declaration and
  transition probes above do not track state. Any later semantic work should
  add role propagation through calls, assignments, and control-flow joins,
  plus contextual access effects. Keep role propagation separate from model
  association; honor `is` versus `becomes`.
- **Other annotation semantics:** add aliases, goal/tag resolution,
  equivalence sets, summary binding checks, and contextual restrictions as
  individually supported checks, rather than treating syntax acceptance
  as semantic validation.
- **Package and diagnostics completeness:** expand fixture coverage to
  multiple packages/files, build tags, cgo, original `//line` directives,
  annotation-only imports, duplicate declarations, compiler diagnostics
  with secondary locations, and generated-name collisions. Keep original
  and generated errors distinguishable and never silently lose one.
- **Proof and runtime behavior:** not part of this faux compiler. Any later
  evaluator or prover needs its own explicit design and must not equate
  successful compilation with a proved invariant or validated model.
