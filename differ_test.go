package deep_test

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/go-test/deep"
)

func TestDiffer(t *testing.T) {
	d := deep.NewDiffer()

	diff1 := d.Equal("foo", "bar")
	if diff1 == nil {
		t.Error("no diff")
	}

	// diff1 and diff3 are NOT equal
	diff3 := d.Equal("a", "b")
	if diff3 == nil {
		t.Error("should not be equal")
	}
}

func TestDiffer_UnorderedMaxDiff(t *testing.T) {
	a := []int{1, 2, 3, 4, 5, 6}
	b := []int{7, 8, 9, 10, 11, 12}
	// Exercise both sides of the package default, including the reverse pass.
	for _, limit := range []int{1, 11} {
		d := deep.NewDiffer(deep.WithIgnoreSliceOrder(true), deep.WithMaxDiff(uint(limit)))
		if diff := d.Equal(a, b); len(diff) != int(limit) {
			t.Errorf("WithMaxDiff(%d): got %d diffs", limit, len(diff))
		}
	}
}

func TestDiffer_ZeroMaxDiff(t *testing.T) {
	// Zero max diff means stop at the first diff, not unlimited, for both a
	// zero value Differ (not made by NewDiffer) and an explicit zero
	for name, d := range map[string]deep.Differ{
		"zero value Differ": {},
		"WithMaxDiff(0)":    deep.NewDiffer(deep.WithMaxDiff(0)),
	} {
		diff := d.Equal([]int{1, 2, 3}, []int{1, 4, 5})
		if len(diff) != 1 || diff[0] != "slice[1]: 2 != 4" {
			t.Errorf("%s: got %q, expected only the first diff", name, diff)
		}
	}
}

func TestDiffer_NegativeMaxDiff(t *testing.T) {
	// The legacy global MaxDiff returns all diffs if negative. WithMaxDiff is
	// unsigned, so WithAllDiffs is the option for that.
	oldMaxDiff := deep.MaxDiff
	defer func() { deep.MaxDiff = oldMaxDiff }()

	const n = 25
	a, b := make([]int, n), make([]int, n)
	for i := range n {
		b[i] = i + 1
	}
	for _, limit := range []int{-1, -5} {
		deep.MaxDiff = limit
		if diff := deep.Equal(a, b); len(diff) != n {
			t.Errorf("MaxDiff = %d: got %d diffs, expected %d", limit, len(diff), n)
		}
	}
}

func TestDiffer_HugeMaxDiff(t *testing.T) {
	// A max greater than MaxInt overflows int, but it must not be clamped to 1
	var limit uint = math.MaxUint
	diff := deep.NewDiffer(deep.WithMaxDiff(limit)).Equal([]int{1, 2, 3}, []int{4, 5, 6})
	if len(diff) != 3 {
		t.Errorf("got %d diffs, expected 3: %q", len(diff), diff)
	}
}

func TestDiffer_ZeroFloatPrecision(t *testing.T) {
	// Zero precision rounds to whole numbers
	oldPrecision := deep.FloatPrecision
	defer func() { deep.FloatPrecision = oldPrecision }()
	deep.FloatPrecision = 0

	d := deep.NewDiffer(deep.WithFloatPrecision(0))
	if diff := d.Equal(1.1, 1.2); diff != nil {
		t.Errorf("WithFloatPrecision(0): 1.1 and 1.2 should be equal: %q", diff)
	}
	if diff := d.Equal(1.1, 1.9); len(diff) != 1 {
		t.Errorf("WithFloatPrecision(0): 1.1 and 1.9 should differ: %q", diff)
	}
	if diff := deep.Equal(1.1, 1.2); diff != nil {
		t.Errorf("FloatPrecision = 0: 1.1 and 1.2 should be equal: %q", diff)
	}
}

