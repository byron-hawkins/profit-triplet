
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

For simplicity and precision, an induction goal is specified in the form of a statically defined golang
function, denoted S.G for induction schema S. It takes one or more program variables as arguments and
returns a `bool` with value `true` where it holds and `false` where it does not. A goal function (a) may
only call functions defined within compile scope and golang built-ins, (b) must deterministically produce
the same result given the same inputs (implying idempotence), and (c) must have no side effects.

An induction schema S is composed of four components IC (for "Induction Component(s)"), each attached to
one or more invariants expressed over a set of program variables S.VS at a code location. Loosely defined:
- base (S.IC.B): a set of base case invariants
  - goal S.G must hold at each S.IC.B
  - each b ∈ S.IC.B must establish an initial value for each `v ∈ S.VS`
  - each b ∈ S.IC.B must appear on exactly one source line b.SL
- transition group (S.IC.T[]): set of subscripted, arbitrarily ordered sets of transition events
  - elements are referenced by tag in S.IC.S (following)
  - each event represents a state change over program variables `V` and defines for each `v ∈ V` a set
    of constraints under which the new state remains valid for S.G at the expected S.IC.C
    - for a post-condition event, the invariant explicitly constrains each `v ∈ V`
    - for a state event, the update operation itself serves as an absolute constraint
  - for each T[] ∈ S.IC.T[], each T[i] must appear on exactly one source line T[i].SL
- step (S.IC.S): set of spans all evaluated (non-error) control flow paths that start at a specified
  hypothesis S.IC.H, pass through a structured progression of S.IC.T[] and reach a conclusion S.IC.C
  - begin (S.IC.S.begin): any initial transition T ∈ S.IC.T[]
  - end (S.IC.S.end): any final transition T ∈ S.IC.T[]
  - hypothesis (S.IC.H): set of source lines at which S.G must be proven to still hold after any
    reaching S.IC.B and S.IC.C; specifically because no `v ∈ S.VS` has changed since that event
    - each h ∈ S.IC.H must declare a pre-condition that simply invokes S.G(S.VS...)
    - each h ∈ S.IC.H must appear on exactly one source line h.SL
  - conclusion (S.IC.C): set of source lines at which S.G must be proven to again hold after any
    possible path through the transition structure of the containing S.IC.S
    - each c ∈ S.IC.C must declare a pre-condition that simply invokes S.G(S.VS...)
    - each c ∈ S.IC.C must appear on exactly one source line c.SL
- frame (S.IC.F): set of claims that S.G holds across control flow from some (S.IC.C) to some (S.IC.H)
Scope of S is comprised of two parts: a set of variables S.VS (for "Value Scope"), and a subset S.IF
of the program CFG (for "Induction Footprint"). For brevity of notation:
- S.G(S.VS...): function specifying the induction goal
  - ordering of S.VS is implicitly specified by example in the S.IC.H invariant
- S.IC.z.VS: the value scope of invariant S.IC.z
- S.IC.z.SL: the source code line top-annotated by S.IC.v
- S.IC.z.CF: the sequence of CFG nodes corresponding to S.IC.z.SL
  - S.IC.z.CE: first of S.IC.z.CF
  - invariant timing is independently defined by symbolic-semantics.md:<element-annotation>
- dom(E): the set of program CFG nodes D where, for any path from another node N to E:
  - either (a) D occurs on every path from N to E, or (b) N occurs on at least one path from D to E
  - every path from N to D (if any) must reach E before returning to either N or D
  - every path from D to N (if any) must reach E before returning to either N or D
  - extended notation: dom(S.IC.z) for some induction component resolves to dom(S.IC.z.CE)
Scope and validity of S depend on some global factors:
- S.VS is implicitly defined by the variables appearing in S.IC.H and S.IC.C invariants
- function S.G takes strictly the set S.VS as parameters, with order defined implicitly by example
- After any step from some S.IC.H H to some S.IC.C C, goal S.G must be established on the
  basis of transitions performed from H to C; i.e., it must be proven that S.G again holds at C
- S.IC.{B,H,T[],C} are correlated with elements of the <induction-scheme> by <induction-atom-tag>
  - a common <induction-goal-tag> identifies the <induction-scheme> pertaining to any S.IC.{B,H,T[],C}
  - only for S.IC.T[], that <induction-atom-tag> is qualified by an <index-literal> into S.IC.T[]
Semantics for this general induction schema S are incomplete, and will only be fully specified for a
simpler form of single-step induction having additional constraints.

## Single-step induction

An initial version of the induction scheme only allows a limited subset of the scheme sub-grammar:
- only one S.IC.B is allowed
  - S.IC.B.CE ∈ dom(S.IC.H)
  - S.IC.B.VS == S.VS: its invariant must establish an initial value for each induction scope variable
- only one S.IC.H is allowed
  - S.IC.H.CE ∈ dom(S.IC.S.begin)
  - S.IC.H.CE ∈ dom(S.IC.C)
- only one S.IC.S is allowed, and it must be composed of a single transition sequence S.IC.S.sequence
  - each member `v ∈ S.VS` may be addressed by at most one S.IC.T[i] ∈ S.IC.S
    - for S.IC.T[i] a post-condition, it must establish constraints C on S.IC.T[i].SL that limit possible
      new `v` values to a subset that remain valid for S.G at the expected S.IC.C
      - any variables `v'` appearing in S.TC.T[i].SL but not in C have no role in S.TC.T[i]
    - for S.IC.T[i] a state transition on abstract collection C, it implies `C ∈ S.VS`
    - where no S.IC.T.SL modifies some `v ∈ S.VS`, it must be shown at `S.IC.C` that:
      - no source line L outside of S.IC.S could have modified `v`
      - at S.IC.C the held value of `v` remains valid in S.G
    - where S.IC.T.SL modifies some `v ∈ S.VS`, it must be shown at `S.IC.C` that:
      - no source line L other than S.IC.T.SL could have modified `v`
      - at S.IC.C the new value of `v` is again valid in S.G
  - if any path from S.IC.H can reach either S.IC.C or itself without traversing S.IC.S.sequence in order,
    then the transition model is incompatible with the program, and the induction scheme is invalid
- only one S.IC.F is allowed
  - on every path from S.IC.S through S.IC.F back to S.IC.H, goal S.G must continuously hold; or more
    specifically, no modification of any `v ∈ S.VS` is permitted
  - control flow endpoints of S.IC.F are defined by the <induction-frame> (S.IC.C and S.IC.H)
- control flow enters calls to functions within compile scope, and recursion is not (yet) allowed
- global program entry point GE is unique and deterministic
  - GE ∈ dom(S.IC.B)
  - only one execution thread is permitted within the scope of induction
    - results are not guaranteed to hold where multiple threads may run concurrently
- error paths are excluded from induction and preclude its success; for all CFG nodes N reachable from GE:
  - if analysis can prove that an error arises at N, induction is refuted
  - if analysis cannot rule out an error condition at N, induction is at best undecided
- successful induction proves that S.G holds at S.IC.B and every reachable S.IC.H and S.IC.C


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

