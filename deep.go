// Package deep provides function deep.Equal which is like reflect.DeepEqual but
// returns a list of differences. This is helpful when comparing complex types
// like structures and maps.
package deep

import (
	"errors"
	"fmt"
	"log"
	"reflect"
	"slices"
	"strings"
	"time"
)

var (
	// FloatPrecision is the number of decimal places to round float values
	// to when comparing.
	FloatPrecision = 10

	// MaxDiff specifies the maximum number of differences to return.
	MaxDiff = 10

	// MaxDepth specifies the maximum levels of a struct to recurse into,
	// if greater than zero. If zero, there is no limit.
	MaxDepth = 0

	// LogErrors causes errors to be logged to STDERR when true.
	LogErrors = false

	// CompareUnexportedFields causes unexported struct fields, like s in
	// T{s int}, to be compared when true. This does not work for comparing
	// error or Time types on unexported fields because methods on unexported
	// fields cannot be called.
	CompareUnexportedFields = false

	// CompareFunctions compares functions the same as reflect.DeepEqual:
	// only two nil functions are equal. Every other combination is not equal.
	// This is disabled by default because previous versions of this package
	// ignored functions. Enabling it can possibly report new diffs.
	CompareFunctions = false

	// NilSlicesAreEmpty causes a nil slice to be equal to an empty slice.
	NilSlicesAreEmpty = false

	// NilMapsAreEmpty causes a nil map to be equal to an empty map.
	NilMapsAreEmpty = false

	// NilPointersAreZero causes a nil pointer to be equal to a zero value.
	NilPointersAreZero = false
)

var (
	// ErrMaxRecursion is logged when MaxDepth is reached.
	ErrMaxRecursion = errors.New("recursed to MaxDepth")

	// ErrTypeMismatch is logged when Equal passed two different types of values.
	ErrTypeMismatch = errors.New("variables are different reflect.Type")

	// ErrNotHandled is logged when a primitive Go kind is not handled.
	ErrNotHandled = errors.New("cannot compare the reflect.Kind")
)

const (
	// FLAG_NONE is a placeholder for default Equal behavior. You don't have to
	// pass it to Equal; if you do, it does nothing.
	FLAG_NONE byte = iota

	// FLAG_IGNORE_SLICE_ORDER causes Equal to ignore slice order so that
	// []int{1, 2} and []int{2, 1} are equal. Only slices of primitive scalars
	// like numbers and strings are supported. Slices of complex types,
	// like []T where T is a struct, are undefined because Equal does not
	// recurse into the slice value when this flag is enabled.
	FLAG_IGNORE_SLICE_ORDER
)

// referenceVisit identifies a pair on the current comparison path. Tracking
// pairs, rather than individual pointers, preserves comparisons of shared nodes.
type referenceVisit struct {
	a, b       uintptr
	typ        reflect.Type
	aLen, bLen int
}

type cmp struct {
	diff        []string
	buff        []string
	floatFormat string
	conf        Differ
	active      map[referenceVisit]bool
}

var errorType = reflect.TypeFor[error]() // https://blog.carlana.net/post/2024/golang-reflect-type-for/

// Equal returns the set of differences between a and b, or nil if none found.
//
// This is the original package function that, as of v1.2, has been superseded
// by Differ. It's functionally equivalent to a Differ with default values (no
// options).
func Equal(a, b any, flags ...any) []string {
	// error ignored to preserve API
	return NewDiffer(
		WithCompareFunctions(CompareFunctions),
		WithCompareUnexportedFields(CompareUnexportedFields),
		WithFloatPrecision(uint(FloatPrecision)),
		WithIgnoreSliceOrder(hasFlag(flags, FLAG_IGNORE_SLICE_ORDER)),
		WithLogErrors(LogErrors),
		WithMaxDepth(uint(MaxDepth)),
		WithMaxDiff(uint(MaxDiff)),
		WithNilMapsAreEmpty(NilMapsAreEmpty),
		WithNilPointersAreZero(NilPointersAreZero),
		WithNilSlicesAreEmpty(NilSlicesAreEmpty),
	).diff(a, b)
}

func hasFlag(flags []any, flag byte) bool {
	return slices.ContainsFunc(flags, func(i any) bool {
		v, ok := i.(byte)
		return ok && v == flag
	})
}