func TestDiffer_ArrayMaxDiff(t *testing.T) {
	// Comparison must stop as soon as max diffs is reached, not when the next
	// diff is found, because there could be many equal values after the last
	// diff. Count comparisons to verify that they're not compared.
	compared := 0
	d := deep.NewDiffer(deep.WithMaxDiff(2), deep.WithEqualFunc(func(a, b int) bool {
		compared++
		return a == b
	}))
	diff := d.Equal([6]int{1, 2, 3, 4, 5, 6}, [6]int{1, 20, 3, 40, 5, 6})
	if len(diff) != 2 || diff[0] != "array[1]: 2 != 20" || diff[1] != "array[3]: 4 != 40" {
		t.Errorf("got %q, expected diffs for array[1] and array[3]", diff)
	}
	// The 2nd diff is the 4th value; the last 2 values are not compared
	if compared != 4 {
		t.Errorf("compared %d values, expected 4", compared)
	}
}

func TestDiffer_UnorderedMaxDiffStopsEarly(t *testing.T) {
	// Pairwise comparison of unordered, non-scalar values must stop as soon as
	// enough diffs are known, not compare every value in a to every value in b
	type value struct{ N int }
	compared := 0
	equal := deep.WithEqualFunc(func(a, b value) bool {
		compared++
		return a == b
	})
	unordered := deep.WithIgnoreSliceOrder(true)

	const n = 50
	a, b := make([]value, n), make([]value, n)
	for i := range n {
		a[i], b[i] = value{i}, value{i + n} // no values in common
	}
	for _, test := range []struct {
		name           string
		max            deep.Opt
		diffs, wantCmp int
	}{
		{"max 1", deep.WithMaxDiff(1), 1, n},
		{"max 3", deep.WithMaxDiff(3), 3, 3 * n},
		{"all", deep.WithAllDiffs(), 2 * n, n * n},
	} {
		compared = 0
		diff := deep.NewDiffer(equal, unordered, test.max).Equal(a, b)
		if len(diff) != test.diffs {
			t.Errorf("%s: got %d diffs, expected %d", test.name, len(diff), test.diffs)
		}
		if compared != test.wantCmp {
			t.Errorf("%s: compared %d times, expected %d", test.name, compared, test.wantCmp)
		}
	}

	// All diffs must still match equal values, which requires comparing them
	x, y := &value{1}, &value{2}
	all := deep.NewDiffer(unordered, deep.WithAllDiffs())
	if diff := all.Equal([]*value{x, y}, []*value{{2}, {1}}); diff != nil {
		t.Errorf("all: equal values in different order should have no diff: %q", diff)
	}

	// Scalar diffs are known without pairwise comparison
	compared = 0
	d := deep.NewDiffer(equal, unordered, deep.WithMaxDiff(1))
	diff := d.Equal([]any{value{1}, "x"}, []any{value{2}, "y"})
	if len(diff) != 1 || diff[0] != "(unordered) slice[]=x: value count: 1 != 0" {
		t.Errorf("got %q, expected only the scalar diff", diff)
	}
	if compared != 0 {
		t.Errorf("compared %d times, expected 0", compared)
	}

	// Stopping early must not report a value that has a match which wasn't
	// compared yet: p1 in b equals p2 in a, but p2 comes after the first diff
	p1, p2 := &value{1}, &value{1}
	diff = deep.NewDiffer(unordered, deep.WithMaxDiff(1)).Equal(
		[]*value{p1, {9}, p2}, []*value{p1, p1, {8}},
	)
	if len(diff) != 1 || !strings.Contains(diff[0], "&{9}") {
		t.Errorf("got %q, expected only the diff for 9", diff)
	}
}

func TestDiffer_WithAllDiffs(t *testing.T) {
	// More diffs than the default max (10)
	const n = 25
	a, b := make([]int, n), make([]int, n)
	for i := range n {
		a[i], b[i] = i, i+n // no values in common
	}

	if diff := deep.NewDiffer().Equal(a, b); len(diff) != 10 {
		t.Fatalf("default: got %d diffs, expected 10", len(diff))
	}

	diff := deep.NewDiffer(deep.WithAllDiffs()).Equal(a, b)
	if len(diff) != n {
		t.Fatalf("got %d diffs, expected %d: %q", len(diff), n, diff)
	}
	for i := range n {
		if want := fmt.Sprintf("slice[%d]: %d != %d", i, a[i], b[i]); diff[i] != want {
			t.Errorf("diff %d: got %q, want %q", i, diff[i], want)
		}
	}

	// Every value in a and b is a diff when order is ignored
	d := deep.NewDiffer(deep.WithAllDiffs(), deep.WithIgnoreSliceOrder(true))
	if diff := d.Equal(a, b); len(diff) != 2*n {
		t.Errorf("unordered: got %d diffs, expected %d: %q", len(diff), 2*n, diff)
	}

	if diff := d.Equal(a, a); diff != nil {
		t.Errorf("equal values should have no diff: %q", diff)
	}
}

