# go-test/deep Changelog

## v1.2.0 released 2026-12-14

v1.2.0 is v1.1.3 plus a new `Differ` type. It is fully backward-compatible with v1.1.

* Added `Differ` based on work by @acorello (PR #68), which is now the recommended way to use the package:
  * `NewDiffer(opts...)` sets options per `Differ` (`WithMaxDiff`, `WithFloatPrecision`, `WithNilSlicesAreEmpty`, etc.) instead of through package variables so differs with different settings can run in parallel
  * `Differ.Equal` and `Differ.Equalf` compare values; with default options, `Differ.Equal` behaves like package function `Equal`
  * Added inline testing: `deep.Testing(t)` or `WithInlineTesting` makes `Equal`/`Equalf` report diffs at the caller's line through `t.Errorf` (or `t.Fatalf`), replacing `if diff := deep.Equal(a, b); diff != nil { t.Error(diff) }`
  * `Equalf` formats the test failure message, using `DiffPlaceholder` (`{diff}`) for where the diff goes and `InlineTesting.DiffFormatter` for how it looks
* Changed default branch from `master` to `main`

---

## v1.1.3 released 2026-12-14

* Fixed issue #47: Handle cycles in pointer-linked structures (PR #75) (@jihtsan)
* Fixed issue #48: Validate `Equal` method return signatures and compare signed zeros (PR #73) (@jihtsan)
* Fixed uintptr values compared as signed integers (PR #74) (@yuefdev)
* Added comparison of complex64 and complex128 values (PR #76) (@youdie006)
* Fixed `MaxDiff` not respected when using `FLAG_IGNORE_SLICE_ORDER` (PR #77) (@fly1d)
* Fixed signed-zero equality in complex comparisons (PR #81) (@fbirds5230)
* Fixed cyclic map and slice comparisons (PR #82) (@wissaaamm)
* Changed diff to show the dynamic type when comparing a typed nil with nil (PR #83) (@NieZhuZhu)
* Fixed calling `Error()` on typed nil errors held in interface fields (PR #84) (@ofri-peretz)

## v1.1.2 released 2026-10-13

* Fixed issue #32: Equal not called outside struct field (PR #72) (@guocn)
* Updated test matrix to go1.24–go1.27 inclusive

## v1.1.1 released 2024-06-23

* Added `NilPointersAreZero` option: causes a nil pointer to be equal to a zero value (PR #61) (@seveas)
* Updated test matrix to go1.22, go1.21, and go1.20

## v1.1.0 released 2022-12-09

* Add optional flags: `Equal(a, b, flags..)` and `FLAG_IGNORE_SLICE_ORDER` (issue #28, PR #56) (@alenkacz)

---

## v1.0.9 released 2022-12-09

* Fixed issue #45: Panic when comparing errors in unexported fields (PR #54) (@seveas)
* Fixed issue #46: Functions are handled differently from reflect.DeepEqual (PR #55) (@countcb)
* Updated test matrix to go1.17, go1.18, and go1.19 and moved testing to GitHub Actions

## v1.0.8 released 2021-10-13

* Updated test matrix to go1.15, go1.16, and go1.17
* Added SECURITY.md and GitHub code analysis

## v1.0.7 released 2020-07-11

* Fixed issue #39: Confusing diff when comparing distinct types with the same name (PR #44)

## v1.0.6 released 2020-04-21

* Added `NilMapsAreEmpty` variable which causes a nil map to equal an empty map (PR #43) (@yalegko)

## v1.0.5 released 2020-01-16

* Added `NilSlicesAreEmpty` variable which causes a nil slice to be equal to an empty slice (PR #27) (@Anaminus)

## v1.0.4 released 2019-09-15

* Added \`deep:"-"\` structure field tag to ignore field (PR #38) (@flga)

## v1.0.3 released 2019-08-18

* Fixed issue #31: panic on typed primitives that implement error interface

## v1.0.2 released 2019-07-14

* Enabled Go module (@radeksimko)
* Changed supported and tested Go versions: 1.10, 1.11, and 1.12 (dropped 1.9)
* Changed Error equality: additional struct fields are compared too (PR #29) (@andrewmostello)
* Fixed typos and ineffassign issues (PR #25) (@tariq1890)
* Fixed diff order for nil comparison (PR #16) (@gmarik)
* Fixed slice equality when slices are extracted from the same array (PR #11) (@risteli)
* Fixed test spelling and messages (PR #19) (@sofuture)
* Fixed issue #15: panic on comparing struct with anonymous time.Time
* Fixed issue #18: Panic when comparing structs with time.Time value and CompareUnexportedFields is true
* Fixed issue #21: Set default MaxDepth = 0 (disabled) (PR #23)

## v1.0.1 released 2018-01-28

* Fixed issue #12: Arrays are not properly compared (@samlitowitz)

## v1.0.0 released 2017-10-27

* First release