func nilDiffValues(other interface{}) (string, interface{}) {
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

func (c *cmp) equals(a, b reflect.Value, level int) {
	if c.conf.maxDepth > 0 && uint(level) > c.conf.maxDepth {
		c.logError(ErrMaxRecursion)
		return
	}

	// Check if one value is nil, e.g. T{x: *X} and T.x is nil
	if !a.IsValid() || !b.IsValid() {
		if a.IsValid() && !b.IsValid() {
			c.saveDiff(a.Type(), "<nil pointer>")
		} else if !a.IsValid() && b.IsValid() {
			c.saveDiff("<nil pointer>", b.Type())
		}
		return
	}

	// If different types, they can't be equal
	aType := a.Type()
	bType := b.Type()
	if aType != bType {
		// Built-in types don't have a name, so don't report [3]int != [2]int as " != "
		if aType.Name() == "" || aType.Name() != bType.Name() {
			c.saveDiff(aType, bType)
		} else {
			// Type names can be the same, e.g. pkg/v1.Error and pkg/v2.Error
			// are both exported as pkg, so unless we include the full pkg path
			// the diff will be "pkg.Error != pkg.Error"
			// https://github.com/go-test/deep/issues/39
			aFullType := aType.PkgPath() + "." + aType.Name()
			bFullType := bType.PkgPath() + "." + bType.Name()
			c.saveDiff(aFullType, bFullType)
		}
		c.logError(ErrTypeMismatch)
		return
	}

	// Primitive https://golang.org/pkg/reflect/#Kind
	aKind := a.Kind()
	bKind := b.Kind()

	// Do a and b have underlying elements? Yes if they're ptr or interface.
	aElem := aKind == reflect.Pointer || aKind == reflect.Interface
	bElem := bKind == reflect.Pointer || bKind == reflect.Interface

	// If both types implement the error interface, compare the error strings.
	// This must be done before dereferencing because errors.New() returns a
	// pointer to a struct that implements the interface:
	//   func (e *errorString) Error() string {
	// And we check CanInterface as a hack to make sure the underlying method
	// is callable because https://github.com/golang/go/issues/32438
	// Issues:
	//   https://github.com/go-test/deep/issues/31
	//   https://github.com/go-test/deep/issues/45
	if (aType.Implements(errorType) && bType.Implements(errorType)) &&
		!isNilElem(a) && !isNilElem(b) &&
		(a.CanInterface() && b.CanInterface()) {
		aString, aOk := errorString(a)
		bString, bOk := errorString(b)
		if aOk || bOk {
			if aOk != bOk || aString != bString {
				c.saveDiff(aString, bString)
			}
			return
		}
		// Neither value has an error to compare, so compare them like any
		// other type.
	}

	// A repeated reference pair closes a cycle already being compared. Remove it
	// on return so shared nodes still report differences on every acyclic path.
	switch aKind {
	case reflect.Ptr, reflect.Map, reflect.Slice:
		visit := referenceVisit{a: a.Pointer(), b: b.Pointer(), typ: aType}
		if aKind == reflect.Slice {
			// Slices sharing a starting address can expose different elements.
			visit.aLen, visit.bLen = a.Len(), b.Len()
		}
		if c.active[visit] {
			return
		}
		if c.active == nil {
			c.active = make(map[referenceVisit]bool)
		}
		c.active[visit] = true
		defer delete(c.active, visit)
	}

	if precision := c.conf.timePrecision; precision > 0 && aType == reflect.TypeFor[time.Time]() && a.CanInterface() && b.CanInterface() {
		at := a.Interface().(time.Time).Truncate(precision)
		bt := b.Interface().(time.Time).Truncate(precision)
		if !at.Equal(bt) {
			c.saveDiff(a, b)
		}
		return
	}

	// Types with an Equal() method, like time.Time or net.IP, only if struct
	// field is exported (CanInterface)
	if eqFunc := c.equalMethod(a, b); eqFunc.IsValid() && eqFunc.CanInterface() {
		// Handle https://github.com/go-test/deep/issues/15:
		// Don't call T.Equal if the method is from an embedded struct, like:
		//   type Foo struct { time.Time }
		// First, we'll encounter Equal(Ttime, time.Time) but if we pass b
		// as the 2nd arg we'll panic: "Call using pkg.Foo as type time.Time"
		// As far as I can tell, there's no way to see that the method is from
		// time.Time not Foo. So we check the type of the 1st (0) arg and skip
		// unless it's b type. Later, we'll encounter the time.Time anonymous/
		// embedded field and then we'll have Equal(time.Time, time.Time).
		funcType := eqFunc.Type()
		if funcType.NumIn() == 1 && funcType.In(0) == bType &&
			funcType.NumOut() == 1 && funcType.Out(0).Kind() == reflect.Bool {
			retVals := eqFunc.Call([]reflect.Value{b})
			if !retVals[0].Bool() {
				c.saveDiff(a, b)
			}
			return
		}
	}

	// Dereference pointers and interface{}
	if aElem || bElem {
		if aElem {
			a = a.Elem()
		}
		if bElem {
			b = b.Elem()
		}
		if aElem && c.conf.nilPointersAreZero && !a.IsValid() && b.IsValid() {
			a = reflect.Zero(b.Type())
		}
		if bElem && c.conf.nilPointersAreZero && !b.IsValid() && a.IsValid() {
			b = reflect.Zero(a.Type())
		}
		c.equals(a, b, level+1)
		return
	}

	switch aKind {

	/////////////////////////////////////////////////////////////////////
	// Iterable kinds
	/////////////////////////////////////////////////////////////////////

	case reflect.Struct:
		/*
			The variables are structs like:
				type T struct {
					FirstName string
					LastName  string
				}
			Type = <pkg>.T, Kind = reflect.Struct

			Iterate through the fields (FirstName, LastName), recurse into their values.
		*/

		for i := 0; i < a.NumField(); i++ {
			if aType.Field(i).PkgPath != "" && !c.conf.compareUnexportedFields {
				continue // skip unexported field, e.g. s in type T struct {s string}
			}

			if aType.Field(i).Tag.Get("deep") == "-" {
				continue // field wants to be ignored
			}

			c.push(aType.Field(i).Name) // push field name to buff

			// Get the Value for each field, e.g. FirstName has Type = string,
			// Kind = reflect.String.
			af := a.Field(i)
			bf := b.Field(i)

			// Recurse to compare the field values
			c.equals(af, bf, level+1)

			c.pop() // pop field name from buff

			if uint(len(c.diff)) >= c.conf.maxDiff {
				break
			}
		}
	case reflect.Map:
		/*
			The variables are maps like:
				map[string]int{
					"foo": 1,
					"bar": 2,
				}
			Type = map[string]int, Kind = reflect.Map

			Or:
				type T map[string]int{}
			Type = <pkg>.T, Kind = reflect.Map

			Iterate through the map keys (foo, bar), recurse into their values.
		*/

		if a.IsNil() || b.IsNil() {
			if c.conf.nilMapsAreEmpty {
				if a.IsNil() && b.Len() != 0 {
					c.saveDiff("<nil map>", b)
					return
				} else if a.Len() != 0 && b.IsNil() {
					c.saveDiff(a, "<nil map>")
					return
				}
			} else {
				if a.IsNil() && !b.IsNil() {
					c.saveDiff("<nil map>", b)
				} else if !a.IsNil() && b.IsNil() {
					c.saveDiff(a, "<nil map>")
				}
			}
			return
		}

		if a.Pointer() == b.Pointer() {
			return
		}

		for entries := a.MapRange(); entries.Next(); {
			key := entries.Key()
			c.push(fmt.Sprintf("map[%v]", key))

			aVal := entries.Value()
			bVal := b.MapIndex(key)
			if bVal.IsValid() {
				c.equals(aVal, bVal, level+1)
			} else {
				c.saveDiff(aVal, "<does not have key>")
			}

			c.pop()

			if uint(len(c.diff)) >= c.conf.maxDiff {
				return
			}
		}

		for entries := b.MapRange(); entries.Next(); {
			key := entries.Key()
			if aVal := a.MapIndex(key); aVal.IsValid() {
				continue
			}

			c.push(fmt.Sprintf("map[%v]", key))
			c.saveDiff("<does not have key>", entries.Value())
			c.pop()
			if uint(len(c.diff)) >= c.conf.maxDiff {
				return
			}
		}
	case reflect.Array:
		n := a.Len()
		for i := range n {
			c.push(fmt.Sprintf("array[%d]", i))
			c.equals(a.Index(i), b.Index(i), level+1)
			c.pop()
			if uint(len(c.diff)) >= c.conf.maxDiff {
				break
			}
		}
	case reflect.Slice:
		if c.conf.nilSlicesAreEmpty {
			if a.IsNil() && b.Len() != 0 {
				c.saveDiff("<nil slice>", b)
				return
			} else if a.Len() != 0 && b.IsNil() {
				c.saveDiff(a, "<nil slice>")
				return
			}
		} else {
			if a.IsNil() && !b.IsNil() {
				c.saveDiff("<nil slice>", b)
				return
			} else if !a.IsNil() && b.IsNil() {
				c.saveDiff(a, "<nil slice>")
				return
			}
		}

		// Equal if same underlying pointer and same length, this latter handles
		//   foo := []int{1, 2, 3, 4}
		//   a := foo[0:2] // == {1,2}
		//   b := foo[2:4] // == {3,4}
		// a and b are same pointer but different slices (lengths) of the underlying
		// array, so not equal.
		aLen := a.Len()
		bLen := b.Len()
		if a.Pointer() == b.Pointer() && aLen == bLen {
			return
		}

		if c.conf.ignoreSliceOrder {
			// Compare slices by value and value count; ignore order.
			// Value equality is implicitly established by the maps:
			// any value v1 will hash to the same map value if it's equal
			// to another value v2. Then equality is determined by value
			// count: presuming v1==v2, then the slices are equal if there
			// are equal numbers of v1 in each slice.
			am := map[any]int{}
			for i := 0; i < a.Len(); i++ {
				am[a.Index(i).Interface()] += 1
			}
			bm := map[any]int{}
			for i := 0; i < b.Len(); i++ {
				bm[b.Index(i).Interface()] += 1
			}
			c.cmpMapValueCounts(am, bm, true)  // a cmp b
			c.cmpMapValueCounts(bm, am, false) // b cmp a
		} else {
			// Compare slices by order
			for i := range max(aLen, bLen) {
				c.push(fmt.Sprintf("slice[%d]", i))
				if i < aLen && i < bLen {
					c.equals(a.Index(i), b.Index(i), level+1)
				} else if i < aLen {
					c.saveDiff(a.Index(i), "<no value>")
				} else {
					c.saveDiff("<no value>", b.Index(i))
				}
				c.pop()
				if uint(len(c.diff)) >= c.conf.maxDiff {
					break
				}
			}
		}

	/////////////////////////////////////////////////////////////////////
	// Primitive kinds
	/////////////////////////////////////////////////////////////////////

	case reflect.Float32, reflect.Float64:
		// Equal numeric values include positive and negative zero, whose
		// formatted strings differ.
		if a.Float() == b.Float() {
			return
		}
		// Round floats to FloatPrecision decimal places to compare with
		// user-defined precision. As is commonly know, floats have "imprecision"
		// such that 0.1 becomes 0.100000001490116119384765625. This cannot
		// be avoided; it can only be handled. Issue 30 suggested that floats
		// be compared using an epsilon: equal = |a-b| < epsilon.
		// In many cases the result is the same, but I think epsilon is a little
		// less clear for users to reason about. See issue 30 for details.
		aval := fmt.Sprintf(c.floatFormat, a.Float())
		bval := fmt.Sprintf(c.floatFormat, b.Float())
		if aval != bval {
			c.saveDiff(a.Float(), b.Float())
		}
	case reflect.Complex64, reflect.Complex128:
		// Compare real and imaginary parts like floats.
		aval, bval := a.Complex(), b.Complex()
		if aval == bval {
			return
		}
		if (real(aval) != real(bval) &&
			fmt.Sprintf(c.floatFormat, real(aval)) != fmt.Sprintf(c.floatFormat, real(bval))) ||
			(imag(aval) != imag(bval) &&
				fmt.Sprintf(c.floatFormat, imag(aval)) != fmt.Sprintf(c.floatFormat, imag(bval))) {
			c.saveDiff(aval, bval)
		}
	case reflect.Bool:
		if a.Bool() != b.Bool() {
			c.saveDiff(a.Bool(), b.Bool())
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if a.Int() != b.Int() {
			c.saveDiff(a.Int(), b.Int())
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		if a.Uint() != b.Uint() {
			c.saveDiff(a.Uint(), b.Uint())
		}
	case reflect.String:
		if a.String() != b.String() {
			c.saveDiff(a.String(), b.String())
		}
	case reflect.Chan:
		if a.Pointer() != b.Pointer() {
			c.saveDiff(a, b)
		}
	case reflect.Func:
		if c.conf.compareFunctions {
			if !a.IsNil() || !b.IsNil() {
				aVal, bVal := "nil func", "nil func"
				if !a.IsNil() {
					aVal = "func"
				}
				if !b.IsNil() {
					bVal = "func"
				}
				c.saveDiff(aVal, bVal)
			}
		}
	default:
		c.logError(ErrNotHandled)
	}
}

// equalMethod returns the Equal method of a, or the zero Value if a has none or
// has to be dereferenced first: interfaces, nil pointers, and equal pointers.
func (c *cmp) equalMethod(a, b reflect.Value) reflect.Value {
	switch a.Kind() {
	case reflect.Interface:
		return reflect.Value{} // deref to the concrete value first
	case reflect.Pointer:
		if a.IsNil() || b.IsNil() || a.Pointer() == b.Pointer() {
			return reflect.Value{}
		}
	}
	return a.MethodByName("Equal")
}

// isNilElem reports whether v is a nil pointer or interface, including an
// interface holding a typed nil pointer, whose methods must not be called.
func isNilElem(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Ptr:
		return v.IsNil()
	case reflect.Interface:
		return v.IsNil() || isNilElem(v.Elem())
	}
	return false
}

// errorString returns v.Error() and true. If v is a struct (or pointer to one)
// that gets its Error method from an embedded error that's nil, calling the
// method panics, so it returns "<nil error>" and false instead.
func errorString(v reflect.Value) (s string, ok bool) {
	if hasNilEmbeddedError(v) {
		// The struct can also have its own Error method which works when the
		// embedded error is nil. reflect doesn't tell which method it is, so
		// the only way to know is to call it.
		defer func() {
			if recover() != nil {
				s, ok = "<nil error>", false
			}
		}()
	}
	return v.MethodByName("Error").Call(nil)[0].String(), true
}

// hasNilEmbeddedError reports whether v is a struct, or a non-nil pointer or
// interface to one, with an embedded error that's nil.
func hasNilEmbeddedError(v reflect.Value) bool {
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return false
	}
	return slices.ContainsFunc(reflect.VisibleFields(v.Type()), func(f reflect.StructField) bool {
		if !f.Anonymous || !f.Type.Implements(errorType) {
			return false
		}
		// FieldByIndexErr returns an error if it's inside a nil embedded pointer
		field, err := v.FieldByIndexErr(f.Index)
		return err != nil || isNilElem(field)
	})
}

func (c *cmp) push(name string) {
	c.buff = append(c.buff, name)
}

func (c *cmp) pop() {
	if len(c.buff) > 0 {
		c.buff = c.buff[0 : len(c.buff)-1]
	}
}

func (c *cmp) saveDiff(aval, bval any) {
	if len(c.buff) > 0 {
		varName := strings.Join(c.buff, ".")
		c.diff = append(c.diff, fmt.Sprintf("%s: %v != %v", varName, aval, bval))
	} else {
		c.diff = append(c.diff, fmt.Sprintf("%v != %v", aval, bval))
	}
}

func (c *cmp) cmpMapValueCounts(am, bm map[any]int, a2b bool) {
	for v := range am {
		if len(c.diff) >= MaxDiff {
			return
		}
		aCount, _ := am[v]
		bCount, _ := bm[v]

		if aCount != bCount {
			c.push(fmt.Sprintf("(unordered) slice[]=%v: value count", v))
			if a2b {
				c.saveDiff(fmt.Sprintf("%d", aCount), fmt.Sprintf("%d", bCount))
			} else {
				c.saveDiff(fmt.Sprintf("%d", bCount), fmt.Sprintf("%d", aCount))
			}
			c.pop()
		}
		delete(am, v)
		delete(bm, v)
	}
}

func (c *cmp) logError(err error) {
	if c.conf.logErrors {
		log.Println(err)
	}
}
