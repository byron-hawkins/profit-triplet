# meta

`meta` is a standalone Go module. Build it from this directory:

```sh
go build -o meta .
```

Run the resulting executable from the Go project being checked:

```sh
/path/to/meta/meta lint
/path/to/meta/meta lint ./...
/path/to/meta/meta lint -tags=example ./internal/...
/path/to/meta/meta lint -o annotations.json ./...
```

Package patterns and build-selection flags are passed to `go list`; with no
pattern, the current package is used, as with `go build`. Test files and
dependencies are not checked unless selected as ordinary package files.
The working directory is the project being checked, not the `meta` module.

`meta build` performs limited compiler-assisted checks without executing the
generated code:

```sh
/path/to/meta/meta build ./internal/profit-triplet
/path/to/meta/meta build ./...
```

It supports library and executable packages. It checks simple single-line
conditions and model projections, and reports unsupported encountered cases
as `NYI`, including postconditions after compound or terminating statements.
Loop-head preconditions and postconditions are checked before the loop when
their names are available there; this does not evaluate conditions at exits.
For each concrete call to a constructor named by a `constructor` binding,
the corresponding model constructor is invoked in unreachable generated
source so the Go compiler checks it; constructors without concrete calls are
not checked speculatively. `data-model` bindings are used only to resolve
concrete model projections. Role declarations generate temporary enum and
map declarations, and each role transition generates an unreachable map
lookup or assignment that the compiler checks. This checks only Go names,
scopes, and types; it does not track role values or validate transitions.
Abstract collections generate temporary synthetic fields: sets use
`map[T]struct{}` and lists use `[]T`. State operands generate unreachable
probes for the qualified collection selector and operand. These probes check
Go scope and operand types, not collection contents or set/list operation
semantics. The specified `containsEquivalent` and `sequence` read operations
are lowered to standalone, typed helpers. Helpers are compiled but never
executed. Fields are injected only when referenced. Annotation headers and
bindings are not counted as separate items.
Referenced dependency collection fields are added to the overlay as needed;
dependency annotations are not checked unless explicitly selected. A detected
unkeyed struct literal for a used collection type is reported as `NYI`.
Cross-package and
generic collection state targets are currently `NYI`. Supported build flags are `-tags`, `-mod`,
`-modfile`, `-p`, `-gcflags`, `-asmflags`, `-ldflags`, `-buildvcs`,
`-race`, `-trimpath`, `-a`, and `-v`; other flags and cgo are `NYI`.
Successful compilation does not prove a condition or validate a model.
Temporary expanded source removes ordinary comments while preserving
annotations and Go directives; original source files are unchanged.

The linter reports the first error in each annotation on stderr at its source line and
returns a nonzero exit status on errors. `-o` writes versioned JSON only
when the entire check succeeds. An existing output file is not removed or
changed on a failed check; always check the exit status before using it.
The JSON records selected source paths and SHA-256 hashes, parsed annotation
structure, and embedded Go fragments as text. Version 5 records summary
bindings, role declarations, access constraints, and role transitions, as
well as summary labels, goal tags, equivalence sets, and conditions. Role
transitions occur in the `invariants` list alongside conditions, preserving
their source order. Each transition records its `verb` (`is` or `becomes`)
and optional `type_condition`. Conditions retain their ordered subgoal
bindings with their kind, goal tag when present, and predicate names.
A state's `collection` contains its full
qualified selector. Goal `scheme` entries preserve nonempty induction-rule
lines as text without checking their syntax; tagged conditions record their
`atom`, and tagged state updates such as `(+)state[G: (+)T.0]` record their
`transition`.
Neither command interprets schemes or subgoal bindings
or verifies proofs. The format does not contain Go ASTs or resolved symbols.

Internally, parsed role selectors and their source lines are retained for
`meta build` probes; this does not change the lint JSON format.

Apart from scheme-rule contents, this is a syntax-only implementation of the
annotation forms described in `model/meta/symbolic-abstraction.bnf`. It checks comment formatting, the
annotation structure, and syntactic Go fragments, including the annotation
extensions to Go. The parser is implemented in Go and must be updated when
the BNF changes; it does not load the BNF dynamically. Legacy `model{...}`,
`immutable`, and `under` annotation forms are no longer accepted.
The linter checks `.{model}` syntax in Go fragments and rejects calls,
conversions, type assertions, composite literals, explicit dereferences,
and model projections in restricted Go expressions. It does not check generic
syntax or resolve names to identify function-typed constructs. Summary
binding sources are checked syntactically; resolving them is a semantic
check. Element IDs may use Go
keywords, as in `F#return`.

It does **not** check whether names or types exist, whether annotations are
attached to the right Go constructs, type compatibility, expression scope,
pointer safety, collection ownership, policy compliance, or invariants.
Those are contextual or analysis-dependent requirements of the BNF and
supplementary semantic rules. Passing `meta lint` is not a proof of them.
