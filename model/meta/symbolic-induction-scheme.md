(* symbol table:
   • using Є as ∈
 *)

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
- where violations to constraints on goal functions lead to failure or uncertainty in automated anlysis
  such as scheme validation and verification, raise analysis error
- where automated anlysis detects constraint violations, raise analysis error
  - detection tasks should be limited to cases requiring minimal effort that yield certain evidence

## Semantics and validation

Annotation structure can express a variety of simple induction forms, focusing on adaptable transition
models and potentially dependent combinations of base => hypothesis => conclusion relations. Although
not yet implemented, the general scheme can be validated and interpreted according to the semantics in
the next section. Following is a simplified version for initial implementation, which allows just one
base => hypothesis => conclusion relation in a single-step scheme.

Proof obligations are both explicitly defined and implicitly required by semantic specifications of
both the general and simplified schemes. Control flow constraints relating to scheme labels (taking
the form of annotations) are also necessary for a sound and complete proof. However, it should remain
possible to validate an induction scheme according to the semantics without discharging obligations or
related analytical dependencies. To distinguish these two levels of evaluation, any task intended to
be performed during final verification will be labelled here as "VT.<tag>" for "verification task". In
the subsequent Proof section, a list of VT tags will precede any additional requirements pertinent to
a sound and complete proof evaluation.

### General scheme

An induction schema S is composed of a goal S.G and four components S.C (for "Induction Component(s)"),
each attached to one or more invariants expressed over program state. Since invariants contribute facts
in the effort to substantiate S.G, a boolean expression of an invariant focuses mainly on program state
accessed by S.G. Specifically:
- goal parameters S.GP are declared by S.G and supplied by invocations occurring within S.C invariants
- goal scope S.GS spans program state that is (a) accessed by S.G, and (b) reachable through S.GP
  - for `x` not reachable from S.GP, where `y` is reachable from both: `y Є S.GS` but `x ∉ S.GS`
Components S.C can be loosely defined as:
- base (S.C.B): a set of base case invariants
  - [VT.base] goal S.G must hold at each S.C.B
  - [VT.base-vs] each b Є S.C.B must establish an initial value for each `e Є S.GS`
  - each b Є S.C.B must appear on exactly one source line b.SL
- transition group (S.C.T[]): set of subscripted, arbitrarily ordered sets of transition events
  - each such group declares a length for the array; references must specify a zero-based index
  - elements are referenced by tag in S.C.S (following)
  - each event represents a state change over program variables `V` and defines for each `v Є V` a set
    of constraints under which the new state remains valid for S.G at the expected S.C.S.C
    - for a post-condition event, the invariant explicitly constrains each `v Є V`
    - for a state event, the update operation itself serves as an absolute constraint
  - for each T[] Є S.C.T[], each T[i] must appear on exactly one source line T[i].SL
- step (S.C.S): set of spans all evaluated (non-error) control flow paths that start at a specified
  hypothesis S.C.S.H, pass through a structured progression of S.C.S.T[] and reach a conclusion S.C.S.C
  - begin (S.C.S.begin): any initial transition T Є S.C.S.T[]
  - end (S.C.S.end): any final transition T Є S.C.S.T[]
  - hypothesis (S.C.S.H): set of source lines introducing a proof obligation, that S.G still holds
    after any reaching S.C.B or S.C.S.C (because no `e Є S.GS` has changed since that event)
    - each h Є S.C.S.H must declare a pre-condition that simply invokes S.G(S.GP...)
    - each h Є S.C.S.H must appear on exactly one source line h.SL
  - conclusion (S.C.S.C): set of source lines introducing a proof obligation, that S.G again holds after
    any possible path through the transition structure of the containing S.C.S
    - each c Є S.C.S.C must declare a pre-condition that simply invokes S.G(S.GP...)
    - each c Є S.C.S.C must appear on exactly one source line c.SL
- frame (S.C.F): set of claims that S.G holds across control flow from some (S.C.S.C) to some (S.C.S.H)

Concrete definition of a scheme has two main parts: goal scope S.GS, a subset of program state, and a
control flow footprint S.GF containing any CFG subgraphs relevant to the goal. For brevity of notation:
- S.G(S.GP...): an ordinary, statically defined golang function specifying the induction goal
  - ordering of goal parameters S.GP is implicitly specified by example at invocation from invariants
- S.C.z.SL: the source code line top-annotated by S.C.v
- S.C.z.CF: the sequence of CFG nodes corresponding to S.C.z.SL
  - S.C.z.CE: first of S.C.z.CF
  - invariant timing is independently defined by symbolic-semantics.md:<element-annotation>
- dom(E): the set of program CFG nodes D where, for any path from another node N to E:
  - either (a) D occurs on every path from N to E, or (b) N occurs on at least one path from D to E
  - every path from N to D (if any) must reach E before returning to either N or D
  - every path from D to N (if any) must reach E before returning to either N or D
  - extended notation: dom(S.C.z) for some induction component resolves to dom(S.C.z.CE)
Scope and validity of S depend on some global factors:
- A step from an S.C.S.H H to an S.C.S.C C introduces a proof obligation, that goal S.G be established
  on the basis of transitions from H to C (i.e., that S.G again holds at C)
