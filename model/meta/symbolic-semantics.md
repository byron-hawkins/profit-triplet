
### <variable-qualification>.Variable qualifiers

#### "singular" Immutable variable

**Semantics**

NYI

#### "immutable" Immutable variable

**Semantics**

immutable applies:
- throughout declaration span
- only to operations on the named variable
  - ignore operations on aliases
  - ignore assignment to other variables
- at transfer to callee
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
