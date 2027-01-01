package deep

import (
	"maps"
	"reflect"
	"time"
)

// Opt is an option to NewDiffer.
type Opt func(*Differ)

// WithEqualFunc compares values of exactly T with equal, including nested
// values. The function should define an equivalence relation. Existing Equal
// methods and comparisons for errors take precedence. The last option for a
// type wins. Unexported fields and nil pointers use their usual comparison,
// but if WithNilPointersAreZero is true and only one pointer is nil, equal is
// called with a pointer to a zero value in its place.
func WithEqualFunc[T any](equal func(a, b T) bool) Opt {
	return func(d *Differ) {
		if d.equalFuncs == nil {
			d.equalFuncs = make(map[reflect.Type]func(any, any) bool)
		} else {
			// A copy of a Differ may still share this map.
			d.equalFuncs = maps.Clone(d.equalFuncs)
		}
		d.equalFuncs[reflect.TypeFor[T]()] = func(a, b any) bool {
			return equal(a.(T), b.(T))
		}
	}
}

// WithFloatPrecision specifies the number of decimal places to round float
// values to when comparing. The default is 10. Zero rounds to whole numbers.
func WithFloatPrecision(p uint) Opt {
	return func(d *Differ) {
		d.floatPrecision = p
	}
}

// WithTimePrecision truncates time.Time values to precision before comparing
// them. A nonpositive precision preserves exact comparison.
func WithTimePrecision(precision time.Duration) Opt {
	return func(d *Differ) {
		d.timePrecision = precision
	}
}

// WithMaxDiff specifies the maximum number of differences to return. The
// default is 10. Comparison stops as soon as the maximum is reached, so there
// might be more differences. The minimum is 1; zero is treated as 1. Use
// WithAllDiffs to return all differences.
func WithMaxDiff(m uint) Opt {
	return func(d *Differ) {
		// Clamp before converting: a value > MaxInt becomes negative, which is
		// all diffs, so it's effectively the same
		d.maxDiff = int(max(1, m))
	}
}

// WithAllDiffs returns all differences. It and WithMaxDiff override each
// other; the last one wins.
func WithAllDiffs() Opt {
	return func(d *Differ) {
		d.maxDiff = -1
	}
}

// WithMaxDepth specifies the maximum levels of a struct to recurse into,
// if greater than zero. If zero (the default), there is no limit. Values past
// the maximum are not compared, so differences in them are not reported.
func WithMaxDepth(m uint) Opt {
	return func(d *Differ) {
		d.maxDepth = m
	}
}

// WithLogErrors causes errors to be logged to STDERR when true.
func WithLogErrors(b bool) Opt {
	return func(d *Differ) {
		d.logErrors = b
	}
}

// WithCompareUnexportedFields causes unexported struct fields, like s in
// T{s int}, to be compared when true. This does not work for comparing
// error or Time types on unexported fields because methods on unexported
// fields cannot be called.
func WithCompareUnexportedFields(b bool) Opt {
	return func(d *Differ) {
		d.compareUnexportedFields = b
	}
}

// WithCompareFunctions compares functions the same as reflect.DeepEqual:
// only two nil functions are equal. Every other combination is not equal.
// This is disabled by default because previous versions of this package
// ignored functions. Enabling it can possibly report new diffs.
func WithCompareFunctions(b bool) Opt {
	return func(d *Differ) {
		d.compareFunctions = b
	}
}

// WithNilSlicesAreEmpty causes a nil slice to be equal to an empty slice.
func WithNilSlicesAreEmpty(b bool) Opt {
	return func(d *Differ) {
		d.nilSlicesAreEmpty = b
	}
}

// WithNilMapsAreEmpty causes a nil map to be equal to an empty map.
func WithNilMapsAreEmpty(b bool) Opt {
	return func(d *Differ) {
		d.nilMapsAreEmpty = b
	}
}

// WithNilPointersAreZero causes a nil pointer to be equal to a zero value.
func WithNilPointersAreZero(b bool) Opt {
	return func(d *Differ) {
		d.nilPointersAreZero = b
	}
}

// WithIgnoreSliceOrder causes Equal to ignore slice order so that
// []int{1, 2} and []int{2, 1} are equal. Values of any type are supported and
// compared the same as when order is not ignored. But values that are not
// simple scalars, like structs and pointers, can be slow to compare in large
// slices because each value might be compared to every other value.
func WithIgnoreSliceOrder(b bool) Opt {
	return func(d *Differ) {
		d.ignoreSliceOrder = b
	}
}

// WithInlineTesting makes Equal and Equalf call T.Errorf when diffs are found.
// It also calls T.Helper to make the error report where it's called in the
// unit test, not within Equal/Equalf. This option replaces a common pattern:
//
//	if diff := deep.Equal("foo", "bar"); diff != nil {
//	    t.Error(diff)
//	}
//
// Instead, when d is a Differ with inline testing:
//
//	d.Equal("foo", "bar")
//
// Or use Equalf to format the test failure output.
func WithInlineTesting(i InlineTesting) Opt {
	return func(d *Differ) { d.inline = i }
}

// InlineTesting is the value passed to WithInlineTesting. Only T is required,
// and notice: it's the deep.T interface, and standard library testing.T
// satisfies this interface. (The deep.T interface is necessary to test the
// testing.)
//
// If specially formatted test failure output is not needed, deep.Testing
// quickly instantiates an inline testing Differ.
type InlineTesting struct {
	T             T                 // *testing.T (required)
	DiffFormatter func(Diff) string // replaces DiffPlaceholder
	Fatal         bool              // call T.Errorf by default
}

// T is the subset of standard library testing.T that WithInlineTesting needs.
type T interface {
	Errorf(format string, args ...any)
	Fatalf(format string, args ...any)
	Helper()
}
