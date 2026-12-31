// Package deep provides function deep.Equal which is like reflect.DeepEqual
// but returns a list of differences. This is helpful when comparing complex
// types like structures and maps.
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

	// ErrNotHandled was logged when a primitive Go kind was not handled.
	// Every reflect.Kind is handled now, so it is retained only for API
	// compatibility.
	ErrNotHandled = errors.New("cannot compare the reflect.Kind")
)

const (
	// FLAG_NONE is a placeholder for default Equal behavior. You don't have to
	// pass it to Equal; if you do, it does nothing.
	FLAG_NONE byte = iota

	// FLAG_IGNORE_SLICE_ORDER causes Equal to ignore slice order so that
	// []int{1, 2} and []int{2, 1} are equal. Values of any type are supported and
	// compared the same as when order is not ignored. But values that are not
	// simple scalars, like structs and pointers, can be slow to compare in large
	// slices because each value might be compared to every other value.
	FLAG_IGNORE_SLICE_ORDER
)

// referenceVisit identifies a pair on the current comparison path. Tracking
// pairs rather than individual pointers preserves comparisons of shared nodes.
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
	ignoreDiff  bool // see isEqual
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

// typedNilString preserves the dynamic type without calling Interface on an
// unexported field. Non-nil values keep their existing diagnostics.
func typedNilString(v reflect.Value) (string, bool) {
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Ptr, reflect.Slice, reflect.UnsafePointer:
		if v.IsZero() {
			return fmt.Sprintf("(%s)(nil)", v.Type()), true
		}
	}
	return "", false
}

// qualifiedTypeName includes the import path even when a named type is
// wrapped in an unnamed type such as []*T. Stop at named types, which can
// refer back to themselves.
func qualifiedTypeName(t reflect.Type) string {
	if t.PkgPath() != "" {
		return t.PkgPath() + "." + t.Name()
	}
	switch t.Kind() {
	case reflect.Pointer:
		return "*" + qualifiedTypeName(t.Elem())
	case reflect.Slice:
		return "[]" + qualifiedTypeName(t.Elem())
	case reflect.Array:
		return fmt.Sprintf("[%d]%s", t.Len(), qualifiedTypeName(t.Elem()))
	case reflect.Map:
		return "map[" + qualifiedTypeName(t.Key()) + "]" + qualifiedTypeName(t.Elem())
	case reflect.Chan:
		elem := qualifiedTypeName(t.Elem())
		// Without parentheses, chan <-chan T would mean chan<- chan T.
		if t.ChanDir() == reflect.BothDir && strings.HasPrefix(elem, "<-chan ") {
			return "chan (" + elem + ")"
		}
		return t.ChanDir().String() + " " + elem
	default:
		return t.String()
	}
}

