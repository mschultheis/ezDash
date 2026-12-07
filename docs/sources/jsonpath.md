# JSON path language

The `http` source (and anything else that reads JSON) selects values with a small path language. An expression yields zero or more matches; each match has a value and a set of labels.

## Selecting

| Syntax | Meaning |
| --- | --- |
| `$` | the document root (every expression starts here) |
| `.name`, `["name"]` | object field (`name` may contain letters, digits, `_`, `-`; use the bracket form for anything else) |
| `[n]` | array element; negative `n` counts from the end (`[-1]` is the last) |
| `[*]`, `.*` | wildcard: every array element or every object value (object keys in ascending order) |
| `[?(@.a.b OP literal)]` | filter: keep array elements (or object values) where the relative path `@.a.b` compares true |

Filter operators are `==  !=  <  <=  >  >=`. Literals are `"text"`, numbers, `true`, `false` and `null`. Comparisons are strictly typed: a numeric string such as `"3"` does not equal the number `3`. Strings compare exactly (`<`, `>` order them lexically); booleans and `null` only support `==` and `!=`. A missing field never matches. `@` alone refers to the element itself.

A path that does not exist simply yields no matches. Expressions are limited to 512 characters and results to 10000 matches (otherwise evaluation fails with `too many matches`).

## Labels

- `[*]` / `.*` on an array sets label `index` (`"0"`, `"1"`, ...); on an object it sets label `key`. With several wildcards the last one wins.
- Append ` by @.rel.path` to name matches instead: the path is evaluated relative to the element of the **last** wildcard or filter and the result (string, number or boolean) becomes label `name`. If the path is missing, no `name` label is set. `by` needs a wildcard or filter in the expression.

## Aggregates

End the expression with `| count`, `| sum`, `| avg`, `| min` or `| max` to reduce all matches to exactly one match without labels. `count` counts every match; the others use only numeric values (numbers and numeric strings) and give `null` if there are none. `by` and an aggregate cannot be combined.

## Examples

Document:

```json
{"cpu":12.5,"ver":"1.2",
 "items":[{"name":"a","sync":"Synced","cpu":"3"},{"name":"b","sync":"OutOfSync","cpu":5}],
 "disks":{"sda":{"used":7},"sdb":{"used":9}}}
```

| Expression | Matches (value, labels) |
| --- | --- |
| `$.cpu` | `12.5` |
| `$["ver"]` | `"1.2"` |
| `$.items[-1].name` | `"b"` |
| `$.items[*].cpu` | `"3"` (index=0), `5` (index=1) |
| `$.items[*].cpu by @.name` | `"3"` (name=a), `5` (name=b) |
| `$.disks.*.used` | `7` (key=sda), `9` (key=sdb) |
| `$.items[?(@.sync == "Synced")] \| count` | `1` |
| `$.items[*].cpu \| sum` | `8` |
| `$.missing` | no matches |
