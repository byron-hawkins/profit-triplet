
### <variable-qualification>.Variable qualifiers

#### "singular" Immutable variable

**Semantics**

NYI

#### "immutable" Immutable variable

**Semantics**

- pointers only:
  - sticky on variable assignment
  - to direct field assignment on the pointed object
  - permit mutation through fields (i.e., on field-pointed objects)
- values only:
   - sticky on address taken
   - assignment prohibited

### <abstract-interface>

**Semantics**

NYI

### <role-declaration-list> Role declaration

**Semantics**

A comma-separated list of role names associated with the annotated golang type. Each pointer of the
annotated type bears exactly one role at any given code location. Ambiguity in role, for example at a
control flow junction where role changed on a proper subset of multiple incoming paths, result in
analysis failure. Tacetly included in every role declaration are the following two built-in roles:
- undefined (default, prior to any explicit role transition)
- zombie (terminal role, permitting no further role transitions)

### <access-constraint-list> Access constraints

**Semantics**

A comma-separated list of role names indicating eligibility of the annotated field `F` for a subset of
possible semantic effects. In any expression where `F` is accessed:
1. take role `R` from the pointer through which `F` is accessed
2. identify effect type(s) `E` on `F` as either "read", "write" or both (according to golang semantics)
3. if for any member of `E`, its constraint list on `F` does not contain `R`, raise analysis error
Additional interpretation points:
- where a particular annotation names an effect type but specifies no list of roles, it tacitly includes
  all declared roles, excluding the two built-in roles "undefined" and "zombie".
- where an effect type is elided, it implicitly admits no roles

### <role-transition> Role transition

**Semantics**

Explicitly changes the <role-name> associated with the named pointer variable (call it the role-assigned
variable RAV). Role assignment is temporally designated to occur after the RAV has entered scope, but
before the RAV has become the source or destination of any semantic effect. Implicit role changes occur
at dataflow transition points involving the RAV:
- at a call to a function defined within compilation scope, its annotation must explicitly specify a
  role for the parameter corresponding to the RAV, and that role must match the RAV at the call site
- at an assignment where an RAV is the destination:
  - if the source operand is an address-taken expression on a non-pointer variable, role is sticky
  - for a pointer source operand, its role must already match the RAV
- at an assignment where an RAV is the source:
  - if the destination is a freshly declared pointer (by default having role "undefined"), role is sticky
  - a pointer destination having a role must already match the RAV
- a pointer declared in a loop ar in its head is evaluated per iteration, as if the loop were unrolled
Additional cases:
- taking the address of a role-assigned pointer variable/field raises analysis error
- any kind of access through a pointer-typed field of an RAV implies a "read" access check on the RAV
