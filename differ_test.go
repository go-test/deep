package deep_test

import (
	"fmt"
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
	for _, limit := range []uint{1, 11} {
		d := deep.NewDiffer(deep.WithIgnoreSliceOrder(true), deep.WithMaxDiff(limit))
		if diff := d.Equal(a, b); len(diff) != int(limit) {
			t.Errorf("WithMaxDiff(%d): got %d diffs", limit, len(diff))
		}
	}
}

func TestDiffer_ZeroMaxDiff(t *testing.T) {
	type record struct{ A, B, C int }
	for _, tc := range []struct {
		a, b any
		want string
	}{
		{record{1, 2, 3}, record{1, 4, 5}, "B: 2 != 4"},
		{[]int{1, 2, 3}, []int{1, 4, 5}, "slice[1]: 2 != 4"},
		{[3]int{1, 2, 3}, [3]int{1, 4, 5}, "array[1]: 2 != 4"},
		{map[string]int{"a": 1}, map[string]int{"a": 1, "b": 2}, "map[b]: <does not have key> != 2"},
	} {
		for _, d := range []deep.Differ{{}, deep.NewDiffer(deep.WithMaxDiff(0))} {
			if diff := d.Equal(tc.a, tc.b); len(diff) != 1 || diff[0] != tc.want {
				t.Errorf("%T: got %q, want [%s]", tc.a, diff, tc.want)
			}
		}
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

func TestDiffer_WithEqualFuncUnordered(t *testing.T) {
	d := deep.NewDiffer(deep.WithIgnoreSliceOrder(true), deep.WithEqualFunc(strings.EqualFold))
	if diff := d.Equal([]any{"a", "B"}, []any{"b", "A"}); diff != nil {
		t.Fatalf("custom comparison should apply to unordered values: %v", diff)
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

func TestDiffer_UnorderedLimitIndependentOfPackage(t *testing.T) {
	original := deep.MaxDiff
	defer func() { deep.MaxDiff = original }()
	deep.MaxDiff = -1

	d := deep.NewDiffer(deep.WithIgnoreSliceOrder(true), deep.WithMaxDiff(^uint(0)))
	if diff := d.Equal([]int{1}, []int{2}); len(diff) != 2 {
		t.Errorf("got %v, want both value counts", diff)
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
