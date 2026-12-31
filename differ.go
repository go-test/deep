package deep

import (
	"fmt"
	"reflect"
	"strings"
	"time"
)

// DiffPlaceholder is replaced by the formatted diff in the Equalf format.
const DiffPlaceholder = `{diff}`

// Differ diffs two values and returns a Diff if any are found, else nil.
// The easiest usage is with inline testing:
//
//	func TestFoo(t *testing.T) {
//	    d := deep.Testing(t)
//	    a := "foo"
//	    b := "bar"
//	    d.Equal(a, b)
//	}
//
// That unit test will t.Error at the d.Equal line because "foo" != "bar".
// For greater control of the Differ, call NewDiffer with options. If the old
// style (before v1.2) is preferred but parallel Differ are required:
//
//	d := deep.NewDiffer()
//	if diff := d.Equal(a, b); diff != nil {
//	    t.Error(diff)
//	}
//
// That is functionally equivalent to using the original package function:
// deep.Equal(a, b), which is preserved because it's still widely used.
type Differ struct {
	inline                  InlineTesting
	equalFuncs              map[reflect.Type]func(any, any) bool
	floatPrecision          uint
	maxDepth                uint
	maxDiff                 int // -1=all, 0=1 (zero value Differ), >0=limit
	timePrecision           time.Duration
	compareFunctions        bool
	compareUnexportedFields bool
	ignoreSliceOrder        bool
	logErrors               bool
	nilMapsAreEmpty         bool
	nilPointersAreZero      bool
	nilSlicesAreEmpty       bool
}

// NewDiffer creates a new Differ with default values if no options are given.
// Differ defaults are equivalent to package function Equal.
func NewDiffer(opts ...Opt) Differ {
	d := Differ{
		// options where zero-value equals default value are omitted
		floatPrecision: 10,
		maxDiff:        10,
	}
	for opt := range opts {
		opts[opt](&d)
	}
	return d
}

// Testing returns an inline testing Differ. It's a convenience wrapper for:
//
//	d := deep.NewDiffer(
//	    deep.WithInlineTesting(deep.InlineTesting{
//	        T: t,
//	    }),
//	)
//
// In a subtest, call Testing with the t passed to the t.Run callback.
// A Differ created with the parent t reports failures on the parent.
func Testing(t T) Differ {
	return NewDiffer(WithInlineTesting(InlineTesting{T: t}))
}

// Diff is a set of differences between a and b, or nil if no diffs were found.
type Diff []string

// Equal compares a and b and returns a Diff if any are found, else nil.
// With inline testing, the diff is reported. Without inline testing, the
// caller must check if diff != nil and handle if true (e.g. cause a test
// failure with t.Error).
//
// With default options, it recurses without limit and compares every exported
// field, but it stops early after finding WithMaxDiff diffs (default: 10).
//
// When comparing a struct, fields tagged `deep:"-"` are ignored.
//
// If a type has an Equal() bool method, like time.Equal, it's called to check
// for equality.
//
// Some differences may not be found if an error occurs.
func (d Differ) Equal(a, b any) Diff {
	if d.inline.T != nil {
		d.inline.T.Helper()
	}
	return d.Equalf(a, b, DiffPlaceholder)
}

// Equalf is Equal with custom error message formatting. The format and args
// are passed to T.Errorf/T.Fatalf with only one change: DiffPlaceholder is
// replaced with the formatted diff. For example:
//
//	d.Equalf(a, b, "test case %d failed: {diff}", i)
//
// Values a and b are not args to the format; they're the values being tested.
// The resulting diff, if any, is represented in the format by DiffPlaceholder.
// Use InlineTesting.DiffFormatter to format the diff before interpolation.
func (d Differ) Equalf(a, b any, format string, args ...any) Diff {
	diff := d.diff(a, b)
	if diff == nil {
		return nil
	}

	t := d.inline.T
	if t == nil {
		return diff
	}

	// Format the diff then interpolate with placeholder. Must also s/%/%%/g
	// in the diff string so they're literal % in Errorf/Fatalf rather than
	// directives.
	var s string
	if d.inline.DiffFormatter != nil {
		s = d.inline.DiffFormatter(diff)
	} else {
		s = fmt.Sprintf("%s", diff)
	}
	format = strings.ReplaceAll(format, DiffPlaceholder, strings.ReplaceAll(s, `%`, `%%`))

	// Report diff at caller's line number
	t.Helper()
	if d.inline.Fatal {
		t.Fatalf(format, args...)
	} else {
		t.Errorf(format, args...)
	}

	return diff
}

// diff returns the set of differences between a and b, or nil if none found.
// With default options, it recurses without limit and compares every exported
// field, but it stops early after finding WithMaxDiff diffs (default: 10).
//
// When comparing a struct, fields tagged `deep:"-"` are ignored.
//
// Some differences may not be found if an error occurs.
func (d Differ) diff(a, b any) Diff {
	aVal := reflect.ValueOf(a)
	bVal := reflect.ValueOf(b)
	diffsAllowed := d.maxDiff
	if diffsAllowed == 0 {
		diffsAllowed = 1
	}
	c := &cmp{
		conf:         d,
		diff:         []string{},
		buff:         []string{},
		floatFormat:  fmt.Sprintf("%%.%df", d.floatPrecision),
		diffsAllowed: diffsAllowed,
	}

	// Can bypass full diff if both or only one operand is nil
	if a == nil && b == nil {
		return nil
	} else if a == nil || b == nil {
		if a == nil {
			a, b = nilDiffValues(b)
		} else {
			b, a = nilDiffValues(a)
		}
		c.saveDiff(a, b)
	} else {
		c.equals(aVal, bVal, 0) // full diff
	}

	// Return diffs if any, else return nil--never an empty slice--because
	// this package has always been used like:
	//   if diff := deep.Equal(a, b); diff != nil {
	// Also, nil for no diffs is documented.
	if len(c.diff) > 0 {
		return c.diff // diffs
	}
	return nil // no diffs
}

func nilDiffValues(other any) (string, any) {
	v := reflect.ValueOf(other)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Ptr, reflect.Slice, reflect.UnsafePointer:
		if v.IsZero() {
			return "<nil>", fmt.Sprintf("(%T)(nil)", other)
		}
	}
	// Keep the existing diagnostic when the other value is non-nil.
	return "<nil pointer>", other
}
