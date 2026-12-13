# Project conversation history - model associations and roles

Summary of discussion after [December 6](./conversation-history.2026-12-06.md),
recorded December 13, 2026. Re-read the current
[BNF](../model/meta/symbolic-abstraction.bnf),
[kind definitions](../model/meta/symbolic-kinds.md), and
[semantics](../model/meta/symbolic-semantics.md) before acting: the user edits
them between reviews. The older semantic rules file is being set aside during
the current review and has not yet been reconciled with the new design.

## Scope and model associations

- Invariant analysis was subsequently reopened; the December 6 restriction
  deferring it is no longer current.
- `meta build` has not been implemented. Earlier time estimates for it and
  future annotation changes were speculative, not delivery commitments.
- The user explored naming a data model explicitly on the declaration of a
  field or local variable. This supersedes the earlier assumption that
  `.{model}` must select a model solely from the represented Go type. The
  current kind definition resolves a projection through the variable's
  `<abstract-model>` annotation and then the matching `data-model` label.
- Explicit model names can be extracted without reflection, but they do not
  by themselves resolve the stem of `set.tree.{model}` or establish which
  instance and aliases a model value belongs to. Go reflection requires
  runtime values or types; static type identity can instead be resolved with
  `go/types` when needed. Instance and alias tracking are separate concerns.
- The current `<abstract-model>` form permits a named declaration identifier
  or an omitted identifier. Its semantics now refers to the sole declarative
  identifier when omitted. The user asked that nameless model associations
  and orphaned definitions be treated as very low priority for now.

## Identity, receivers, and earlier qualifiers

- The user explored symbolic identity and lifecycle state for invariant and
  membership analysis. A numeric runtime address is not a general symbolic
  identity: it does not establish lifecycle or set membership. No complete
  identity or lifecycle analysis was implemented.
- A Go method receiver is a local variable and can be reassigned. The user
  explored protecting a receiver from reassignment and address-taking, and
  propagating that protection to receivers or parameters at calls. This can
  preserve the receiver pointer along covered calls; it does not prohibit
  other aliases from changing the pointed-to object.
- Before the role consolidation, the user specified `immutable` as a
  constraint on modifications *through* the annotated variable, without
  extending the analysis to aliases. Package-scope function parameters and
  method receivers corresponding to it were to carry `immutable` too.
  `singular` prohibited taking the variable's address or assigning to it,
  and required corresponding call parameters and receivers to be singular.
  `under` was to raise a not-yet-implemented analysis error. These are
  historical intentions, not separate current grammar productions: the user
  is consolidating the earlier forms into roles and access constraints.

## Grammar refactor and role semantics

- The BNF imports prose kinds from `symbolic-kinds.md` and associates
  production semantics with `symbolic-semantics.md` using prose-style
  comments. This is intentional. Further clarifications can eventually go in
  `symbolic-abstraction-rules.md` without duplicating definitions already
  present in the new semantics file.
- `<go-variable>` permits an identifier or a dot-only selector chain rooted
  in an identifier, as well as the specified declarations and receivers. Do
  not broaden it to arbitrary Go expressions. The user accepts type aliases
  as role-declaration targets for now.
- Role declaration and access-constraint lists were fixed to be reachable,
  comma-separated, and nonempty when present. The built-in role `undefined`
  is the default until an applicable explicit or implicit transition;
  `zombie` permits no further role transition. Missing explicit assignment
  alone is not a reason to report an unspecified role.
- Explicit transition timing does not prevent subsequent implicit role
  propagation. Once a role is transferred to a variable with a distinct
  identifier, the rules do not implicitly keep its role correlated with the
  original. Do not infer that alias roles must remain synchronized.
- Type-style role declarations are top annotations on Go types. Their roles
  govern pointers to those types; an access through a plain struct value has
  no pointer role. Field access constraints are right annotations.
- Access annotations now apply to all variable introductions on the
  right-annotated line, provided their types match. The supported
  introductions are exclusively struct fields, local variables, and global
  variables. Thus `a, b int /* @= read */` associates the constraints with
  both fields.
- The current grammar also supports reference-style role declarations with
  an internally named type, for example
  `/* @== roles: &T {r} */`. A declaration without `&T` is type-style.
  The reference-style semantics covers local and global pointer variables in
  compilation scope and requires access annotations on their declarations.
  The semantics currently writes the pointer type as `T*`; Go syntax is
  `*T`.
- The user's intended distinction is that reference-style roles constrain a
  pointer variable `p` itself, such as a write in `p = q`, while type-style
  roles constrain accesses through `p`, such as a write in `p.x = y`.
  An `&` on a role transition selects the reference-style role; its absence
  selects the type-style role. The two roles can propagate simultaneously
  and independently. The detailed semantics for distinguishing their state
  and propagation remains to be resolved later; do not treat simultaneous
  propagation as inherently impossible.
- Calls within compilation scope now require a matching role annotation on
  the corresponding receiver or parameter. For an access effect explicitly
  named without a role list, all declared roles except `undefined` and
  `zombie` are admitted; an omitted effect admits no roles.

## Initialization and latest review status

- An explicit role transition on a declarative identifier is timed after the
  variable's introduction and before its semantic effects; the timing
  restriction does not apply to other explicit transitions. The user
  clarified that analysis can model introduction before the initial
  assignment even when the source spelling exposes no gap. Go lexical
  scope rules govern name lookup and do not prevent that analysis ordering.
- Without an immediate transition, the initial write to a reference-style
  pointer has role `undefined` and requires an access annotation permitting
  that write. The user explicitly permits granting `undefined` access.
- The reference-style access rule was revised to apply to every access,
  including initialization. This covers direct reads and writes and
  initialization of locals and globals, without depending on whether the
  enclosing Go syntax is an expression, statement, or declaration.
- The last review still noted that the reference-style declaration's
  freestanding placement and resolution of duplicate declarations for the
  same type were not explicit in the semantics file. The user described the
  declaration as freestanding in conversation. The independent dual-role
  propagation details remain deferred as noted above.
- Recent reviews were read-only; the user made the grammar and semantics
  edits. The existing `meta lint` implementation was not updated or
  revalidated for these later changes. Do not treat its earlier successful
  tests as validation of the current grammar.