func TestDiffer_RoundedZero(t *testing.T) {
	d := deep.NewDiffer(deep.WithFloatPrecision(2))
	for _, tc := range []struct {
		a, b  any
		equal bool
	}{
		{-0.004, 0.0, true},
		{float32(-0.004), float32(0.004), true},
		{complex(-0.004, 1), complex(0.004, 1), true},
		{complex(1, -0.004), complex(1, 0), true},
		{-0.006, 0.006, false},
		{complex(-0.004, 1), complex(0.004, 2), false},
	} {
		if diff := d.Equal(tc.a, tc.b); (diff == nil) != tc.equal {
			t.Errorf("comparing %v and %v: got %v, want equal=%v", tc.a, tc.b, diff, tc.equal)
		}
	}
}

func TestDiffer_WithTimePrecision(t *testing.T) {
	type record struct{ At time.Time }
	original := record{At: time.Unix(10, 1234).UTC()}
	stored := record{At: time.Unix(10, 1000).In(time.FixedZone("database", 3600))}

	if diff := deep.NewDiffer().Equal(original, stored); diff == nil {
		t.Fatal("the default comparison should distinguish sub-microsecond timestamps")
	}
	for _, precision := range []time.Duration{0, -time.Microsecond} {
		if diff := deep.NewDiffer(deep.WithTimePrecision(precision)).Equal(original, stored); diff == nil {
			t.Fatalf("precision %s should preserve the default comparison", precision)
		}
	}

	differ := deep.NewDiffer(deep.WithTimePrecision(time.Microsecond))
	if diff := differ.Equal(&original, &stored); diff != nil {
		t.Fatalf("timestamps in the same microsecond should match: %v", diff)
	}
	stored.At = stored.At.Add(time.Microsecond)
	if diff := differ.Equal(&original, &stored); len(diff) != 1 {
		t.Fatalf("timestamps in different microseconds should produce one difference: %v", diff)
	}
}

func TestDiffer_WithEqualFunc(t *testing.T) {
	type code string
	type record struct {
		Code code
		Name string
	}
	fold := deep.WithEqualFunc(func(a, b code) bool {
		return strings.EqualFold(string(a), string(b))
	})
	d := deep.NewDiffer(fold)
	a := record{"ABC", "one"}
	b := record{"abc", "one"}
	if diff := d.Equal(&a, &b); diff != nil {
		t.Fatalf("nested codes should match: %v", diff)
	}
	if diff := deep.NewDiffer().Equal(a, b); diff == nil {
		t.Fatal("option affected a different Differ")
	}
	b.Name = "ONE"
	if diff := d.Equal(a, b); len(diff) != 1 || diff[0] != "Name: one != ONE" {
		t.Fatalf("comparison should be specific to code: %v", diff)
	}
	b.Code = "xyz"
	d = deep.NewDiffer(fold, deep.WithEqualFunc(strings.EqualFold))
	if diff := d.Equal(a, b); len(diff) != 1 || diff[0] != "Code: ABC != xyz" {
		t.Fatalf("expected a single difference with its field path: %v", diff)
	}
}

func TestDiffer_WithEqualFuncNilPointer(t *testing.T) {
	calls := 0
	equal := deep.WithEqualFunc(func(a, b *int) bool {
		calls++
		return *a == *b // panics if nil
	})
	var null *int
	zero, one := 0, 1

	// By default, nil pointers are not passed to the function
	d := deep.NewDiffer(equal)
	if diff := d.Equal(null, &zero); diff == nil {
		t.Error("nil and zero should differ by default")
	}
	if calls != 0 {
		t.Errorf("called %d times with a nil pointer, expected 0", calls)
	}

	// With NilPointersAreZero, a zero value is passed instead of nil
	d = deep.NewDiffer(equal, deep.WithNilPointersAreZero(true))
	for _, test := range []struct {
		a, b *int
		same bool
	}{
		{null, &zero, true},
		{&zero, null, true},
		{null, &one, false},
		{&one, null, false},
	} {
		calls = 0
		if diff := d.Equal(test.a, test.b); (diff == nil) != test.same {
			t.Errorf("Equal(%v, %v): got diff %q, expected equal = %t", test.a, test.b, diff, test.same)
		}
		if calls != 1 {
			t.Errorf("Equal(%v, %v): called %d times, expected 1", test.a, test.b, calls)
		}
	}
}

