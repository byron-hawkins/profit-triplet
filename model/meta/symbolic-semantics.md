
### <abstract-model>

**Semantics**

Associates <data-model-name> with the specified identifier occurring in the right-annotated line, where:
- <go-line-variable> indicates which identifier among multiple occurring in the line
- absence of <go-line-variable> implies the sole declarative identifier occurring in the line
  - raise analysis error if multiple identifiers occur in the line

### <role-declaration-list> Role declaration

**Semantics**

A comma-separated list of role names associated with the top-annotated golang type. Each pointer of
the annotated type bears exactly one role at any given code location. Ambiguity in role, for example
at a control flow junction where role changed on a proper subset of multiple incoming paths, result
in analysis failure. Tacetly included in every role declaration are the following two built-in roles:
- undefined (the default role, applicable prior to any implicit or explicit role assignment)
- zombie (terminal role, permitting no further role transitions)

### <access-annotation>

**Semantics**

Associates access constraints (see semantics below) with all variable introductions VI occurring
in the right-annotated line, provided they are of the same type (or raise analysis error), where
VI exclusively consists of struct fields, local variables and global variables.

### <access-constraint-list> Access constraints

**Semantics**

A comma-separated list of role names indicating eligibility of the right-annotated VI for a subset of
possible semantic effects. In any expression where VI is accessed through a pointer:
1. take role `R` from the pointer through which VI is accessed
2. identify effect type(s) `E` on VI as either "read", "write" or both (according to golang semantics)
3. if for any member of `E`, its constraint list on VI does not contain `R`, raise analysis error
Additional interpretation points:
- where VI is accessed through an instance variable (i.e., not a pointer), no role association occurs
- where a particular annotation names an effect type but specifies no list of roles, it tacitly includes
  all declared roles, excluding the two built-in roles "undefined" and "zombie".
- where an effect type is elided, it implicitly admits no roles

### <role-transition> Role transition

**Semantics**

Immediate application on the annotated <go-variable> (call it the RAV) explicitly changes the <role-name>
associated with RAV; assignment is temporally designated to occur after the RAV has entered scope, but
before the RAV has become the source or destination of any semantic effect. Following its immediate
application, role propagation occurs tacitly at dataflow transition points involving the RAV:
- at a call to a function defined within compilation scope, its annotation must explicitly specify a
  role for the parameter corresponding to the RAV, and that role must match the RAV at the call site
- at an assignment where an RAV is the destination:
  - if the source operand is an address-taken expression on a non-pointer variable, role is sticky
  - for a pointer source operand, its role must already match the RAV
- at an assignment where an RAV is the source:
  - if the destination is a freshly declared pointer (by default having role "undefined"), role is sticky
  - a pointer destination having a role must already match the RAV
- a pointer declared in a loop ar in its head is evaluated per iteration, as if the loop were unrolled
Once a role has transitioned to a variable having a distinct identifier, no further correlation between
the two is performed implicitly (only as subsequent dataflow directly requires it).  Additional cases:
- taking the address of a role-assigned pointer variable/field raises analysis error
- any kind of access through a pointer-typed field of an RAV implies a "read" access check on the RAV
