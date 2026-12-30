# Collaboration refresh

## Procedure

1. Read this file at session startup and after context compaction or an
   interruption. Note the time and reset the tool-call count.
2. During active work, reread it before the next tool call or response once
   five tool calls have occurred or ten minutes have elapsed, whichever
   comes first. Count individual calls in a parallel batch. Reset the count
   and time after each reread. If uncertain when the last refresh occurred,
   reread now.
3. There is no background timer. Check elapsed time at the next opportunity
   while working, including when resuming after an idle period.
4. Record session-wide decisions and corrections as they arise; revise or
   remove entries when superseded. Do not treat task-specific details as
   lasting instructions.
5. When the user repeats a point, determine whether it was missing or missed:
   add or clarify the entry if missing; shorten the interval if an existing
   entry was missed. Revisit the interval based on observed performance.

## Current collaboration points

- When the user writes in German, occasionally suggest concise corrections for
  errors that hinder understanding or for unusual phrasing.
- Work estimates are for the assistant doing the requested work, not a human
  developer or another agent. Calibrate them against observed assistant work
  where available.
- For a new feature, first identify bounded implementation task sets and
  their dependencies. Start with the smallest set that is fully specified,
  especially operations or abstractions already defined by the semantics.
  Prefer implementing those directly over a general mechanism that requires
  open-ended analysis or case matching; expand only when a concrete
  requirement needs it. When beginning code-structure design for a feature,
  revisit and apply this principle explicitly.
- Treat data models as trusted contracts; do not check their behavior against
  the modeled implementation. Follow the global constraints in
  [symbolic-semantics.md](./symbolic-semantics.md).
- When the user asks to check the annotation “trio,” it means exactly
  [symbolic-abstraction.bnf](./symbolic-abstraction.bnf),
  [symbolic-semantics.md](./symbolic-semantics.md), and
  [symbolic-kinds.md](./symbolic-kinds.md). Keep that review limited to those
  three files; checking
  [induction-proof-strategy.md](./induction-proof-strategy.md) or
  [symbolic-abstraction-rules.md](./symbolic-abstraction-rules.md) is out of
  scope unless the user separately requests it.
- Do not reject a model for a potential problem before analysis encounters a
  blocking case. Implementation limitations such as path stability and
  untracked values are `NYI (OFAM)`, not semantic restrictions.
- Analyze only concrete uses encountered in the selected source. Do not add
  speculative compatibility checks for bindings or hypothetical uses. For a
  concrete construction covered by a model constructor binding, emit a
  compile-only invocation of the bound model constructor at that site and
  let the Go compiler check it; do not execute it or inspect model behavior.