func (c *cmp) equalFloat(a, b float64) bool {
	if a == b {
		return true
	}

	// Round to FloatPrecision decimal places, as for issue 30. Formatting
	// keeps the sign even when both values round to zero (e.g. -0.00 and 0.00).
	x := fmt.Sprintf(c.floatFormat, a)
	y := fmt.Sprintf(c.floatFormat, b)
	return x == y || (strings.Trim(x, "-0.") == "" && strings.Trim(y, "-0.") == "")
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
		// Distinct types can print identically (#39). Pointers and containers
		// have no name of their own, so also check the displayed type.
		if aType.String() == bType.String() || (aType.Name() != "" && aType.Name() == bType.Name()) {
			c.saveDiff(qualifiedTypeName(aType), qualifiedTypeName(bType))
		} else {
			c.saveDiff(aType, bType)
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
		aString := a.MethodByName("Error").Call(nil)[0].String()
		bString := b.MethodByName("Error").Call(nil)[0].String()
		if aString != bString {
			c.saveDiff(aString, bString)
		}
		return
	}

	// A repeated reference pair closes a cycle already being compared.
	// Remove it on return so shared nodes still report differences on every
	// acyclic path.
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

	if equal := c.conf.equalFuncs[aType]; equal != nil &&
		a.CanInterface() && b.CanInterface() && !isNilElem(a) && !isNilElem(b) {
		if !equal(a.Interface(), b.Interface()) {
			c.saveDiff(diffValue(a), diffValue(b))
		}
		return
	}

	// Dereference pointers and interface{}
	if aElem || bElem {
		if aElem {
			a = a.Elem()
		}
		if bElem {
			b = b.Elem()
		}
		// A nil interface has no concrete type. Only substitute a zero
		// when comparing pointers, including pointers held in interfaces.
		comparePointers := aKind == reflect.Pointer || a.Kind() == reflect.Pointer || b.Kind() == reflect.Pointer
		if c.conf.nilPointersAreZero && comparePointers && !a.IsValid() && b.IsValid() {
			a = reflect.Zero(b.Type())
		}
		if c.conf.nilPointersAreZero && comparePointers && !b.IsValid() && a.IsValid() {
			b = reflect.Zero(a.Type())
		}
		// A nil interface and an interface containing a typed nil differ,
		// just like at the root. Preserve the recursion limit and only
		// customize the diagnostic when the other value is actually nil.
		if aKind == reflect.Interface && (c.conf.maxDepth == 0 || uint(level+1) <= c.conf.maxDepth) {
			if !a.IsValid() {
				if typedNil, ok := typedNilString(b); ok {
					c.saveDiff("<nil>", typedNil)
					return
				}
			} else if !b.IsValid() {
				if typedNil, ok := typedNilString(a); ok {
					c.saveDiff(typedNil, "<nil>")
					return
				}
			}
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

		// Equal if same underlying pointer and same length, the latter handles
		//   foo := []int{1, 2, 3, 4}
		//   a := foo[0:2] // == {1,2}
		//   b := foo[0:4] // == {1,2,3,4}
		// a and b have the same pointer (&foo[0]) but different lengths, so they're
		// not equal.
		aLen := a.Len()
		bLen := b.Len()
		if a.Pointer() == b.Pointer() && aLen == bLen {
			return
		}

		if c.conf.ignoreSliceOrder {
			c.compareSlicesUnordered(a, b, level)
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
		if !c.equalFloat(a.Float(), b.Float()) {
			c.saveDiff(a.Float(), b.Float())
		}
	case reflect.Complex64, reflect.Complex128:
		aval, bval := a.Complex(), b.Complex()
		if !c.equalFloat(real(aval), real(bval)) || !c.equalFloat(imag(aval), imag(bval)) {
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
	case reflect.Chan, reflect.UnsafePointer:
		// Channels and unsafe pointers compare by identity, as in
		// reflect.DeepEqual; there is no pointee to recurse into.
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
	}
	// No default: the switch above handles every reflect.Kind that can
	// reach it (Invalid, Pointer, and Interface return earlier).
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

func (c *cmp) push(name string) {
	c.buff = append(c.buff, name)
}

func (c *cmp) pop() {
	if len(c.buff) > 0 {
		c.buff = c.buff[0 : len(c.buff)-1]
	}
}

func (c *cmp) saveDiff(aval, bval any) {
	if c.ignoreDiff {
		// Only the number of diffs matters, so don't format values, which is
		// slow and recurses forever if a value contains itself
		c.diff = append(c.diff, "")
		return
	}
	aval = safeDiffValue(aval)
	bval = safeDiffValue(bval)
	if len(c.buff) > 0 {
		varName := strings.Join(c.buff, ".")
		c.diff = append(c.diff, fmt.Sprintf("%s: %v != %v", varName, aval, bval))
	} else {
		c.diff = append(c.diff, fmt.Sprintf("%v != %v", aval, bval))
	}
}

// safeDiffValue replaces a cyclic map or slice with its type because fmt
// would recurse forever formatting it.
func safeDiffValue(v any) any {
	rv, ok := v.(reflect.Value)
	if !ok {
		rv = reflect.ValueOf(v)
	}
	if rv.Kind() == reflect.Interface && !rv.IsNil() {
		rv = rv.Elem()
	}
	if hasCycle(rv, map[sliceOrMap]bool{}) {
		return fmt.Sprintf("<%s>", rv.Type())
	}
	return v
}

// sliceValue is a value in a slice compared by compareSlicesUnordered, and
// the number of times it occurs in each slice.
type sliceValue struct {
	v      reflect.Value // as in the slice, so maybe an interface
	aCount int
	bCount int
	scalar bool
}

// sliceValuePair identifies a pairing of a value from slice a with a
// value from slice b in compareSlicesUnordered.
type sliceValuePair struct{ v, bv *sliceValue }

// findAugmentingMatch tries to match v (a value from slice a that still
// needs a match) to a value in bValues, reassigning earlier matches to
// other b values when that frees a pairing. It returns true if v got
// one more match. visited prevents revisiting b values on one search
// path; matched records how many occurrences of each pairing are
// currently matched, and equal reports (cached) deep equality.
func findAugmentingMatch(
	v *sliceValue,
	values, bValues []*sliceValue,
	matched map[sliceValuePair]int,
	equal func(v, bv *sliceValue) bool,
	visited map[*sliceValue]bool,
) bool {
	for _, bv := range bValues {
		if visited[bv] || !equal(v, bv) {
			continue
		}
		visited[bv] = true
		if bv.aCount < bv.bCount {
			matched[sliceValuePair{v, bv}]++
			v.bCount++
			bv.aCount++
			return true
		}
		// bv is fully matched; try to move one of its matches to
		// another b value so v can take its place.
		for _, u := range values {
			if u == v || matched[sliceValuePair{u, bv}] == 0 {
				continue
			}
			matched[sliceValuePair{u, bv}]--
			u.bCount--
			bv.aCount--
			if findAugmentingMatch(u, values, bValues, matched, equal, visited) {
				matched[sliceValuePair{v, bv}]++
				v.bCount++
				bv.aCount++
				return true
			}
			matched[sliceValuePair{u, bv}]++
			u.bCount++
			bv.aCount++
		}
	}
	return false
}

// compareSlicesUnordered compares slices a and b by value and value count,
// ignoring order. Values that are equal by == are matched first by using
// them as map keys, which is fast. But values can be equal without being ==
// (e.g. pointers to equal structs) and some cannot be map keys (e.g. maps
// and slices). So the remaining values are matched by comparing each one in
// a to each one in b.
//
// Read ignore-slice-order.md for a detailed explanation.
func (c *cmp) compareSlicesUnordered(a, b reflect.Value, level int) {
	elem := func(v reflect.Value) reflect.Value {
		if v.Kind() == reflect.Interface && !v.IsNil() {
			return v.Elem()
		}
		return v
	}

	// One entry per unique value if it can be a map key, else one entry per
	// occurrence because there's no key to find an existing entry. In order
	// seen so diffs are deterministic.
	var values []*sliceValue
	seen := map[any]*sliceValue{}
	get := func(v reflect.Value) (u *sliceValue) {
		// Check the value, not its type, because a comparable type like
		// struct{ V any } is not comparable if V is a slice. And values
		// from unexported fields cannot be map keys because Interface panics.
		if v.CanInterface() && v.Comparable() {
			// v can be a map key; return early if already seen
			if u = seen[v.Interface()]; u != nil {
				return u
			}
			// First time seeing v; save it to map and to values (below)
			// A custom comparison on the element or its concrete value
			// can match values that differ under ==.
			value := elem(v)
			u = &sliceValue{
				v: v,
				scalar: isScalar(value) && c.conf.equalFuncs[v.Type()] == nil &&
					c.conf.equalFuncs[value.Type()] == nil,
			}
			seen[v.Interface()] = u
		} else {
			u = &sliceValue{v: v} // v can't be a map key, save to values
		}
		values = append(values, u)
		return
	}

	// Count values. Map keys are compared by ==, so this also matches values
	// that are ==: they have the same entry, and it has aCount == bCount if
	// the value occurs the same number of times in both slices.
	for i := range a.Len() {
		get(a.Index(i)).aCount++
	}
	for i := range b.Len() {
		get(b.Index(i)).bCount++
	}

	// Match remaining values that aren't scalar. Scalars excluded because
	// the map already matched them: equal scalars have the same entry, and
	// a scalar never equals a non-scalar. So when bCount > aCount, it's a
	// non-scalar `b` value that may or may not have an equal value in `a`.
	var bValues []*sliceValue
	for _, u := range values {
		if u.bCount > u.aCount && !u.scalar {
			bValues = append(bValues, u)
		}
	}

	// matched records how many occurrences of a value from a were matched
	// to a value from b, so a match can be reassigned below. Equality
	// results are cached because reassignment may ask about a pair again.
	matched := map[sliceValuePair]int{}
	checked := map[sliceValuePair]bool{}
	equal := func(v, bv *sliceValue) bool {
		pair := sliceValuePair{v, bv}
		if eq, ok := checked[pair]; ok {
			return eq
		}
		eq := c.isEqual(v.v, bv.v, level+1)
		checked[pair] = eq
		return eq
	}

	// Compare each non-scalar value v to each non-scalar value from b
	for _, v := range values {
		// Value already matched, or b has more of it
		if v.scalar || v.aCount <= v.bCount {
			continue
		}
		for _, bv := range bValues {
			// bv already matched by a previous v. Not needed for correctness
			// but avoids needless recheck of these values that were already
			// found equal, i.e. instead of removing equal vals from the lists
			// they're skipped over like this in loop iterations.
			if bv.aCount == bv.bCount {
				continue
			}

			// Deeply compare v and bv. If they're different types (and they
			// can be, e.g. []any), isEqual returns quickly.
			if equal(v, bv) {
				// v and bv are equal but have different entries, so v also
				// occurs in b, and bv also occurs in a. Match as many as both
				// have left; any more is a diff (or matches another entry).
				aLeft := v.aCount - v.bCount
				bLeft := bv.bCount - bv.aCount
				n := min(aLeft, bLeft)
				matched[sliceValuePair{v, bv}] += n
				v.bCount += n
				bv.aCount += n
				if v.aCount == v.bCount {
					break // all of v matched; break bValues, next v
				}
			}
		}
	}

	// The greedy matching above can leave a value unmatched even though a
	// complete pairing exists, when equality is not transitive (for
	// example, an Equal method that allows a tolerance): v may take the
	// only b value that a later value can match, while v could have
	// matched another. Look for an augmenting path for each value still
	// unmatched, reassigning earlier matches when that frees a pairing.
	for _, v := range values {
		for !v.scalar && v.aCount > v.bCount &&
			findAugmentingMatch(v, values, bValues, matched, equal, map[*sliceValue]bool{}) {
		}
	}

	// Values that still don't have equal counts are diffs
	for _, u := range values {
		if u.aCount == u.bCount {
			continue
		}
		v := elem(u.v)
		var val any = v
		if hasCycle(v, map[sliceOrMap]bool{}) {
			val = fmt.Sprintf("<%s>", v.Type()) // fmt would recurse forever
		}
		c.push(fmt.Sprintf("(unordered) slice[]=%v: value count", val))
		c.saveDiff(u.aCount, u.bCount)
		c.pop()
		if uint(len(c.diff)) >= c.conf.maxDiff {
			break
		}
	}
}

// isEqual returns true if a and b are deeply equal without saving diffs in c.
// It stops comparing and returns false on the first diff because it determines
// only equality, not diffs. This is used by compareSlicesUnordered to compare
// slice value pairs.
func (c *cmp) isEqual(a, b reflect.Value, level int) bool {
	c2 := &cmp{
		conf:        c.conf, // copy
		floatFormat: c.floatFormat,
		active:      c.active, // shared to detect cycles
		ignoreDiff:  true,     // need only count, not actual diffs
	}
	c2.conf.maxDiff = 1 // stop at first diff
	c2.conf.logErrors = false
	c2.equals(a, b, level)
	return c2.diff == nil
}

// isScalar returns true of v is a scalar value that can be compared with ==.
// Floats, although scalar, are not because of float precision, and neither
// are types methods because of Equal. A nil interface is scalar because
// there's no value to cmopare. (NilPointersAreZero applies only to pointers.)
func isScalar(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Interface:
		return v.IsNil()
	case reflect.Bool, reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return v.NumMethod() == 0
	}
	return false
}

// diffValue avoids infinite recursion when fmt prints a self-referential value.
func diffValue(v reflect.Value) any {
	if hasCycle(v, map[sliceOrMap]bool{}) {
		return fmt.Sprintf("<%s>", v.Type())
	}
	return v
}

// sliceOrMap identifies a slice or map on the current path in hasCycle.
type sliceOrMap struct {
	ptr uintptr
	len int
}

// hasCycle reports whether v is or has a slice or map that contains itself.
// Pointers are not followed because fmt prints nested pointers as addresses.
func hasCycle(v reflect.Value, active map[sliceOrMap]bool) bool {
	switch v.Kind() {
	case reflect.Slice, reflect.Map:
		id := sliceOrMap{v.Pointer(), v.Len()}
		if v.Len() == 0 {
			return false
		}
		if active[id] {
			return true
		}
		active[id] = true
		defer delete(active, id)
	}

	switch v.Kind() {
	case reflect.Interface:
		return hasCycle(v.Elem(), active)
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			if hasCycle(v.Index(i), active) {
				return true
			}
		}
	case reflect.Map:
		for entries := v.MapRange(); entries.Next(); {
			if hasCycle(entries.Value(), active) {
				return true
			}
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if hasCycle(v.Field(i), active) {
				return true
			}
		}
	}
	return false
}

func (c *cmp) logError(err error) {
	if c.conf.logErrors {
		log.Println(err)
	}
}
