package deep_test

import (
	"fmt"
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