func TestDiffer_WithEqualFuncUnordered(t *testing.T) {
	d := deep.NewDiffer(deep.WithIgnoreSliceOrder(true), deep.WithEqualFunc(strings.EqualFold))
	if diff := d.Equal([]any{"a", "B"}, []any{"b", "A"}); diff != nil {
		t.Fatalf("custom comparison should apply to unordered values: %v", diff)
	}
}

func TestDiffer_WithEqualFuncUnorderedSignedZero(t *testing.T) {
	sameBits := deep.WithEqualFunc(func(a, b float64) bool {
		return math.Float64bits(a) == math.Float64bits(b)
	})
	negative := math.Copysign(0, -1)
	d := deep.NewDiffer(deep.WithIgnoreSliceOrder(true), sameBits)
	if diff := d.Equal([]float64{0}, []float64{negative}); diff == nil {
		t.Error("custom comparison should distinguish signed zeros")
	}
	if diff := d.Equal([]any{negative, 0.0}, []any{0.0, 0.0}); diff == nil {
		t.Error("custom comparison should apply inside interfaces")
	}
	if diff := d.Equal([]float64{negative, 0}, []float64{0, negative}); diff != nil {
		t.Errorf("reordered signed zeros should match: %v", diff)
	}
}

func TestDiffer_WithEqualFuncCycle(t *testing.T) {
	// Values that contain themselves must be reported by type because fmt
	// would recurse forever trying to print them
	type list []any
	a := list{1, nil}
	a[1] = a
	b := list{2, nil}
	b[1] = b

	d := deep.NewDiffer(deep.WithEqualFunc(func(a, b list) bool { return a[0] == b[0] }))
	want := "<deep_test.list> != <deep_test.list>"
	if diff := d.Equal(a, b); len(diff) != 1 || diff[0] != want {
		t.Fatalf("got diff %q, want [%q]", diff, want)
	}

	b[0] = 1
	if diff := d.Equal(a, b); diff != nil {
		t.Fatalf("lists with the same first value should match: %q", diff)
	}
}

func TestDiffer_WithEqualFuncPrecedence(t *testing.T) {
	original := deep.NewDiffer(deep.WithEqualFunc(strings.EqualFold))
	copied := original
	deep.WithEqualFunc(func(a, b string) bool { return a == b })(&copied)
	if original.Equal("A", "a") != nil || copied.Equal("A", "a") == nil {
		t.Fatal("replacing a comparison on a copy affected the original")
	}

	d := deep.NewDiffer(deep.WithEqualFunc(func(a, b time.Time) bool {
		t.Fatal("time.Time.Equal should take precedence")
		return false
	}))
	now := time.Unix(10, 0)
	if diff := d.Equal(now, now.UTC()); diff != nil {
		t.Fatalf("equal timestamps should match: %v", diff)
	}
}

type mockT struct {
	calledError  bool
	calledFatal  bool
	calledHelper bool
	errFormat    string
	errArgs      []any
}

func (t *mockT) Errorf(format string, args ...any) {
	t.calledError = true
	t.errFormat = format
	t.errArgs = args
}
func (t *mockT) Fatalf(format string, args ...any) { t.calledFatal = true }
func (t *mockT) Helper()                           { t.calledHelper = true }

