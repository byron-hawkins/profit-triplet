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

The checker reports annotation errors on stderr with source locations and
returns a nonzero exit status on errors. `-o` writes versioned JSON only
when the entire check succeeds. An existing output file is not removed or
changed on a failed check; always check the exit status before using it.
The JSON records selected source paths and SHA-256 hashes, parsed annotation
structure, and embedded Go fragments as text. Version 4 records summary
bindings, role declarations, access constraints, and role transitions, as
well as summary labels, goal tags, equivalence sets, and conditions. Role
transitions occur in the `invariants` list alongside conditions, preserving
their source order. Each transition records its `verb` (`is` or `becomes`)
and optional `type_condition`. The format does not contain Go ASTs or
resolved symbols.

This is a syntax-only implementation of the annotation forms described in
`model/meta/symbolic-abstraction.bnf`. It checks comment formatting, the
annotation structure, and syntactic Go fragments, including the annotation
extensions to Go. The parser is implemented in Go and must be updated when
the BNF changes; it does not load the BNF dynamically. Legacy `model{...}`,
`immutable`, and `under` annotation forms are no longer accepted.
The linter checks `.{model}` syntax in Go fragments and rejects calls,
conversions, and model projections in restricted Go expressions. Summary
binding sources are checked syntactically; resolving them is a semantic
check. Element IDs may use Go
keywords, as in `F#return`.

It does **not** check whether names or types exist, whether annotations are
attached to the right Go constructs, type compatibility, expression scope,
pointer safety, collection ownership, policy compliance, or invariants.
Those are contextual or analysis-dependent requirements of the BNF and
supplementary semantic rules. Passing `meta lint` is not a proof of them.
