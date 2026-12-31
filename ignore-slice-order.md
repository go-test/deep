# IgnoreSliceOrder: How Unordered Slices Are Compared for Deep Equality

By default `deep` compares slices in order, which is easy: `a[n] == b[n]`.
And it recurses into non-scalar slice values, such as `[]map[string]int`.

Comparing slices unordered requires a different--and more complex--approach.
Consider a pathological case:

```
a = []any{1,       "a", []int{1}, C{},      func2(), X{}    }
b = []any{func2(), "a", 1,        []int{1}, C{},     func3()}
```

Type `C` is a comparable struct; type `X` is not comparable.
(Types/structs may or may not be comparable depending on the fields; this is just an example.)

Before `deep` v1.3, unordered slices were compared using a hash map (pseudo code):

```
for _, val := range a { aMap[val] += 1 }
for _, val := range b { bMap[val] += 1 }
```

Equal values would hash to the same key and therefore have equal counts in `aMap` and `bMap`.
Any keys with unequal counts were different values in the respective slices.
But there were two problems.

First, [map keys must be comparable](https://go.dev/ref/spec#Map_types) and not all values are.
The compiler doesn't catch this because the maps are `map[any]int`, and `any` is a valid key type:

> If the key type is an interface type, these comparison operators must be defined for the dynamic key values; failure will cause a run-time panic.

So a slice value that is a function, map, or slice (or a struct that has one) caused a panic.

Second, map keys are compared by `==`, which is not deep equality.
For example, `&P{1} == &P{1}` is false because the pointers are different, but they're equal in `deep`.
So even when values were comparable, `deep` could report a diff for equal values.
This is why the fix is not only for values like maps and slices: _any_ non-scalar value might be deeply equal to another without being `==`.
Scalars without methods are the exception (a method could be `Equal`, which `deep` calls): `==` establishes equality because there's nothing else to compare (they're not complex values).
Floats are not treated as scalars because `deep` compares them with configurable precision.

`deep` v1.3 fixes unordered slice comparison with a four-step process:

1. Join the slices and dedupe values that can be map keys
2. Count values, using a map to find the ones already seen (similar to v1.2)
3. Do a pairwise comparison of the remaining non-scalar values
4. Report leftover `b` values with unequal counts as diffs

A value can be a map key if it's comparable and not from an unexported field.
Values that can't be map keys are not deduped: each occurrence is a separate entry in `values`.
Steps 1 and 2 happen together and for the pathological case above produce:

```
values = {    //  n    aCnt bCnt bValues[n]
    1,        //  0    1    1            │
    "a",      //  1    1    1            │
    []int{1}, //  2    1    0            │
    C{},      //  3    1    1            │
    func2(),  //  4    1    0            │
    X{},      //  5    1    0            │
    func2(),  //  6    0    1    yes     0
    []int{1}, //  7    0    1    yes     1
    func3(),  //  8    0    1    yes     2
}
```

After step 2, `bValues` is a new list of the non-scalar values that `b` has more of (`aCnt < bCnt`).
Scalars are not in `bValues` because the map already compared them, so unequal counts are reported as diffs right away.
`C{}` is not in `bValues` because the map already matched it.
`bValues` may or may not have an equal value in `a`; only a deep equality check in step 3 can tell.

Step 3 is two loops: outer loop over all `values` and inner loop over `bValues`.
To avoid a full Cartesian product, the loops skip:
- Scalars (handled by map)
- `aCnt == bCnt` (already matched by the map or by a previous pairwise comparison)
- `aCnt < bCnt` in the outer loop (`b` has more of the value, so it's in `bValues` and compared by the inner loop)

What's left are pairwise comparisons like `values[2]` to `bValues[1]`: the two instances of `[]int{1}` are deeply compared and found equal.
The equal values have two different entries, `v` (outer loop) and `bv` (inner loop), so each is also counted as an occurrence of the other:
`v` was found in `b`, and `bv` was found in `a`:

```go
aLeft := v.aCount - v.bCount
bLeft := bv.bCount - bv.aCount
n := min(aLeft, bLeft)
v.bCount += n
bv.aCount += n
```

Here's the explanation for `aLeft`.
Take `values[2]` as `v`, which represents the `a` slice.
Before step 3, the value `[]int{1}` was observed once in `a`: 1, 0 (aCnt,bCnt).
To be equal (i.e not be reported as a diff), that value needs to match 1 in `b`, which is `aLeft`: 1 - 0 = 1.
This is looking at the problem from the `a` side: `a` values finding an equal number of matches in `b`.
The same reasoning applies to `bLeft` and `bv` from the other side: `b` values finding an equal number of matching values in `a`.
In this simple example, both sides need to find 1 matching value, and they do.

The `min()` function prevents matching more values than the other side has, which another example shows:

```
p := &P{1}
a := []*P{p, p, p}   // v:  3,0
b := []*P{&P{1}}     // bv: 0,1
```

All values are deeply equal.
Problem is that from the `a` side it wants to match 3-0=3 values but, figuratively speaking, the `b` side can only provide 1 value.
`n = min(3,1) = 1` so when a match is found in step 3, `v.bCount += n` makes `a` match only 1 value on the `b` side, which is correct: the remaining 2 instances of `p` on the `a` side are diffs (they're not on the `b` side).
The diff is reported as `3 != 1`.
Without `min()`, the counts would be wrong.

The subtractions are needed because counts are totals, and some might already be matched.
In the examples so far nothing was, so the subtractions did nothing (`- 0`).
This example shows why they matter:

```
p, q, r := &P{1}, &P{1}, &P{1}
a := []*P{p, p, q} // p: 2,1  q: 1,0
b := []*P{p, r, r} // r: 0,2
```

The slices are deeply equal: 3 pointers to equal values in each.
The map already matched one `p` because the same pointer is in both slices, so `p` needs only one more match: `aLeft` = 2-1 = 1.
It matches one `r` (`n = min(1,2) = 1`), which leaves the other `r` for `q`.
Without the subtractions, `n = min(2,2) = 2`: `p` takes both `r`, `q` is left with no match, and a diff is reported for equal slices.

Diffs are reported as soon as they're known, which is when the counts are unequal and can't change:
- Scalars, after step 2
- `a` values (`aCnt > bCnt`), in step 3 after being compared to all `bValues`
- `bValues`, in step 4 because any `a` value might match, so all must be compared first

So diffs are not in slice order: scalars are first, then other values that `a` has more of, then other values that `b` has more of.
If max diffs is reached, everything stops immediately, which matters because pairwise comparison is slow.

For the pathological case there are two: `X{}` (`1 != 0`) and `func3()` (`0 != 1`).
`X{}` is only in `a`.
Functions are all equal by default, so `func2()` in `a` matches the first function in `b`, and the diff is that `b` has one more function than `a`.
(With `CompareFunctions`, only nil functions are equal, like `reflect.DeepEqual`, so all three functions would be diffs.)