func TestDiffer_WithInlineTesting(t *testing.T) {
	// No diff, no calls to T except Helper
	m := &mockT{}
	d := deep.NewDiffer(deep.WithInlineTesting(deep.InlineTesting{T: m}))
	d.Equal("foo", "foo")
	if m.calledHelper == false {
		t.Errorf("did not call T.Helper")
	}
	if m.calledError == true {
		t.Errorf("called T.Error")
	}
	if m.calledFatal == true {
		t.Errorf("called T.Fatal")
	}

	// Equal and by default Error, not Fatal, is called
	m = &mockT{}
	d = deep.NewDiffer(deep.WithInlineTesting(deep.InlineTesting{T: m}))
	d.Equal("foo", "bar")
	if m.calledHelper == false {
		t.Errorf("did not call T.Helper")
	}
	if m.calledError != true {
		t.Errorf("did not call T.Error")
	}
	if m.calledFatal == true {
		t.Errorf("called T.Fatal")
	}

	// Equal and Fatal
	m = &mockT{}
	d = deep.NewDiffer(deep.WithInlineTesting(deep.InlineTesting{T: m, Fatal: true}))
	d.Equal("foo", "bar")
	if m.calledHelper == false {
		t.Errorf("did not call T.Helper")
	}
	if m.calledError == true {
		t.Errorf("called T.Error")
	}
	if m.calledFatal != true {
		t.Errorf("did not call T.Fatal")
	}

	// Convenience wrapper
	m = &mockT{}
	d = deep.Testing(m)
	d.Equal("foo", "bar")
	if m.calledHelper == false {
		t.Errorf("did not call T.Helper")
	}

	// Test DiffFormatter and verify that literal "%" in the diff string stay
	// literal by being replaced with %% in Errorf/Fatalf format
	m = &mockT{}
	d = deep.NewDiffer(deep.WithInlineTesting(deep.InlineTesting{
		T: m,
		DiffFormatter: func(diff deep.Diff) string {
			return fmt.Sprintf("<%s>", diff) // <--
		},
	}))
	d.Equalf("%d", "1%s", "foo %d: {diff}", 9)
	errfmt := `foo %d: <[%%d != 1%%s]>` // %% = literal % in Errorf/Fatalf
	if m.errFormat != errfmt {
		t.Errorf("got error format '%s', expected '%s'", m.errFormat, errfmt)
	}
	if len(m.errArgs) != 1 || m.errArgs[0].(int) != 9 {
		t.Errorf("got erorr args %v, expected [9]", m.errArgs)
	}

	// Equalf should work without DiffPlaceholder {diff}
	m = &mockT{}
	d = deep.NewDiffer(deep.WithInlineTesting(deep.InlineTesting{
		T: m,
	}))
	errfmt = `goodbye, diff`
	d.Equalf("a", "b", errfmt)
	if m.errFormat != errfmt {
		t.Errorf("got error format '%s', expected '%s'", m.errFormat, errfmt)
	}
	if len(m.errArgs) != 0 {
		t.Errorf("got error args, expected none: %v", m.errArgs)
	}
}

func TestDiffer_CyclicDiffValue(t *testing.T) {
	d := deep.NewDiffer()
	selfMap := func() map[string]any {
		m := map[string]any{}
		m["self"] = m
		return m
	}
	selfSlice := func() []any {
		s := make([]any, 1)
		s[0] = s
		return s
	}

	for _, test := range []struct {
		name string
		a, b any
		want string
	}{
		{
			name: "cyclic map only in b",
			a:    selfMap(),
			b: func() any {
				m := selfMap()
				m["x"] = m
				return m
			}(),
			want: "map[x]: <does not have key> != <map[string]interface {}>",
		},
		{
			name: "cyclic map only in a",
			a: func() any {
				m := selfMap()
				m["x"] = m
				return m
			}(),
			b:    selfMap(),
			want: "map[x]: <map[string]interface {}> != <does not have key>",
		},
		{
			name: "cyclic slice only in b",
			a:    []any{},
			b:    []any{selfSlice()},
			want: "slice[0]: <no value> != <[]interface {}>",
		},
		{
			name: "cyclic slice only in a",
			a:    []any{selfSlice()},
			b:    []any{},
			want: "slice[0]: <[]interface {}> != <no value>",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := d.Equal(test.a, test.b)
			if got == nil || got[0] != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestEqualfRepeatedPlaceholder(t *testing.T) {
	m := &mockT{}
	d := deep.Testing(m)
	d.Equalf("10%", "20%", "%s: {diff} / {diff}", "progress")
	got := fmt.Sprintf(m.errFormat, m.errArgs...)
	want := "progress: [10% != 20%] / [10% != 20%]"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