- S.C.{B,T[],S.{H,T,C}} correlate to elements of the <induction-scheme> by <induction-atom-tag>
  - a common <induction-goal-tag> identifies the <induction-scheme> pertaining to any S.C.{B,H,T[],C}
  - for S.C.S.T[] the <induction-atom-tag> is qualified by an <index-literal> into S.C.T[]
    - analysis error is raised for an <index-literal> beyond the declared transition group length
  - [VT.alias] where an invariant of some induction element `ie1` refers to pointer `ie1.p` and a
    verification task `vt` relates `ie1` to some `ie2` referring to pointer `ie2.p`, discharging `vt`
    may require a dataflow analysis over paths from `ie1` to `ie2` to determine:
    - whether the type of `ie1.p` can potentially be converted to `ie2.p`, and if so
    - whether `ie1.p` may alias `ie2.p`, must alias `ie2.p`, or cannot alias `ie2.p`
    Limitations:
    - sub-object aliasing across induction elements is not (yet) supported in this simplified model
    - induction fails where such dataflow analysis yields insufficient results to discharge `vt`.
      - if possible, VT.alias should leverage role invariants (as defined in role and access annotations)
  - each element S.C.{B,T[],S.{H,C}} appearing in a goal annotation, including all transitions in each
    S.C.T[], must be referenced exactly once from an <element-annotation> (as an invariant or a state)
    - any ambiguity in binding of S.C members yields analysis error
  - for an <induction-atom> or <state-transition> having goal tag G and atom tag A:
    - if no <goal-annotation> with tag G is found, raise analysis error
    - if <goal-annotation> with tag G declares no atom with tag A, raise analysis error
Semantics for this general induction schema S are incomplete, and will only be fully specified for a
simpler form of single-step induction having additional constraints.

### Single-step scheme

An initial version of the induction scheme only allows a limited subset of the scheme sub-grammar:
- S.C.B is a singleton set
  - [VT.base-pin] S.C.B.CE Є dom(S.C.S.H)
  - [VT.base-zero] an initial value must be established for each elements of goal scope `e Є S.GS`
    - excludes any `v.e Є S.GS` where no instances of `v` exist in the base state
- S.C.S is a singleton set
  - its sole member must be composed of a single transition graph S.C.S.graph
    - correspondence with program control flow is required (see usbsection "Transition graph")
  - [VT.transit] for S.C.S.T[i] a post-condition, it must establish constraints S.C.S.T[i].C on its .SL
    that limit changes in S.GS to a value subset that remain valid for S.G at the expected S.C.S.C
    - any variables `v'` appearing in S.TC.T[i].SL but not in C have no role in S.TC.T[i]
  - for S.C.S.T[i] a state transition, its operation implies its constraint S.C.S.T[i].C
  - [VT.tight] in an S.C.S pass, where set C_GS identifies all changes to S.GS occurring from S.C.S.H to
    S.C.S.C, a conjunction of constraints S.C.S.T[*].C should prohibit any C Є C_GS not valid for S.G
    - it is allowed for change C to contradict S.G during S.C.S, but C must conform at S.C.S.C
  - [VT.held-goal-state] where no S.C.S.T.SL modifies some `e Є S.GS`, it must be shown at `S.C.S.C` that:
    - no source line L along any path S.C.S.H => S.C.S.C could have modified `e`
    - at S.C.S.C the held value of `e` remains valid in S.G (conforming also to VT.tight)
  - [VT.state-cover] for CFG nodes c along any path from S.C.H to S.C.C that modify some `e Є S.GS`,
    either (a) `c Є S.C.S.T[i].SL` (for some `i < len(S.C.S.T)`), or (b) for some attached subgoal SG for
    which S meets conditions of SG.C.S.B, `c Є SG.C.S.T[i].SL` (for some `i < len(SG.C.S.T)`)
  - [VT.flow-cover] if any path from S.C.S.H can reach either S.C.S.C or itself without valid traversal
    of S.C.S.graph, then the induction fails with a scheme integrity error
- S.C.S.H is a singleton set
  - [VT.h-pin] S.C.S.H.CE Є dom(S.C.S.begin) and S.C.S.H.CE Є dom(S.C.S.C)
- S.C.S.C is a singleton set
- S.C.F is a singleton set
  - [VT.frame] on every path from S.C.S.C through S.C.F back to S.C.S.H, goal S.G must continuously hold;
    or more specifically, no modification of any `e Є S.GS` is permitted
  - control flow endpoints of S.C.F are defined by the <induction-frame> (S.C.S.C and S.C.S.H)
- control flow enters calls to functions within compile scope
  - recursion is not (yet) supported; raise analysis error at any point where it is discovered
    - proactive detection is optional, should be limited in effort, and must ignore cases of uncertainty
  - a summary model SM substitutes an external function EF; analysis should include SM and exclude EF
- global program entry point GE is unique and deterministic
  - [VT.main-pin] GE Є dom(S.C.B)
  - only one execution thread is permitted within the scope of induction
    - results are not guaranteed to hold where multiple threads may run concurrently
- [VT.abort] error paths are excluded from induction and preclude its success
  - for all CFG nodes N reachable from GE:
    - if analysis can prove that an error arises at N, induction is refuted
    - if analysis cannot rule out an error condition at N, induction is at best undecided
  - a summary model may not always replicate error or panic behavior of the replaced external function
- [VT.goal] successful induction proves that S.G holds at S.C.B and every reachable S.C.S.H and S.C.S.C

### Transition graph

TODO: correspondence with program control flow
- make api somewhere

### Subgoal scheme


## Proof

TODO:
- proof obligations defined by the scheme
- implicit proof obligations:
  - non-interference along paths connecting:
    - declared state transitions
    - defined proof obligations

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

