
# Symbolic induction scheme

A <goal-annotation> optionally outlines an induction scheme, which is assumed to take the form of
single-step induction as defined in BNF using the <induction-scheme>.template. Other induction forms,
and possibly other proof forms, may be supported later, but probably would require syntax extensions.

## Outline

Induction establishes a statically provable invariant corresponding to a set of logical relationships
between program elements. In a <goal-annotation>, the top-annotated function summarizes those logical
relationships in a concise form that assumes facts independently of the program, instead of performing
induction analysis over those program elements to prove each fact holds. By adding an induction scheme
to the annotation, an automated tool can first validate that the scheme is sound and can represent the
goal, then prove or refute the claim by attempting to perform the prescribed induction (indecision is
considered a failed attempt, despite lack of a refutation).

An induction schema S is composed of four components IC (for "Induction Component(s)"), each attached to
one or more invariants expressed over a set of program variables at a code location. Loosely defined:
- base (S.IC.B): a set of base case invariants
- hypothesis (S.IC.H): a set of hypothesis invariants
- step (S.IC.S): a structured collection of variable transitions
- frame (S.IC.F): a control flow span over which (S.IC.S) are claimed to hold until some (S.TC.H)
Scope of S is comprised of two parts: a set of variables S.VS (for "Value Scope"), and a subset S.IF
of the program CFG (for "Induction Footprint"). For brevity of notation:
- S.G(S.VS...) is the function specifying the induction goal
- S.IC.z.VS indicates the value scope of invariant S.IC.z
- S.IC.z.CF indicates the set of CFG nodes corresponding to the source line top-annotated by S.IC.v
Scope and validity of S depend on some global factors:
- S.VS is implicitly defined by the variables appearing in S.invariants
- function S.goal takes strictly the set S.VS as parameters
- To be valid, each component S.IC must at least specify some invariant on each member of S.VS
- At any evaluation of an S.IC.S, the goal of S must hold under values of S.VS at that S.IC.S
Semantics for this general induction schema S are incomplete, and will only be fully specified for a
simpler form of single-step induction having additional constraints.

## Single-step induction

An initial version of the induction scheme only allows a limited subset of the scheme sub-grammar:
- only one S.IC.B is allowed
  - S.IC.B.CF must dominate S.IC.H
  - S.IC.B.VS == S.VS: its invariant must establish an initial value for each induction scope variable
- only one S.IC.H is allowed
  - S.IC.H.CF must dominate S.IC.S
- only one S.IC.S is allowed, and it must be composed of a single transition sequence
  - each member of S.VS must be addressed by the invariant of exactly one S.IC.T ∈ S.IC.S
- only one S.IC.F is allowed
  - on every path from S.IC.S through S.IC.F back to S.IC.H, invariant S.IC.S must hold at S.IC.H
- successful induction proves that S.G holds at S.IC.B and every reachable S.IC.H and S.IC.S


----

Notes, not for specification or evaluation purposes:

[Copilot] For `symbolic-induction-scheme.md`:

1. Scheme scope, induction domain, and relationship to the goal.
2. Component names, references, indices, and annotation bindings.
3. Base cases and their establishment.
4. Transition groups and their association with program effects.
5. `sequence`, `cases`, and `all` composition.
6. Step hypotheses, conclusions, and assumption scope.
7. Frames and preservation across transitions.
8. Program-path coverage and applicability at goal sites.
9. Discovery and use of other analysis results as evidence.
10. Scheme validity, proof outcomes, and failure conditions.

----

The single-step restriction gives the draft a useful starting point. Main areas to clarify:

- **Proof obligations:** Requiring the goal at each step as a validity condition could be circular unless it is
                         explicitly something to prove, not assume (`draft:33`).
- **Step and frame:** A step is defined as transitions, but later described as an invariant that “holds.” Clarify what
                      proposition the frame preserves (`draft:48`).
- **Control flow:** Define dominance for sets of CFG nodes and cover paths that return to the hypothesis without
                    passing through the stated step and frame (`draft:41`).
- **Value scope:** Define how variables map to ordered goal parameters, and how unchanged variables satisfy the
                   exactly-one-transition rule (`draft:30`).
- **Bindings:** Specify how grammar tags and transition indices connect the single base, hypothesis, step, and frame
                to their annotations.

Also normalize notation such as `S.G`/`S.goal` and `S.TC.H`/`S.IC.H`.
