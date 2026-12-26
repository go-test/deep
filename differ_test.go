package deep_test

import (
	"fmt"
	"reflect"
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
		want []string
	}{
		{
			name: "cyclic map only in b",
			a:    selfMap(),
			b: func() any {
				m := selfMap()
				m["x"] = m
				return m
			}(),
			want: []string{"map[x]: <does not have key> != <map[string]interface {}>"},
		},
		{
			name: "cyclic map only in a",
			a: func() any {
				m := selfMap()
				m["x"] = m
				return m
			}(),
			b:    selfMap(),
			want: []string{"map[x]: <map[string]interface {}> != <does not have key>"},
		},
		{
			name: "cyclic slice only in b",
			a:    []any{},
			b:    []any{selfSlice()},
			want: []string{"slice[0]: <no value> != <[]interface {}>"},
		},
		{
			name: "cyclic slice only in a",
			a:    []any{selfSlice()},
			b:    []any{},
			want: []string{"slice[0]: <[]interface {}> != <no value>"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := []string(d.Equal(test.a, test.b)); !reflect.DeepEqual(got, test.want) {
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
