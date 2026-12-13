



### <go> Block of free-form golang code

**Grammar Locator:**

free-form inline golang, non-empty, excluding newline and "*/", where:
- model projection form `.{model}` selects the summary model as follows:
  - resolve the receiver of `.{model}` to variable V,
  - obtain the <data-model-name> from the <abstract-model> appearing on the declaration of V
    - V may be a struct field or a local variable
    - analysis fails if no such <abstract-model> can be found
  - resolve the <data-model-name> to the <summary-annotation> with matching "data-model" label
    - that <summary-annotation> must uniquely appear on a golang type declaration within scope)

### <go-type> A golang type reference

**Grammar Locator:**

any valid single-line golang reference to an existing type, (i.e., defined elsewhere)

### <go-interface> A golang interface

**Grammar Locator:**

name of any golang interface in scope

### <go-expression> A golang expression

**Grammar Locator:**

a valid golang expression with the following limitations:
- identifiers must occur in the scope of the invocation
- no side effects or variable assignments are allowed
  - all function calls of any kind, along with panic, are prohibited
  - conversions of the form `T(x)` are prohibited to avoid ambiguity
- every dot-dereferenced pointer must be proven non-nil,
  otherwise analysis stops with an "unknown value flow" error
- summary selector form `.{model}` is prohibited
- every subscripted variable must be resolved to the same kind of collection
  on all value flow paths, limited to base kinds { array, slice, map }, where:
  - array size and slice length may differ per value flow path
  - array/slice subscript(s) must resolve within bounds per path
  - missing map values resolve to the map value type's zero value
  - any resolution failure results in "unknown value flow"

### <go-variable> A golang variable declaration

**Grammar Locator:**

a golang instance selector within the annotated statement that represents (1) a variable
declaration, (2) a golang identifier, (3) a golang selector chained from an identifier
exclusively with `.`, or in any function declaration (4) a parameter declaration, or in
a member function declaration (5) the receiver

### <go-line-variable> A golang variable declaration (right-annotated)

**Grammar Locator:**

a golang identifier within the right-annotated source code line representing
either a local variable declaration or a struct field declaration, where:
- semantics apply throughout the scope of the declared variable
  - in a loop head or body, semantics apply to each iteration separately
- any appearance of this token on a multi-scope line causes analysis failure

### <function-signature> A golang function signature

**Grammar Locator:**

a non-trivial golang function signature

### <summary-invocation> Abstract model invocation

**Grammar Locator:**

simple invocation of a package level function F, where:
- F must have a <summary-annotation> labeled "constructor"
- arguments to F are valid golang expressions to be resolved in scope

### <element-id> Element identifier

**Grammar Locator:**

an arbitrarily chosen name, referring to the <source-line> of the enclosing <element-annotation>

### <induction-goal-tag> Induction goal

**Grammar Locator:**

alpha-numeric identifier

