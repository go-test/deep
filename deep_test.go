package deep_test

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/go-test/deep"
	v1 "github.com/go-test/deep/test/v1"
	v2 "github.com/go-test/deep/test/v2"
)

func TestString(t *testing.T) {
	diff := deep.Equal("foo", "foo")
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	diff = deep.Equal("foo", "bar")
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "foo != bar" {
		t.Error("wrong diff:", diff[0])
	}
}

func TestFloat(t *testing.T) {
	diff := deep.Equal(1.1, 1.1)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	diff = deep.Equal(1.1234561, 1.1234562)
	if diff == nil {
		t.Error("no diff")
	}

	defaultFloatPrecision := deep.FloatPrecision
	deep.FloatPrecision = 6
	defer func() { deep.FloatPrecision = defaultFloatPrecision }()

	diff = deep.Equal(1.1234561, 1.1234562)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	diff = deep.Equal(1.123456, 1.123457)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "1.123456 != 1.123457" {
		t.Error("wrong diff:", diff[0])
	}
}

func TestInt(t *testing.T) {
	diff := deep.Equal(1, 1)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	diff = deep.Equal(1, 2)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "1 != 2" {
		t.Error("wrong diff:", diff[0])
	}
}

func TestUint(t *testing.T) {
	diff := deep.Equal(uint(2), uint(2))
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	diff = deep.Equal(uint(2), uint(3))
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "2 != 3" {
		t.Error("wrong diff:", diff[0])
	}
}

func TestUintptr(t *testing.T) {
	if diff := deep.Equal(uintptr(1), uintptr(2)); len(diff) != 1 || diff[0] != "1 != 2" {
		t.Fatalf("different uintptr values: %v", diff)
	}
	if diff := deep.Equal(uintptr(2), uintptr(2)); diff != nil {
		t.Fatalf("equal uintptr values: %v", diff)
	}
}

func TestUintptrStructField(t *testing.T) {
	type value struct{ Handle uintptr }
	if diff := deep.Equal(value{1}, value{2}); len(diff) != 1 || diff[0] != "Handle: 1 != 2" {
		t.Fatalf("different uintptr fields: %v", diff)
	}
}

func TestComplex(t *testing.T) {
	if diff := deep.Equal(complex128(1+2i), complex128(1+2i)); diff != nil {
		t.Error("should be equal:", diff)
	}
	if diff := deep.Equal(complex128(1+2i), complex128(3+2i)); len(diff) != 1 || diff[0] != "(1+2i) != (3+2i)" {
		t.Error("different real parts:", diff)
	}
	if diff := deep.Equal(complex64(1+2i), complex64(1+5i)); len(diff) != 1 || diff[0] != "(1+2i) != (1+5i)" {
		t.Error("different imaginary parts:", diff)
	}

	type signal struct{ Phase complex128 }
	if diff := deep.Equal(signal{1 + 2i}, signal{1 - 2i}); len(diff) != 1 || diff[0] != "Phase: (1+2i) != (1-2i)" {
		t.Error("different struct fields:", diff)
	}

	negativeZero := math.Copysign(0, -1)
	if diff := deep.Equal(complex(0, 0), complex(negativeZero, negativeZero)); diff != nil {
		t.Error("positive and negative zero parts should be equal:", diff)
	}

	defaultFloatPrecision := deep.FloatPrecision
	deep.FloatPrecision = 6
	defer func() { deep.FloatPrecision = defaultFloatPrecision }()
	if diff := deep.Equal(complex(1.1234561, 1.1234561), complex(1.1234562, 1.1234562)); diff != nil {
		t.Error("parts equal at FloatPrecision should be equal:", diff)
	}
}

func TestBool(t *testing.T) {
	diff := deep.Equal(true, true)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	diff = deep.Equal(false, false)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	diff = deep.Equal(true, false)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "true != false" { // unless you're fipar
		t.Error("wrong diff:", diff[0])
	}
}

func TestTypeMismatch(t *testing.T) {
	type T1 int // same type kind (int)
	type T2 int // but different type
	var t1 T1 = 1
	var t2 T2 = 1
	diff := deep.Equal(t1, t2)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "deep_test.T1 != deep_test.T2" {
		t.Error("wrong diff:", diff[0])
	}

	// Same pkg name but different full paths
	// https://github.com/go-test/deep/issues/39
	err1 := v1.Error{}
	err2 := v2.Error{}
	diff = deep.Equal(err1, err2)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "github.com/go-test/deep/test/v1.Error != github.com/go-test/deep/test/v2.Error" {
		t.Error("wrong diff:", diff[0])
	}
}

func TestWrappedTypeMismatch(t *testing.T) {
	const v1Name = "github.com/go-test/deep/test/v1.Error"
	const v2Name = "github.com/go-test/deep/test/v2.Error"
	for _, tc := range []struct {
		a, b any
		want string
	}{
		{(*v1.Error)(nil), (*v2.Error)(nil), "*" + v1Name + " != *" + v2Name},
		{[]v1.Error{}, []v2.Error{}, "[]" + v1Name + " != []" + v2Name},
		{[2]*v1.Error{}, [2]*v2.Error{}, "[2]*" + v1Name + " != [2]*" + v2Name},
		{map[string]v1.Error{}, map[string]v2.Error{}, "map[string]" + v1Name + " != map[string]" + v2Name},
		{map[v1.Error]int{}, map[v2.Error]int{}, "map[" + v1Name + "]int != map[" + v2Name + "]int"},
		{(chan v1.Error)(nil), (chan v2.Error)(nil), "chan " + v1Name + " != chan " + v2Name},
		{(<-chan v1.Error)(nil), (<-chan v2.Error)(nil), "<-chan " + v1Name + " != <-chan " + v2Name},
		{(chan<- v1.Error)(nil), (chan<- v2.Error)(nil), "chan<- " + v1Name + " != chan<- " + v2Name},
		{
			(chan (<-chan v1.Error))(nil), (chan (<-chan v2.Error))(nil),
			"chan (<-chan " + v1Name + ") != chan (<-chan " + v2Name + ")",
		},
		{[]v1.Error{}, []int{}, "[]deeptest.Error != []int"},
	} {
		if got := deep.Equal(tc.a, tc.b); !reflect.DeepEqual(got, []string{tc.want}) {
			t.Errorf("Equal(%T, %T) = %q, want %q", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestKindMismatch(t *testing.T) {
	deep.LogErrors = true

	var x int = 100
	var y float64 = 100
	diff := deep.Equal(x, y)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "int != float64" {
		t.Error("wrong diff:", diff[0])
	}

	deep.LogErrors = false
}

func TestDeepRecursion(t *testing.T) {
	deep.MaxDepth = 2
	defer func() { deep.MaxDepth = 10 }()

	type s3 struct {
		S int
	}
	type s2 struct {
		S s3
	}
	type s1 struct {
		S s2
	}
	foo := map[string]s1{
		"foo": { // 1
			S: s2{ // 2
				S: s3{ // 3
					S: 42, // 4
				},
			},
		},
	}
	bar := map[string]s1{
		"foo": {
			S: s2{
				S: s3{
					S: 100,
				},
			},
		},
	}
	// No diffs because MaxDepth=2 prevents seeing the diff at 3rd level down
	diff := deep.Equal(foo, bar)
	if diff != nil {
		t.Errorf("got %d diffs, expected none: %v", len(diff), diff)
	}

	defaultMaxDepth := deep.MaxDepth
	deep.MaxDepth = 4
	defer func() { deep.MaxDepth = defaultMaxDepth }()

	diff = deep.Equal(foo, bar)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "map[foo].S.S.S: 42 != 100" {
		t.Error("wrong diff:", diff[0])
	}
}

func TestMaxDiff(t *testing.T) {
	a := []int{1, 2, 3, 4, 5, 6, 7}
	b := []int{0, 0, 0, 0, 0, 0, 0}

	defaultMaxDiff := deep.MaxDiff
	deep.MaxDiff = 3
	defer func() { deep.MaxDiff = defaultMaxDiff }()

	diff := deep.Equal(a, b)
	if diff == nil {
		t.Fatal("no diffs")
	}
	if len(diff) != deep.MaxDiff {
		t.Errorf("got %d diffs, expected %d", len(diff), deep.MaxDiff)
	}

	defaultCompareUnexportedFields := deep.CompareUnexportedFields
	deep.CompareUnexportedFields = true
	defer func() { deep.CompareUnexportedFields = defaultCompareUnexportedFields }()
	type fiveFields struct {
		a int // unexported fields require ^
		b int
		c int
		d int
		e int
	}
	t1 := fiveFields{1, 2, 3, 4, 5}
	t2 := fiveFields{0, 0, 0, 0, 0}
	diff = deep.Equal(t1, t2)
	if diff == nil {
		t.Fatal("no diffs")
	}
	if len(diff) != deep.MaxDiff {
		t.Errorf("got %d diffs, expected %d", len(diff), deep.MaxDiff)
	}

	// Same keys, too many diffs
	m1 := map[int]int{
		1: 1,
		2: 2,
		3: 3,
		4: 4,
		5: 5,
	}
	m2 := map[int]int{
		1: 0,
		2: 0,
		3: 0,
		4: 0,
		5: 0,
	}
	diff = deep.Equal(m1, m2)
	if diff == nil {
		t.Fatal("no diffs")
	}
	if len(diff) != deep.MaxDiff {
		t.Log(diff)
		t.Errorf("got %d diffs, expected %d", len(diff), deep.MaxDiff)
	}

	// Too many missing keys
	m1 = map[int]int{
		1: 1,
		2: 2,
	}
	m2 = map[int]int{
		1: 1,
		2: 2,
		3: 0,
		4: 0,
		5: 0,
		6: 0,
		7: 0,
	}
	diff = deep.Equal(m1, m2)
	if diff == nil {
		t.Fatal("no diffs")
	}
	if len(diff) != deep.MaxDiff {
		t.Log(diff)
		t.Errorf("got %d diffs, expected %d", len(diff), deep.MaxDiff)
	}
}

func TestChannelIdentity(t *testing.T) {
	channel := make(chan int)
	for _, tc := range []struct {
		name     string
		a, b     chan int
		wantDiff int
	}{
		{name: "both nil"},
		{name: "same channel", a: channel, b: channel},
		{name: "distinct channels", a: channel, b: make(chan int), wantDiff: 1},
		{name: "nil and non-nil", b: channel, wantDiff: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			type record struct{ Updates chan int }
			if diff := deep.Equal(record{tc.a}, record{tc.b}); len(diff) != tc.wantDiff {
				t.Errorf("got %d differences %v, want %d", len(diff), diff, tc.wantDiff)
			}
		})
	}
}

func TestUnsafePointer(t *testing.T) {
	// Unsafe pointers compare by identity, like channels and
	// reflect.DeepEqual: only the same address (or both nil) is equal.
	x, y := 1, 2
	px, py := unsafe.Pointer(&x), unsafe.Pointer(&y)
	for _, tc := range []struct {
		name     string
		a, b     unsafe.Pointer
		wantDiff int
	}{
		{name: "both nil"},
		{name: "same pointer", a: px, b: px},
		{name: "distinct pointers", a: px, b: py, wantDiff: 1},
		{name: "nil and non-nil", b: px, wantDiff: 1},
		{name: "non-nil and nil", a: px, wantDiff: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if diff := deep.Equal(tc.a, tc.b); len(diff) != tc.wantDiff {
				t.Errorf("got %d differences %v, want %d", len(diff), diff, tc.wantDiff)
			}
			type record struct{ Ptr unsafe.Pointer }
			if diff := deep.Equal(record{tc.a}, record{tc.b}); len(diff) != tc.wantDiff {
				t.Errorf("struct field: got %d differences %v, want %d", len(diff), diff, tc.wantDiff)
			}
		})
	}

	// A named unsafe pointer type and an unexported field compare the same way.
	type ptr unsafe.Pointer
	if diff := deep.Equal(ptr(px), ptr(py)); len(diff) != 1 {
		t.Errorf("named type: got %d differences %v, want 1", len(diff), diff)
	}
	type hidden struct{ ptr unsafe.Pointer }
	deep.CompareUnexportedFields = true
	defer func() { deep.CompareUnexportedFields = false }()
	if diff := deep.Equal(hidden{px}, hidden{py}); len(diff) != 1 {
		t.Errorf("unexported field: got %d differences %v, want 1", len(diff), diff)
	}
	if diff := deep.Equal(hidden{px}, hidden{px}); len(diff) != 0 {
		t.Errorf("unexported field same pointer: got %d differences %v, want 0", len(diff), diff)
	}
}

func TestStruct(t *testing.T) {
	type s1 struct {
		id     int
		Name   string
		Number int
	}
	sa := s1{
		id:     1,
		Name:   "foo",
		Number: 2,
	}
	sb := sa
	diff := deep.Equal(sa, sb)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	sb.Name = "bar"
	diff = deep.Equal(sa, sb)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "Name: foo != bar" {
		t.Error("wrong diff:", diff[0])
	}

	sb.Number = 22
	diff = deep.Equal(sa, sb)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 2 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "Name: foo != bar" {
		t.Error("wrong diff:", diff[0])
	}
	if diff[1] != "Number: 2 != 22" {
		t.Error("wrong diff:", diff[1])
	}

	sb.id = 11
	diff = deep.Equal(sa, sb)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 2 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "Name: foo != bar" {
		t.Error("wrong diff:", diff[0])
	}
	if diff[1] != "Number: 2 != 22" {
		t.Error("wrong diff:", diff[1])
	}
}

func TestStructWithTags(t *testing.T) {
	type s1 struct {
		same                    int
		modified                int
		sameIgnored             int `deep:"-"`
		modifiedIgnored         int `deep:"-"`
		ExportedSame            int
		ExportedModified        int
		ExportedSameIgnored     int `deep:"-"`
		ExportedModifiedIgnored int `deep:"-"`
	}
	type s2 struct {
		s1
		same                    int
		modified                int
		sameIgnored             int `deep:"-"`
		modifiedIgnored         int `deep:"-"`
		ExportedSame            int
		ExportedModified        int
		ExportedSameIgnored     int `deep:"-"`
		ExportedModifiedIgnored int `deep:"-"`
		recurseInline           s1
		recursePtr              *s2
	}
	sa := s2{
		s1: s1{
			same:                    0,
			modified:                1,
			sameIgnored:             2,
			modifiedIgnored:         3,
			ExportedSame:            4,
			ExportedModified:        5,
			ExportedSameIgnored:     6,
			ExportedModifiedIgnored: 7,
		},
		same:                    0,
		modified:                1,
		sameIgnored:             2,
		modifiedIgnored:         3,
		ExportedSame:            4,
		ExportedModified:        5,
		ExportedSameIgnored:     6,
		ExportedModifiedIgnored: 7,
		recurseInline: s1{
			same:                    0,
			modified:                1,
			sameIgnored:             2,
			modifiedIgnored:         3,
			ExportedSame:            4,
			ExportedModified:        5,
			ExportedSameIgnored:     6,
			ExportedModifiedIgnored: 7,
		},
		recursePtr: &s2{
			same:                    0,
			modified:                1,
			sameIgnored:             2,
			modifiedIgnored:         3,
			ExportedSame:            4,
			ExportedModified:        5,
			ExportedSameIgnored:     6,
			ExportedModifiedIgnored: 7,
		},
	}
	sb := s2{
		s1: s1{
			same:                    0,
			modified:                10,
			sameIgnored:             2,
			modifiedIgnored:         30,
			ExportedSame:            4,
			ExportedModified:        50,
			ExportedSameIgnored:     6,
			ExportedModifiedIgnored: 70,
		},
		same:                    0,
		modified:                10,
		sameIgnored:             2,
		modifiedIgnored:         30,
		ExportedSame:            4,
		ExportedModified:        50,
		ExportedSameIgnored:     6,
		ExportedModifiedIgnored: 70,
		recurseInline: s1{
			same:                    0,
			modified:                10,
			sameIgnored:             2,
			modifiedIgnored:         30,
			ExportedSame:            4,
			ExportedModified:        50,
			ExportedSameIgnored:     6,
			ExportedModifiedIgnored: 70,
		},
		recursePtr: &s2{
			same:                    0,
			modified:                10,
			sameIgnored:             2,
			modifiedIgnored:         30,
			ExportedSame:            4,
			ExportedModified:        50,
			ExportedSameIgnored:     6,
			ExportedModifiedIgnored: 70,
		},
	}

	orig := deep.CompareUnexportedFields
	deep.CompareUnexportedFields = true
	diff := deep.Equal(sa, sb)
	deep.CompareUnexportedFields = orig

	want := []string{
		"s1.modified: 1 != 10",
		"s1.ExportedModified: 5 != 50",
		"modified: 1 != 10",
		"ExportedModified: 5 != 50",
		"recurseInline.modified: 1 != 10",
		"recurseInline.ExportedModified: 5 != 50",
		"recursePtr.modified: 1 != 10",
		"recursePtr.ExportedModified: 5 != 50",
	}
	if !reflect.DeepEqual(want, diff) {
		t.Errorf("got %v, want %v", diff, want)
	}
}

func TestNestedStruct(t *testing.T) {
	type s2 struct {
		Nickname string
	}
	type s1 struct {
		Name  string
		Alias s2
	}
	sa := s1{
		Name:  "Robert",
		Alias: s2{Nickname: "Bob"},
	}
	sb := sa
	diff := deep.Equal(sa, sb)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	sb.Alias.Nickname = "Bobby"
	diff = deep.Equal(sa, sb)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "Alias.Nickname: Bob != Bobby" {
		t.Error("wrong diff:", diff[0])
	}
}

func TestMapNaNKeyDiff(t *testing.T) {
	withKey := map[float64]int{math.NaN(): 42}
	withoutKey := map[float64]int{}

	if got, want := deep.Equal(withKey, withoutKey), []string{"map[NaN]: 42 != <does not have key>"}; !reflect.DeepEqual(got, want) {
		t.Errorf("left-only key: got %v, want %v", got, want)
	}
	if got, want := deep.Equal(withoutKey, withKey), []string{"map[NaN]: <does not have key> != 42"}; !reflect.DeepEqual(got, want) {
		t.Errorf("right-only key: got %v, want %v", got, want)
	}
	if got := deep.Equal(withKey, withKey); got != nil {
		t.Errorf("same map: got unexpected diff %v", got)
	}
}

func TestMap(t *testing.T) {
	ma := map[string]int{
		"foo": 1,
		"bar": 2,
	}
	mb := map[string]int{
		"foo": 1,
		"bar": 2,
	}
	diff := deep.Equal(ma, mb)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	diff = deep.Equal(ma, ma)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	mb["foo"] = 111
	diff = deep.Equal(ma, mb)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "map[foo]: 1 != 111" {
		t.Error("wrong diff:", diff[0])
	}

	delete(mb, "foo")
	diff = deep.Equal(ma, mb)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "map[foo]: 1 != <does not have key>" {
		t.Error("wrong diff:", diff[0])
	}

	diff = deep.Equal(mb, ma)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "map[foo]: <does not have key> != 1" {
		t.Error("wrong diff:", diff[0])
	}

	var mc map[string]int
	diff = deep.Equal(ma, mc)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	// handle hash order randomness
	if diff[0] != "map[foo:1 bar:2] != <nil map>" && diff[0] != "map[bar:2 foo:1] != <nil map>" {
		t.Error("wrong diff:", diff[0])
	}

	diff = deep.Equal(mc, ma)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "<nil map> != map[foo:1 bar:2]" && diff[0] != "<nil map> != map[bar:2 foo:1]" {
		t.Error("wrong diff:", diff[0])
	}
}

func TestArray(t *testing.T) {
	a := [3]int{1, 2, 3}
	b := [3]int{1, 2, 3}

	diff := deep.Equal(a, b)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	diff = deep.Equal(a, a)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	b[2] = 333
	diff = deep.Equal(a, b)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "array[2]: 3 != 333" {
		t.Error("wrong diff:", diff[0])
	}

	c := [3]int{1, 2, 2}
	diff = deep.Equal(a, c)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "array[2]: 3 != 2" {
		t.Error("wrong diff:", diff[0])
	}

	var d [2]int
	diff = deep.Equal(a, d)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "[3]int != [2]int" {
		t.Error("wrong diff:", diff[0])
	}

	e := [12]int{}
	f := [12]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	diff = deep.Equal(e, f)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != deep.MaxDiff {
		t.Error("not enough diffs:", diff)
	}
	for i := 0; i < deep.MaxDiff; i++ {
		if diff[i] != fmt.Sprintf("array[%d]: 0 != %d", i+1, i+1) {
			t.Error("wrong diff:", diff[i])
		}
	}
}

func TestSlice(t *testing.T) {
	a := []int{1, 2, 3}
	b := []int{1, 2, 3}

	diff := deep.Equal(a, b)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	diff = deep.Equal(a, a)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	b[2] = 333
	diff = deep.Equal(a, b)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "slice[2]: 3 != 333" {
		t.Error("wrong diff:", diff[0])
	}

	b = b[0:2]
	diff = deep.Equal(a, b)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "slice[2]: 3 != <no value>" {
		t.Error("wrong diff:", diff[0])
	}

	diff = deep.Equal(b, a)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "slice[2]: <no value> != 3" {
		t.Error("wrong diff:", diff[0])
	}

	var c []int
	diff = deep.Equal(a, c)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "[1 2 3] != <nil slice>" {
		t.Error("wrong diff:", diff[0])
	}

	diff = deep.Equal(c, a)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "<nil slice> != [1 2 3]" {
		t.Error("wrong diff:", diff[0])
	}
}

func TestSiblingSlices(t *testing.T) {
	father := []int{1, 2, 3, 4}
	a := father[0:3]
	b := father[0:3]

	diff := deep.Equal(a, b)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}
	diff = deep.Equal(b, a)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	a = father[0:3]
	b = father[0:2]
	diff = deep.Equal(a, b)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "slice[2]: 3 != <no value>" {
		t.Error("wrong diff:", diff[0])
	}

	a = father[0:2]
	b = father[0:3]

	diff = deep.Equal(a, b)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "slice[2]: <no value> != 3" {
		t.Error("wrong diff:", diff[0])
	}

	a = father[0:2]
	b = father[2:4]

	diff = deep.Equal(a, b)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 2 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "slice[0]: 1 != 3" {
		t.Error("wrong diff:", diff[0])
	}
	if diff[1] != "slice[1]: 2 != 4" {
		t.Error("wrong diff:", diff[1])
	}

	a = father[0:0]
	b = father[1:1]

	diff = deep.Equal(a, b)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}
	diff = deep.Equal(b, a)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}
}

func TestEmptySlice(t *testing.T) {
	a := []int{1}
	b := []int{}
	var c []int

	// Non-empty is not equal to empty.
	diff := deep.Equal(a, b)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "slice[0]: 1 != <no value>" {
		t.Error("wrong diff:", diff[0])
	}

	// Empty is not equal to non-empty.
	diff = deep.Equal(b, a)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "slice[0]: <no value> != 1" {
		t.Error("wrong diff:", diff[0])
	}

	// Empty is not equal to nil.
	diff = deep.Equal(b, c)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "[] != <nil slice>" {
		t.Error("wrong diff:", diff[0])
	}

	// Nil is not equal to empty.
	diff = deep.Equal(c, b)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "<nil slice> != []" {
		t.Error("wrong diff:", diff[0])
	}
}

func TestNilSlicesAreEmpty(t *testing.T) {
	defaultNilSlicesAreEmpty := deep.NilSlicesAreEmpty
	deep.NilSlicesAreEmpty = true
	defer func() { deep.NilSlicesAreEmpty = defaultNilSlicesAreEmpty }()

	a := []int{1}
	b := []int{}
	var c []int

	// Empty is equal to nil.
	diff := deep.Equal(b, c)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	// Nil is equal to empty.
	diff = deep.Equal(c, b)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	// Non-empty is not equal to nil.
	diff = deep.Equal(a, c)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "[1] != <nil slice>" {
		t.Error("wrong diff:", diff[0])
	}

	// Nil is not equal to non-empty.
	diff = deep.Equal(c, a)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "<nil slice> != [1]" {
		t.Error("wrong diff:", diff[0])
	}

	// Non-empty is not equal to empty.
	diff = deep.Equal(a, b)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "slice[0]: 1 != <no value>" {
		t.Error("wrong diff:", diff[0])
	}

	// Empty is not equal to non-empty.
	diff = deep.Equal(b, a)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "slice[0]: <no value> != 1" {
		t.Error("wrong diff:", diff[0])
	}
}

func TestNilMapsAreEmpty(t *testing.T) {
	defaultNilMapsAreEmpty := deep.NilMapsAreEmpty
	deep.NilMapsAreEmpty = true
	defer func() { deep.NilMapsAreEmpty = defaultNilMapsAreEmpty }()

	a := map[int]int{1: 1}
	b := map[int]int{}
	var c map[int]int

	// Empty is equal to nil.
	diff := deep.Equal(b, c)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	// Nil is equal to empty.
	diff = deep.Equal(c, b)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	// Non-empty is not equal to nil.
	diff = deep.Equal(a, c)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "map[1:1] != <nil map>" {
		t.Error("wrong diff:", diff[0])
	}

	// Nil is not equal to non-empty.
	diff = deep.Equal(c, a)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "<nil map> != map[1:1]" {
		t.Error("wrong diff:", diff[0])
	}

	// Non-empty is not equal to empty.
	diff = deep.Equal(a, b)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "map[1]: 1 != <does not have key>" {
		t.Error("wrong diff:", diff[0])
	}

	// Empty is not equal to non-empty.
	diff = deep.Equal(b, a)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "map[1]: <does not have key> != 1" {
		t.Error("wrong diff:", diff[0])
	}
}

func TestNilInterface(t *testing.T) {
	type T struct{ i int }

	a := &T{i: 1}
	diff := deep.Equal(nil, a)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "<nil pointer> != &{1}" {
		t.Error("wrong diff:", diff[0])
	}

	diff = deep.Equal(a, nil)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "&{1} != <nil pointer>" {
		t.Error("wrong diff:", diff[0])
	}

	diff = deep.Equal(nil, nil)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}
}

func TestPointer(t *testing.T) {
	type T struct{ i int }

	a, b := &T{i: 1}, &T{i: 1}
	diff := deep.Equal(a, b)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	a, b = nil, &T{}
	diff = deep.Equal(a, b)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "<nil pointer> != deep_test.T" {
		t.Error("wrong diff:", diff[0])
	}

	a, b = &T{}, nil
	diff = deep.Equal(a, b)
	if diff == nil {
		t.Fatal("no diff")
	}
	if len(diff) != 1 {
		t.Error("too many diff:", diff)
	}
	if diff[0] != "deep_test.T != <nil pointer>" {
		t.Error("wrong diff:", diff[0])
	}

	a, b = nil, nil
	diff = deep.Equal(a, b)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}
}

func TestTime(t *testing.T) {
	// In an iterable kind (i.e. a struct)
	type sTime struct {
		T time.Time
	}
	now := time.Now()
	got := sTime{T: now}
	expect := sTime{T: now.Add(1 * time.Second)}
	diff := deep.Equal(got, expect)
	if len(diff) != 1 {
		t.Error("expected 1 diff:", diff)
	}

	// Directly
	a := now
	b := now
	diff = deep.Equal(a, b)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	// https://github.com/go-test/deep/issues/15
	type Time15 struct {
		time.Time
	}
	a15 := Time15{now}
	b15 := Time15{now}
	diff = deep.Equal(a15, b15)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	later := now.Add(1 * time.Second)
	b15 = Time15{later}
	diff = deep.Equal(a15, b15)
	if len(diff) != 1 {
		t.Errorf("got %d diffs, expected 1: %s", len(diff), diff)
	}

	// No diff in Equal should not affect diff of other fields (Foo)
	type Time17 struct {
		time.Time
		Foo int
	}
	a17 := Time17{Time: now, Foo: 1}
	b17 := Time17{Time: now, Foo: 2}
	diff = deep.Equal(a17, b17)
	if len(diff) != 1 {
		t.Errorf("got %d diffs, expected 1: %s", len(diff), diff)
	}
}

func TestTimeUnexported(t *testing.T) {
	// https://github.com/go-test/deep/issues/18
	// Can't call Call() on exported Value func
	defaultCompareUnexportedFields := deep.CompareUnexportedFields
	deep.CompareUnexportedFields = true
	defer func() { deep.CompareUnexportedFields = defaultCompareUnexportedFields }()

	now := time.Now()
	type hiddenTime struct {
		t time.Time
	}
	htA := &hiddenTime{t: now}
	htB := &hiddenTime{t: now}
	diff := deep.Equal(htA, htB)
	if len(diff) > 0 {
		t.Error("should be equal:", diff)
	}

	// This doesn't call time.Time.Equal(), it compares the unexported fields
	// in time.Time, causing a diff like:
	// [t.wall: 13740788835924462040 != 13740788836998203864 t.ext: 1447549 != 1001447549]
	later := now.Add(1 * time.Second)
	htC := &hiddenTime{t: later}
	diff = deep.Equal(htA, htC)

	expected := 1
	if _, ok := reflect.TypeOf(htA.t).FieldByName("ext"); ok {
		expected = 2
	}
	if len(diff) != expected {
		t.Errorf("got %d diffs, expected %d: %s", len(diff), expected, diff)
	}
}

func TestInterface(t *testing.T) {
	a := map[string]any{
		"foo": map[string]string{
			"bar": "a",
		},
	}
	b := map[string]any{
		"foo": map[string]string{
			"bar": "b",
		},
	}
	diff := deep.Equal(a, b)
	if len(diff) == 0 {
		t.Fatalf("expected 1 diff, got zero")
	}
	if len(diff) != 1 {
		t.Errorf("expected 1 diff, got %d: %s", len(diff), diff)
	}
}

func TestInterface2(t *testing.T) {
	defer func() {
		if val := recover(); val != nil {
			t.Fatalf("panic: %v", val)
		}
	}()

	a := map[string]any{
		"bar": 1,
	}
	b := map[string]any{
		"bar": 1.23,
	}
	diff := deep.Equal(a, b)
	if len(diff) == 0 {
		t.Fatalf("expected 1 diff, got zero")
	}
	if len(diff) != 1 {
		t.Errorf("expected 1 diff, got %d: %s", len(diff), diff)
	}
}

func TestInterface3(t *testing.T) {
	type Value struct{ int }
	a := map[string]any{
		"foo": &Value{},
	}
	b := map[string]any{
		"foo": 1.23,
	}
	diff := deep.Equal(a, b)
	if len(diff) == 0 {
		t.Fatalf("expected 1 diff, got zero")
	}

	if len(diff) != 1 {
		t.Errorf("expected 1 diff, got: %s", diff)
	}
}

func TestError(t *testing.T) {
	a := errors.New("it broke")
	b := errors.New("it broke")

	diff := deep.Equal(a, b)
	if len(diff) != 0 {
		t.Fatalf("expected zero diffs, got %d: %s", len(diff), diff)
	}

	b = errors.New("it fell apart")
	diff = deep.Equal(a, b)
	if len(diff) != 1 {
		t.Fatalf("expected 1 diff, got %d: %s", len(diff), diff)
	}
	if diff[0] != "it broke != it fell apart" {
		t.Errorf("got '%s', expected 'it broke != it fell apart'", diff[0])
	}

	// Both errors set
	type tWithError struct {
		Error error
	}
	t1 := tWithError{
		Error: a,
	}
	t2 := tWithError{
		Error: b,
	}
	diff = deep.Equal(t1, t2)
	if len(diff) != 1 {
		t.Fatalf("expected 1 diff, got %d: %s", len(diff), diff)
	}
	if diff[0] != "Error: it broke != it fell apart" {
		t.Errorf("got '%s', expected 'Error: it broke != it fell apart'", diff[0])
	}

	// Both errors nil
	t1 = tWithError{
		Error: nil,
	}
	t2 = tWithError{
		Error: nil,
	}
	diff = deep.Equal(t1, t2)
	if len(diff) != 0 {
		t.Log(diff)
		t.Fatalf("expected 0 diff, got %d: %s", len(diff), diff)
	}

	// One error is nil
	t1 = tWithError{
		Error: errors.New("foo"),
	}
	t2 = tWithError{
		Error: nil,
	}
	diff = deep.Equal(t1, t2)
	if len(diff) != 1 {
		t.Log(diff)
		t.Fatalf("expected 1 diff, got %d: %s", len(diff), diff)
	}
	if diff[0] != "Error: *errors.errorString != <nil pointer>" {
		t.Errorf("got '%s', expected 'Error: *errors.errorString != <nil pointer>'", diff[0])
	}
}

func TestErrorWithOtherFields(t *testing.T) {
	a := errors.New("it broke")
	b := errors.New("it fell apart")

	// Both errors set
	type tWithError struct {
		Error error
		Other string
	}
	t1 := tWithError{
		Error: a,
		Other: "ok",
	}
	t2 := tWithError{
		Error: b,
		Other: "ok",
	}
	diff := deep.Equal(t1, t2)
	if len(diff) != 1 {
		t.Fatalf("expected 1 diff, got %d: %s", len(diff), diff)
	}
	if diff[0] != "Error: it broke != it fell apart" {
		t.Errorf("got '%s', expected 'Error: it broke != it fell apart'", diff[0])
	}

	// Both errors nil
	t1 = tWithError{
		Error: nil,
		Other: "ok",
	}
	t2 = tWithError{
		Error: nil,
		Other: "ok",
	}
	diff = deep.Equal(t1, t2)
	if len(diff) != 0 {
		t.Log(diff)
		t.Fatalf("expected 0 diff, got %d: %s", len(diff), diff)
	}

	// Different Other value
	t1 = tWithError{
		Error: nil,
		Other: "ok",
	}
	t2 = tWithError{
		Error: nil,
		Other: "nope",
	}
	diff = deep.Equal(t1, t2)
	if len(diff) != 1 {
		t.Fatalf("expected 1 diff, got %d: %s", len(diff), diff)
	}
	if diff[0] != "Other: ok != nope" {
		t.Errorf("got '%s', expected 'Other: ok != nope'", diff[0])
	}

	// Different Other value, same error
	t1 = tWithError{
		Error: a,
		Other: "ok",
	}
	t2 = tWithError{
		Error: a,
		Other: "nope",
	}
	diff = deep.Equal(t1, t2)
	if len(diff) != 1 {
		t.Fatalf("expected 1 diff, got %d: %s", len(diff), diff)
	}
	if diff[0] != "Other: ok != nope" {
		t.Errorf("got '%s', expected 'Other: ok != nope'", diff[0])
	}
}

type primKindError string

func (e primKindError) Error() string {
	return string(e)
}

func TestErrorPrimitiveKind(t *testing.T) {
	// The primKindError type above is valid and used by Go, e.g.
	// url.EscapeError and url.InvalidHostError. Before fixing this bug
	// (https://github.com/go-test/deep/issues/31), we presumed a and b
	// were ptr or interface (and not nil), so a.Elem() worked. But when
	// a/b are primitive kinds, Elem() causes a panic.
	var err1 primKindError = "abc"
	var err2 primKindError = "abc"
	diff := deep.Equal(err1, err2)
	if len(diff) != 0 {
		t.Fatalf("expected zero diffs, got %d: %s", len(diff), diff)
	}

	err2 = "def"
	diff = deep.Equal(err1, err2)
	if len(diff) != 1 {
		t.Fatalf("expected 1 diff, got %d: %s", len(diff), diff)
	}
}

func TestErrorUnexported(t *testing.T) {
	// https://github.com/go-test/deep/issues/45
	type foo struct {
		bar error
	}
	defaultCompareUnexportedFields := deep.CompareUnexportedFields
	deep.CompareUnexportedFields = true
	defer func() { deep.CompareUnexportedFields = defaultCompareUnexportedFields }()
	e1 := foo{bar: fmt.Errorf("error")}
	e2 := foo{bar: fmt.Errorf("error")}
	deep.Equal(e1, e2)
}

func TestNil(t *testing.T) {
	type student struct {
		name string
		age  int
	}

	mark := student{"mark", 10}
	var someNilThing any = nil
	diff := deep.Equal(someNilThing, mark)
	if diff == nil {
		t.Error("Nil value to comparison should not be equal")
	}
	diff = deep.Equal(mark, someNilThing)
	if diff == nil {
		t.Error("Nil value to comparison should not be equal")
	}
	diff = deep.Equal(someNilThing, someNilThing)
	if diff != nil {
		t.Error("Nil value to comparison should not be equal")
	}
}

var testFunc = func() {}

func TestFunc(t *testing.T) {
	// https://github.com/go-test/deep/issues/46
	type TestStruct struct {
		Function func()
	}
	t1 := TestStruct{
		Function: testFunc,
	}
	t2 := TestStruct{
		Function: testFunc,
	}

	// CompareFunctions is off by default, so this should report no diff:
	diff := deep.Equal(t1, t2)
	if len(diff) != 0 {
		t.Fatalf("expected 0 diff when CompareFunctions=false, got %d: %s", len(diff), diff)
	}

	deep.CompareFunctions = true
	defer func() { deep.CompareFunctions = false }()

	// Two funcs are not equal (even if they're the same func)
	diff = deep.Equal(t1, t2)
	if len(diff) != 1 {
		t.Fatalf("expected 1 diff, got %d: %s", len(diff), diff)
	}
	if diff[0] != "Function: func != func" {
		t.Errorf("got '%s', expected 'Function: func != func'", diff[0])
	}

	// One func nil, the other set: not equal
	t1.Function = nil
	diff = deep.Equal(t1, t2)
	if len(diff) != 1 {
		t.Fatalf("expected 1 diff, got %d: %s", len(diff), diff)
	}
	if diff[0] != "Function: nil func != func" {
		t.Errorf("got '%s', expected 'Function: nil func != func'", diff[0])
	}

	// Two nil funcs are equal
	t1.Function = nil
	t2.Function = nil
	diff = deep.Equal(t1, t2)
	if len(diff) != 0 {
		t.Errorf("expected 0 diff, got %d: %s", len(diff), diff)
	}
}

func TestSliceOrderString(t *testing.T) {
	// https://github.com/go-test/deep/issues/28

	// These are equal if we ignore order
	a := []string{"foo", "bar"}
	b := []string{"bar", "foo"}
	diff := deep.Equal(a, b, deep.FLAG_IGNORE_SLICE_ORDER)
	if len(diff) != 0 {
		t.Fatalf("expected 0 diff, got %d: %s", len(diff), diff)
	}

	// Equal with dupes
	a = []string{"foo", "foo", "bar"}
	b = []string{"bar", "foo", "foo"}
	diff = deep.Equal(a, b, deep.FLAG_IGNORE_SLICE_ORDER)
	if len(diff) != 0 {
		t.Fatalf("expected 0 diff, got %d: %s", len(diff), diff)
	}

	// NOT equal with dupes
	a = []string{"foo", "foo", "bar"}
	b = []string{"bar", "bar", "foo"}
	diff = deep.Equal(a, b, deep.FLAG_IGNORE_SLICE_ORDER)
	if len(diff) != 2 {
		t.Fatalf("expected 2 diff, got %d: %s", len(diff), diff)
	}
	m1 := "(unordered) slice[]=foo: value count: 2 != 1"
	m2 := "(unordered) slice[]=bar: value count: 1 != 2"
	if diff[0] != m1 && diff[0] != m2 {
		t.Errorf("got %s, expected '%s' or '%s'", diff[0], m1, m2)
	}
	if diff[1] != m1 && diff[1] != m2 {
		t.Errorf("got %s, expected '%s' or '%s'", diff[1], m1, m2)
	}

	// NOT equal with one missing
	a = []string{"foo", "bar"}
	b = []string{"bar", "foo", "gone"}
	diff = deep.Equal(a, b, deep.FLAG_IGNORE_SLICE_ORDER)
	if len(diff) != 1 {
		t.Fatalf("expected 2 diff, got %d: %s", len(diff), diff)
	}
	if diff[0] != "(unordered) slice[]=gone: value count: 0 != 1" {
		t.Errorf("got %s, expected ''", diff[0])
	}

	// NOT equal at all
	a = []string{"foo", "bar"}
	b = []string{"x"}
	diff = deep.Equal(a, b, deep.FLAG_IGNORE_SLICE_ORDER)
	if len(diff) != 3 {
		t.Fatalf("expected 2 diff, got %d: %s", len(diff), diff)
	}
	sort.Strings(diff)
	if diff[0] != "(unordered) slice[]=bar: value count: 1 != 0" {
		t.Errorf("got %s, expected '(unordered) slice[]=bar: value count: 1 != 0'", diff[0])
	}
	if diff[1] != "(unordered) slice[]=foo: value count: 1 != 0" {
		t.Errorf("got %s, expected '(unordered) slice[]=foo: value count: 1 != 0", diff[1])
	}
	if diff[2] != "(unordered) slice[]=x: value count: 0 != 1" {
		t.Errorf("got %s, expected '(unordered) slice[]=x: value count: 0 != 1'", diff[2])
	}
}

func TestSliceOrderStruct(t *testing.T) {
	// https://github.com/go-test/deep/issues/28
	type T struct{ i int }
	a := []T{
		{i: 1},
		{i: 2},
	}
	b := []T{
		{i: 2},
		{i: 1},
	}
	diff := deep.Equal(a, b, deep.FLAG_IGNORE_SLICE_ORDER)
	if len(diff) != 0 {
		t.Fatalf("expected 0 diff, got %d: %s", len(diff), diff)
	}
}

func Test_Slices_Unordered(t *testing.T) {
	equal := func(a, b any, opts ...deep.Opt) []string {
		return deep.NewDiffer(append(opts, deep.WithIgnoreSliceOrder(true))...).Equal(a, b)
	}
	check := func(t *testing.T, got []string, want ...string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}

	t.Run("unhashable values", func(t *testing.T) {
		a := []any{map[string]int{"x": 1}, map[string]int{"y": 2}}
		b := []any{map[string]int{"x": 1}, map[string]int{"y": 2}}
		check(t, equal(a, b))

		b = []any{map[string]int{"y": 2}, map[string]int{"x": 1}}
		check(t, equal(a, b))
		check(t, deep.Equal(a, b, deep.FLAG_IGNORE_SLICE_ORDER))

		b = []any{map[string]int{"y": 2}, map[string]int{"x": 3}}
		check(t, equal(a, b),
			"(unordered) slice[]=map[x:1]: value count: 1 != 0",
			"(unordered) slice[]=map[x:3]: value count: 0 != 1")
	})

	t.Run("nil interface values", func(t *testing.T) {
		check(t, equal([]any{nil, 1}, []any{1, nil}))
		check(t, equal([]any{nil, 1}, []any{1}), "(unordered) slice[]=<nil>: value count: 1 != 0")
	})

	t.Run("interface field holding slice", func(t *testing.T) {
		type item struct{ Payload any }
		check(t, equal([]item{{1}, {"x"}}, []item{{"x"}, {1}}))
		check(t, equal([]item{{[]int{1}}}, []item{{[]int{1}}}))
		check(t, equal([]item{{[]int{1}}, {"x"}}, []item{{"x"}, {[]int{1}}}))
		check(t, equal([]item{{[]int{1}}}, []item{{[]int{2}}}),
			"(unordered) slice[]={[1]}: value count: 1 != 0",
			"(unordered) slice[]={[2]}: value count: 0 != 1")
	})

	t.Run("cycles", func(t *testing.T) {
		a := make([]any, 1)
		a[0] = a
		b := make([]any, 1)
		b[0] = b
		check(t, equal(a, b))
		check(t, equal(a, []any{1}),
			"(unordered) slice[]=1: value count: 0 != 1", // scalars first
			"(unordered) slice[]=<[]interface {}>: value count: 1 != 0")

		var nilInner []any
		check(t, equal([]any{nilInner}, []any{b}),
			"(unordered) slice[]=[]: value count: 1 != 0",
			"(unordered) slice[]=<[]interface {}>: value count: 0 != 1")
		check(t, equal(a, []any{}), "(unordered) slice[]=<[]interface {}>: value count: 1 != 0")

		m := map[string]any{}
		m["self"] = []any{struct{ M any }{m}}
		check(t, equal([]any{m}, []any{}), "(unordered) slice[]=<map[string]interface {}>: value count: 1 != 0")
	})

	t.Run("unmatched nil and pointer", func(t *testing.T) {
		var nilPtr *int
		ptr := new(int)
		unhashable := map[string]int{"x": 1}
		for _, test := range []struct {
			missing any
			want    string
		}{
			{nil, "<nil>"},
			{nilPtr, "<nil>"},
			{ptr, fmt.Sprintf("%v", ptr)},
		} {
			check(t, equal([]any{unhashable, test.missing}, []any{unhashable}),
				"(unordered) slice[]="+test.want+": value count: 1 != 0")
		}
	})

	t.Run("stringers", func(t *testing.T) {
		t1 := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		t2 := t1.Add(time.Hour)
		ip1, ip2 := net.IPv4(10, 0, 0, 1), net.IPv4(10, 0, 0, 2)
		a := []any{map[string]any{"at": t1}, map[string]any{"ip": ip1}, ip1}
		b := []any{map[string]any{"at": t2}, map[string]any{"ip": ip2}, t1}
		var want []string
		for _, v := range a {
			want = append(want, fmt.Sprintf("(unordered) slice[]=%v: value count: 1 != 0", v))
		}
		for _, v := range b {
			want = append(want, fmt.Sprintf("(unordered) slice[]=%v: value count: 0 != 1", v))
		}
		check(t, equal(a, b), want...)
	})

	t.Run("max diff", func(t *testing.T) {
		a := []any{map[string]int{"a": 1}, map[string]int{"b": 2}, map[string]int{"c": 3}}
		b := []any{map[string]int{"a": 4}, map[string]int{"b": 5}, map[string]int{"c": 6}}
		if diff := equal(a, b, deep.WithMaxDiff(2)); len(diff) != 2 {
			t.Errorf("got %d diffs, want 2: %v", len(diff), diff)
		}
		// WithMaxDiff, not global MaxDiff (10), with hashable values
		x, y := make([]int, 20), make([]int, 20)
		for i := range x {
			x[i], y[i] = i, i+100
		}
		for _, max := range []int{2, 15} {
			if diff := equal(x, y, deep.WithMaxDiff(uint(max))); len(diff) != max {
				t.Errorf("got %d diffs, want %d: %v", len(diff), max, diff)
			}
		}
	})

	// Values that are equal but not ==
	t.Run("equal like ordered", func(t *testing.T) {
		type P struct{ N int }
		type U struct{ N, n int }
		now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		zone := time.FixedZone("test", 3600)
		check(t, equal([]*P{{1}, {2}}, []*P{{2}, {1}}))
		check(t, equal([]U{{1, 1}, {2, 2}}, []U{{2, 0}, {1, 0}}))
		check(t, equal([]time.Time{now, now.Add(1)}, []time.Time{now.Add(1).In(zone), now.In(zone)}))
		check(t, equal([]float64{1.00000000001, 2}, []float64{2, 1.00000000002}))
		check(t, equal([]float64{math.NaN(), 1}, []float64{1, math.NaN()}))
		check(t, equal([]equalFoldString{"A", "b"}, []equalFoldString{"B", "a"}))
		// Different types of errors with same string, in []error, are equal
		check(t, equal([]error{errors.New("a"), errors.New("b")}, []error{fmt.Errorf("b"), fmt.Errorf("%w", errors.New("a"))}))
		zero := 0
		check(t, equal([]*int{nil, nil}, []*int{&zero, nil}, deep.WithNilPointersAreZero(true)))
		check(t, equal([]*P{{1}, {2}}, []*P{{2}, {3}}),
			"(unordered) slice[]=&{1}: value count: 1 != 0",
			"(unordered) slice[]=&{3}: value count: 0 != 1")
	})

	// NilPointersAreZero applies to nil pointers, not nil interfaces
	t.Run("nil interface is not zero", func(t *testing.T) {
		opt := deep.WithNilPointersAreZero(true)
		check(t, equal([]any{0, 1}, []any{1, nil}, opt),
			"(unordered) slice[]=0: value count: 1 != 0",
			"(unordered) slice[]=<nil>: value count: 0 != 1")
		check(t, equal([]any{1, nil}, []any{0, 1}, opt),
			"(unordered) slice[]=<nil>: value count: 1 != 0",
			"(unordered) slice[]=0: value count: 0 != 1")
	})

	// Counts include values that are equal but not ==
	t.Run("counts", func(t *testing.T) {
		x, y := 1.00000000001, 1.00000000002
		check(t, equal([]float64{x, x, x}, []float64{y}), "(unordered) slice[]=1.00000000001: value count: 3 != 1")
		check(t, equal([]float64{x}, []float64{y, y, y}), "(unordered) slice[]=1.00000000002: value count: 1 != 3")

		// Same pointer more than once is one entry with count > 1
		type P struct{ N int }
		p, q, r := &P{1}, &P{1}, &P{1}
		check(t, equal([]*P{p, p}, []*P{q, q}))
		check(t, equal([]*P{p, p, q}, []*P{p, r, r})) // p partly matched by ==, so needs only one r
		check(t, equal([]*P{p, p, p}, []*P{q}), "(unordered) slice[]=&{1}: value count: 3 != 1")
	})

	t.Run("nested", func(t *testing.T) {
		check(t, equal([][]int{{1, 2}, {3, 4}}, [][]int{{4, 3}, {2, 1}}))
		check(t, equal([][][]int{{{1, 2}, {3}}, {{4}}}, [][][]int{{{4}}, {{3}, {2, 1}}}))
		check(t, equal([][]int{{1}, {1}, {2}}, [][]int{{1}, {2}, {2}}),
			"(unordered) slice[]=[1]: value count: 1 != 0",
			"(unordered) slice[]=[2]: value count: 0 != 1")
	})

	t.Run("functions", func(t *testing.T) {
		f, g := func() {}, func() {}
		check(t, equal([]func(){f}, []func(){g}))
		if diff := equal([]func(){f}, []func(){g, g}); len(diff) != 1 {
			t.Errorf("got %d diffs, want 1: %v", len(diff), diff)
		}
		if diff := equal([]func(){f}, []func(){f}, deep.WithCompareFunctions(true)); len(diff) != 2 {
			t.Errorf("got %d diffs, want 2: %v", len(diff), diff)
		}
	})

	t.Run("unexported field", func(t *testing.T) {
		type T struct{ v []int }
		opt := deep.WithCompareUnexportedFields(true)
		check(t, equal(T{[]int{1, 2}}, T{[]int{2, 1}}, opt))
		check(t, equal(T{[]int{1, 2}}, T{[]int{2, 2}}, opt),
			"v.(unordered) slice[]=1: value count: 1 != 0",
			"v.(unordered) slice[]=2: value count: 0 != 1")
	})
}

func TestNilPointersAreZero(t *testing.T) {
	defaultNilPointersAreZero := deep.NilPointersAreZero
	deep.NilPointersAreZero = true
	defer func() { deep.NilPointersAreZero = defaultNilPointersAreZero }()

	type T struct {
		S *string
	}

	a := T{S: nil}
	b := T{S: new(string)}

	diff := deep.Equal(a, b)
	if len(diff) != 0 {
		t.Fatalf("expected 0 diff, got %d: %s", len(diff), diff)
	}

	*b.S = "hello"
	diff = deep.Equal(a, b)
	if len(diff) != 1 {
		t.Fatalf("expected 1 diff, got %d: %s", len(diff), diff)
	}

	a.S = new(string)
	*a.S = "hi again"
	b.S = nil
	diff = deep.Equal(a, b)
	if len(diff) != 1 {
		t.Fatalf("expected 1 diff, got %d: %s", len(diff), diff)
	}
}

// Test that Equal is used whenever present, not just on struct fields
// https://github.com/go-test/deep/issues/32
// https://github.com/go-test/deep/pull/72

type equalFoldString string

func (s equalFoldString) Equal(other equalFoldString) bool {
	return strings.EqualFold(string(s), string(other))
}

func TestEqualMethodOnScalar(t *testing.T) {
	if diff := deep.Equal(equalFoldString("FOO"), equalFoldString("foo")); diff != nil {
		t.Errorf("case-insensitive strings should be equal: %v", diff)
	}
	if diff := deep.Equal(equalFoldString("foo"), equalFoldString("bar")); diff == nil {
		t.Error("different strings should not be equal")
	}
}

func TestEqualMethodOnSlice(t *testing.T) {
	a := net.ParseIP("1.2.3.4")
	b := a.To4()
	if diff := deep.Equal(a, b); diff != nil {
		t.Errorf("equivalent IPv4 representations should be equal: %v", diff)
	}
	if diff := deep.Equal(b, a); diff != nil {
		t.Errorf("equivalent IPv4 representations should be equal in reverse: %v", diff)
	}
	if diff := deep.Equal(a, net.ParseIP("1.2.3.5")); diff == nil {
		t.Error("different IP addresses should not be equal")
	}
}

type equalReturnsInt struct{ Value int }

func (equalReturnsInt) Equal(equalReturnsInt) int {
	panic("Equal with a non-bool result must not be called")
}

type equalReturnsNothing struct{ Value int }

func (equalReturnsNothing) Equal(equalReturnsNothing) {
	panic("Equal without a result must not be called")
}

type equalReturnsTwo struct{ Value int }

func (equalReturnsTwo) Equal(equalReturnsTwo) (bool, error) {
	panic("Equal with multiple results must not be called")
}

type (
	equalReturnsNamedBool string
	equalityBool          bool
)

func (s equalReturnsNamedBool) Equal(other equalReturnsNamedBool) equalityBool {
	return equalityBool(len(s) == len(other))
}

func TestEqualMethodReturnSignature(t *testing.T) {
	for _, test := range []struct {
		name string
		a, b interface{}
	}{
		{"int result", equalReturnsInt{1}, equalReturnsInt{2}},
		{"no result", equalReturnsNothing{1}, equalReturnsNothing{2}},
		{"two results", equalReturnsTwo{1}, equalReturnsTwo{2}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if diff := deep.Equal(test.a, test.a); diff != nil {
				t.Error("identical values should be equal:", diff)
			}
			if diff := deep.Equal(test.a, test.b); diff == nil {
				t.Error("different fields should produce a diff")
			}
		})
	}
}

func TestEqualMethodNamedBoolResult(t *testing.T) {
	if diff := deep.Equal(equalReturnsNamedBool("ab"), equalReturnsNamedBool("cd")); diff != nil {
		t.Error("existing Equal methods returning a named bool should be honored:", diff)
	}
	if diff := deep.Equal(equalReturnsNamedBool("ab"), equalReturnsNamedBool("c")); diff == nil {
		t.Error("Equal returning false should produce a diff")
	}
}

type equalPointer struct{ id, note int }

func (e *equalPointer) Equal(other *equalPointer) bool {
	return e.id == other.id
}

type equalInterface interface{ Equal(*equalPointer) bool }

type equalPointerEmbedded struct{ *equalPointer }

type equalPointerExported struct{ ID, Note int }

func (e *equalPointerExported) Equal(other *equalPointerExported) bool {
	return e.ID == other.ID
}

func TestEqualMethodOnPointer(t *testing.T) {
	a, b, sameID := &equalPointer{1, 0}, &equalPointer{2, 0}, &equalPointer{1, 5}
	type holder struct{ V *equalPointer }
	type ifaceHolder struct{ V equalInterface }

	for _, test := range []struct {
		name string
		a, b interface{}
		want string
	}{
		{"pointer", a, b, "&{1 0} != &{2 0}"},
		{"struct field", holder{a}, holder{b}, "V: &{1 0} != &{2 0}"},
		{"slice", []*equalPointer{a}, []*equalPointer{b}, "slice[0]: &{1 0} != &{2 0}"},
		{"map", map[string]*equalPointer{"k": a}, map[string]*equalPointer{"k": b}, "map[k]: &{1 0} != &{2 0}"},
		{"interface", []interface{}{a}, []interface{}{b}, "slice[0]: &{1 0} != &{2 0}"},
		{"equal", a, sameID, ""},
		{"nil and value", holder{nil}, holder{b}, "V: <nil pointer> != deep_test.equalPointer"},
		{"value and nil", holder{a}, holder{nil}, "V: deep_test.equalPointer != <nil pointer>"},
		{"both nil", holder{nil}, holder{nil}, ""},
		{"both nil interface", ifaceHolder{nil}, ifaceHolder{nil}, ""},
		{"nil interface and value", ifaceHolder{nil}, ifaceHolder{b}, "V: <nil pointer> != *deep_test.equalPointer"},
		// The promoted Equal takes *equalPointer, not *equalPointerEmbedded.
		{"embedded", &equalPointerEmbedded{a}, &equalPointerEmbedded{b}, ""},
		{"exported fields", &equalPointerExported{1, 2}, &equalPointerExported{2, 2}, "&{1 2} != &{2 2}"},
		{"exported fields equal", &equalPointerExported{1, 2}, &equalPointerExported{1, 3}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			diff := deep.Equal(test.a, test.b)
			if got := strings.Join(diff, "; "); got != test.want {
				t.Errorf("got diff %q, want %q", got, test.want)
			}
		})
	}

	// Equal takes precedence over comparing unexported fields.
	diff := deep.NewDiffer(deep.WithCompareUnexportedFields(true)).Equal(a, sameID)
	if diff != nil {
		t.Errorf("Equal not called with CompareUnexportedFields: %v", diff)
	}
}

func TestEqualMethodOnPointerWithNilPointersAreZero(t *testing.T) {
	d := deep.NewDiffer(deep.WithNilPointersAreZero(true))
	var absent *equalPointer
	zero, value := &equalPointer{}, &equalPointer{id: 1}
	type holder struct{ V *equalPointer }

	for _, test := range []struct {
		name string
		a, b any
		want string
	}{
		{"nil and value", absent, value, "&{0 0} != &{1 0}"},
		{"value and nil", value, absent, "&{1 0} != &{0 0}"},
		{"nil and zero", absent, zero, ""},
		{"zero and nil", zero, absent, ""},
		{"both nil", absent, absent, ""},
		{"struct field", holder{nil}, holder{value}, "V: &{0 0} != &{1 0}"},
		{"map", map[string]any{"k": value}, map[string]any{"k": absent}, "map[k]: &{1 0} != &{0 0}"},
		// Equal ignores Note even though it's exported.
		{"ignored field", (*equalPointerExported)(nil), &equalPointerExported{Note: 1}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := strings.Join(d.Equal(test.a, test.b), "; "); got != test.want {
				t.Errorf("got diff %q, want %q", got, test.want)
			}
		})
	}

	// Both registered functions would hide the difference in id.
	d = deep.NewDiffer(
		deep.WithNilPointersAreZero(true),
		deep.WithEqualFunc(func(*equalPointer, *equalPointer) bool { return true }),
		deep.WithEqualFunc(func(equalPointer, equalPointer) bool { return true }),
	)
	if d.Equal(absent, value) == nil || d.Equal(value, absent) == nil {
		t.Error("(*equalPointer).Equal should take precedence over WithEqualFunc")
	}

	// An unexported pointer field can't be passed to Equal, so compare its fields.
	type hidden struct{ v *equalPointer }
	d = deep.NewDiffer(deep.WithNilPointersAreZero(true), deep.WithCompareUnexportedFields(true))
	if diff := d.Equal(hidden{}, hidden{&equalPointer{note: 1}}); len(diff) != 1 || diff[0] != "v.note: 0 != 1" {
		t.Errorf("unexpected diff for unexported field: %v", diff)
	}
}

func TestNilPointersAreZeroUnexportedEqual(t *testing.T) {
	// The zero value that replaces a nil pointer is callable, but the other
	// value is from an unexported field, so passing it to Equal would panic
	type record struct{ at *time.Time }
	now := time.Unix(5, 0)
	d := deep.NewDiffer(deep.WithNilPointersAreZero(true), deep.WithCompareUnexportedFields(true))
	if diff := d.Equal(record{}, record{&now}); diff == nil {
		t.Error("nil and nonzero time should differ")
	}
	if diff := d.Equal(record{&now}, record{}); diff == nil {
		t.Error("nonzero time and nil should differ")
	}
	if diff := d.Equal(record{}, record{&time.Time{}}); diff != nil {
		t.Errorf("nil and zero time should be equal: %q", diff)
	}
}

func TestSignedZero(t *testing.T) {
	negativeZero := math.Copysign(0, -1)
	for _, test := range []struct {
		name string
		a, b interface{}
	}{
		{"float64", float64(0), negativeZero},
		{"float64 reversed", negativeZero, float64(0)},
		{"float32", float32(0), float32(negativeZero)},
		{"float32 reversed", float32(negativeZero), float32(0)},
		{"nested", []float64{0}, []float64{negativeZero}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if diff := deep.Equal(test.a, test.b); diff != nil {
				t.Error("positive and negative zero should be equal:", diff)
			}
		})
	}
}

func TestContainerCycles(t *testing.T) {
	oldDepth, oldLogErrors, oldLogOutput := deep.MaxDepth, deep.LogErrors, log.Writer()
	t.Cleanup(func() {
		deep.MaxDepth, deep.LogErrors = oldDepth, oldLogErrors
		log.SetOutput(oldLogOutput)
	})
	deep.MaxDepth, deep.LogErrors = 12, true
	var messages bytes.Buffer
	log.SetOutput(&messages)

	leftMap, rightMap := map[string]any{"value": 1}, map[string]any{"value": 2}
	leftMap["self"], rightMap["self"] = leftMap, rightMap
	if got, want := deep.Equal(leftMap, rightMap), []string{"map[value]: 1 != 2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("map cycle diff = %q, want %q", got, want)
	}

	leftSlice, rightSlice := make([]any, 2), make([]any, 2)
	leftSlice[0], rightSlice[0] = leftSlice[:1], rightSlice
	leftSlice[1], rightSlice[1] = 1, 1
	if got, want := deep.Equal(leftSlice, rightSlice), []string{"slice[0].slice[1]: <no value> != 1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("slice cycle diff = %q, want %q", got, want)
	}

	if messages.Len() != 0 {
		t.Errorf("unexpected comparison log: %s", &messages)
	}
}

func TestDiffPaths(t *testing.T) {
	// The path must be correct for diffs after a pointer or interface is
	// dereferenced, and after a missing map key or slice value
	type inner struct{ A, B int }
	type outer struct {
		P *inner
		Z int
	}
	for _, test := range []struct {
		name string
		a, b any
		want []string
	}{
		{
			"interface",
			[]any{[]any{1, 2}},
			[]any{[]any{3, 4}},
			[]string{"slice[0].slice[0]: 1 != 3", "slice[0].slice[1]: 2 != 4"},
		},
		{
			"pointer",
			[]outer{{&inner{1, 2}, 3}},
			[]outer{{&inner{4, 5}, 6}},
			[]string{"slice[0].P.A: 1 != 4", "slice[0].P.B: 2 != 5", "slice[0].Z: 3 != 6"},
		},
		{
			"b missing slice values",
			[]int{1, 2, 3},
			[]int{1},
			[]string{"slice[1]: 2 != <no value>", "slice[2]: 3 != <no value>"},
		},
		{
			"a missing slice values",
			[]int{1},
			[]int{1, 2, 3},
			[]string{"slice[1]: <no value> != 2", "slice[2]: <no value> != 3"},
		},
		{
			"missing map key",
			[]map[string]int{{"a": 1}, {"z": 1}},
			[]map[string]int{{}, {"z": 2}},
			[]string{"slice[0].map[a]: 1 != <does not have key>", "slice[1].map[z]: 1 != 2"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := []string(deep.NewDiffer().Equal(test.a, test.b)); !reflect.DeepEqual(got, test.want) {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestErrorsDoNotStopComparison(t *testing.T) {
	// A type mismatch or reaching max depth skips only that value; the values
	// after it must still be compared
	type mismatch struct {
		X any
		Y int
	}
	got := []string(deep.NewDiffer().Equal(mismatch{1, 1}, mismatch{"a", 2}))
	if want := []string{"X: int != string", "Y: 1 != 2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("type mismatch: got %q, want %q", got, want)
	}

	type nested struct {
		X [][]int
		Y int
	}
	d := deep.NewDiffer(deep.WithMaxDepth(2))
	got = d.Equal(nested{[][]int{{1}}, 1}, nested{[][]int{{1}}, 2})
	if want := []string{"Y: 1 != 2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("max depth: got %q, want %q", got, want)
	}
}

func TestPointerCycles(t *testing.T) {
	oldDepth := deep.MaxDepth
	deep.MaxDepth = 0
	defer func() { deep.MaxDepth = oldDepth }()

	type node struct {
		Value int
		Next  *node
	}
	a := &node{Value: 1}
	a.Next = a
	b := &node{Value: 1}
	b.Next = b
	if diff := deep.Equal(a, b); diff != nil {
		t.Error("equal self-cycles:", diff)
	}

	b.Next = &node{Value: 2, Next: b}
	if diff := deep.Equal(a, b); len(diff) == 0 {
		t.Error("different value inside cycle was not compared")
	}

	b.Next.Value = 1
	if diff := deep.Equal(a, b); diff != nil {
		t.Error("equal values with different cycle lengths:", diff)
	}
}

func TestDoubleLinkedTree(t *testing.T) {
	oldDepth := deep.MaxDepth
	deep.MaxDepth = 0
	defer func() { deep.MaxDepth = oldDepth }()

	type tree struct {
		Name     string
		Children []*tree
		Parent   *tree
	}
	a := &tree{Name: "root"}
	a.Children = []*tree{{Name: "child", Parent: a}}
	b := &tree{Name: "root"}
	b.Children = []*tree{{Name: "child", Parent: b}}
	if diff := deep.Equal(a, b); diff != nil {
		t.Error("equal double-linked trees:", diff)
	}

	b.Children[0].Name = "different"
	if diff := deep.Equal(a, b); len(diff) != 1 || diff[0] != "Children.slice[0].Name: child != different" {
		t.Error("unexpected tree difference:", diff)
	}
}

func TestPointerCyclePairsAndSharedPaths(t *testing.T) {
	oldDepth := deep.MaxDepth
	deep.MaxDepth = 0
	defer func() { deep.MaxDepth = oldDepth }()

	type node struct {
		Value int
		Next  *node
	}
	a := &node{Value: 1}
	a.Next = a
	b := &node{Value: 1}
	b.Next = b
	c := &node{Value: 2}
	c.Next = c

	if diff := deep.Equal([]*node{a, a}, []*node{b, c}); len(diff) != 1 || diff[0] != "slice[1].Value: 1 != 2" {
		t.Error("shared pointer paired with different values:", diff)
	}
	if diff := deep.Equal([]*node{a, a}, []*node{c, c}); len(diff) != 2 {
		t.Error("both shared paths must report their difference:", diff)
	}
}

func TestPointerCycleWithNilPointersAreZero(t *testing.T) {
	oldDepth := deep.MaxDepth
	deep.MaxDepth = 0
	defer func() { deep.MaxDepth = oldDepth }()

	old := deep.NilPointersAreZero
	deep.NilPointersAreZero = true
	defer func() { deep.NilPointersAreZero = old }()

	type node struct {
		Value int
		Next  *node
	}
	var a *node
	b := &node{}
	b.Next = b
	if diff := deep.Equal(a, b); diff != nil {
		t.Error("nil and cyclic zero value:", diff)
	}
	b.Value = 1
	if diff := deep.Equal(a, b); len(diff) == 0 {
		t.Error("nil and nonzero cyclic value must differ")
	}
}

func TestSliceOrderMaxDiff(t *testing.T) {
	originalMaxDiff := deep.MaxDiff
	defer func() { deep.MaxDiff = originalMaxDiff }()

	type record struct {
		Label  string
		Values []int
	}
	for _, test := range []struct {
		name      string
		limit     int
		a, b      interface{}
		ordered   bool
		wantCount int
		wantDiff  []string
	}{
		{
			name: "default limit", limit: 10, wantCount: 10,
			a: []int{1, 2, 3, 4, 5, 6, 7, 8},
			b: []int{9, 10, 11, 12, 13, 14, 15, 16},
		},
		{
			name: "limit one", limit: 1, wantCount: 1,
			a: []int{1, 2, 3}, b: []int{4, 5, 6},
		},
		{
			name: "left only", limit: 2, wantCount: 2,
			a: []int{1, 2, 3, 4}, b: []int{},
		},
		{
			name: "right only", limit: 2, wantCount: 2,
			a: []int{}, b: []int{1, 2, 3, 4},
		},
		{
			name: "reverse pass shares limit", limit: 2, wantCount: 2,
			a: []int{1, 1}, b: []int{2, 3},
		},
		{
			name: "earlier field shares limit", limit: 2, wantCount: 2,
			a: record{"a", []int{1, 2, 3}},
			b: record{"b", []int{4, 5, 6}},
		},
		{
			name: "equal reordered duplicates", limit: 1, wantCount: 0,
			a: []int{1, 2, 1}, b: []int{2, 1, 1},
		},
		{
			name: "below limit multiplicities", limit: 10, wantCount: 3,
			a: []int{1, 1}, b: []int{2, 3},
			wantDiff: []string{
				"(unordered) slice[]=1: value count: 2 != 0",
				"(unordered) slice[]=2: value count: 0 != 1",
				"(unordered) slice[]=3: value count: 0 != 1",
			},
		},
		{
			name: "ordered control", limit: 2, ordered: true, wantCount: 2,
			a: []int{1, 2, 3}, b: []int{4, 5, 6},
		},
		{
			name: "zero stops at first diff like ordered", limit: 0, wantCount: 1,
			a: []int{1, 2, 3}, b: []int{4, 5, 6},
		},
		{
			name: "negative is unlimited like ordered", limit: -1, wantCount: 6,
			a: []int{1, 2, 3}, b: []int{4, 5, 6},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			deep.MaxDiff = test.limit
			var diff []string
			if test.ordered {
				diff = deep.Equal(test.a, test.b)
			} else {
				diff = deep.Equal(test.a, test.b, deep.FLAG_IGNORE_SLICE_ORDER)
			}
			if len(diff) != test.wantCount {
				t.Fatalf("got %d diffs, want %d: %v", len(diff), test.wantCount, diff)
			}
			if test.wantCount == 0 && diff != nil {
				t.Fatalf("equal values returned a non-nil diff: %v", diff)
			}
			if test.wantDiff != nil {
				sort.Strings(diff)
				if !reflect.DeepEqual(diff, test.wantDiff) {
					t.Errorf("got %v, want %v", diff, test.wantDiff)
				}
			}
		})
	}
}

func TestTypedNilDiff(t *testing.T) {
	type names []string
	for _, test := range []struct {
		value interface{}
		want  string
	}{
		{(*int)(nil), "(*int)(nil)"},
		{error((*net.OpError)(nil)), "(*net.OpError)(nil)"},
		{names(nil), "(deep_test.names)(nil)"},
		{map[string]int(nil), "(map[string]int)(nil)"},
		{(chan int)(nil), "(chan int)(nil)"},
		{(func())(nil), "(func())(nil)"},
		{unsafe.Pointer(nil), "(unsafe.Pointer)(nil)"},
	} {
		t.Run(test.want, func(t *testing.T) {
			if got, want := deep.Equal(nil, test.value), []string{"<nil> != " + test.want}; !reflect.DeepEqual(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
			if got, want := deep.Equal(test.value, nil), []string{test.want + " != <nil>"}; !reflect.DeepEqual(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestNestedTypedNilDiff(t *testing.T) {
	type names []string
	type record struct{ Value any }
	type hidden struct{ value any }
	for _, test := range []struct {
		name  string
		value any
		want  string
	}{
		{"pointer", (*int)(nil), "(*int)(nil)"},
		{"error", error((*net.OpError)(nil)), "(*net.OpError)(nil)"},
		{"slice", names(nil), "(deep_test.names)(nil)"},
		{"map", (map[string]int)(nil), "(map[string]int)(nil)"},
		{"channel", (chan int)(nil), "(chan int)(nil)"},
		{"func", (func())(nil), "(func())(nil)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, pair := range []struct {
				a, b any
				path string
			}{
				{record{nil}, record{test.value}, "Value"},
				{[]any{nil}, []any{test.value}, "slice[0]"},
				{map[string]any{"v": nil}, map[string]any{"v": test.value}, "map[v]"},
			} {
				want := []string{pair.path + ": <nil> != " + test.want}
				if got := deep.Equal(pair.a, pair.b); !reflect.DeepEqual(got, want) {
					t.Errorf("got %q, want %q", got, want)
				}
				want = []string{pair.path + ": " + test.want + " != <nil>"}
				if got := deep.NewDiffer().Equal(pair.b, pair.a); !reflect.DeepEqual([]string(got), want) {
					t.Errorf("got %q, want %q", got, want)
				}
			}
			d := deep.NewDiffer(deep.WithCompareUnexportedFields(true))
			if got, want := d.Equal(hidden{nil}, hidden{test.value}), []string{"value: <nil> != " + test.want}; !reflect.DeepEqual([]string(got), want) {
				t.Errorf("unexported field: got %q, want %q", got, want)
			}
		})
	}

	// The diagnostics for nil interfaces holding a non-nil value stay unchanged.
	if got, want := deep.Equal(record{nil}, record{1}), []string{"Value: <nil pointer> != int"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := deep.Equal(record{1}, record{nil}), []string{"Value: int != <nil pointer>"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := deep.Equal(record{(*int)(nil)}, record{(*int)(nil)}); got != nil {
		t.Errorf("equal typed nils reported a diff: %v", got)
	}
	type errorRecord struct{ Err error }
	if got, want := deep.Equal(errorRecord{nil}, errorRecord{(*net.OpError)(nil)}), []string{"Err: <nil> != (*net.OpError)(nil)"}; !reflect.DeepEqual(got, want) {
		t.Errorf("error interface: got %q, want %q", got, want)
	}

	// Preserve the existing depth limit and nil-pointer-as-zero option.
	if got := deep.NewDiffer(deep.WithMaxDepth(1)).Equal(record{nil}, record{(*int)(nil)}); got != nil {
		t.Errorf("depth-limited comparison reported a diff: %v", got)
	}
	d := deep.NewDiffer(deep.WithNilPointersAreZero(true))
	if got := d.Equal(record{nil}, record{(*int)(nil)}); got != nil {
		t.Errorf("nil-pointer-as-zero comparison reported a diff: %v", got)
	}
	if got := d.Equal(record{(*int)(nil)}, record{nil}); got != nil {
		t.Errorf("reverse nil-pointer-as-zero comparison reported a diff: %v", got)
	}
}

func TestComplexSignedZeroPrecision(t *testing.T) {
	defaultFloatPrecision := deep.FloatPrecision
	deep.FloatPrecision = 3
	defer func() { deep.FloatPrecision = defaultFloatPrecision }()

	negativeZero := math.Copysign(0, -1)
	for _, test := range []struct {
		name  string
		a, b  complex128
		equal bool
	}{
		{"real signed zero", complex(negativeZero, 1.00001), complex(0, 1.00002), true},
		{"imaginary signed zero", complex(1.00001, negativeZero), complex(1.00002, 0), true},
		{"both signed zeros", complex(negativeZero, negativeZero), 0, true},
		{"exact real component", complex(2, 1.00001), complex(2, 1.00002), true},
		{"exact imaginary component", complex(1.00001, 2), complex(1.00002, 2), true},
		{"different real component", complex(0, 1.00001), complex(0.01, 1.00002), false},
		{"different imaginary component", complex(1.00001, 0), complex(1.00002, 0.01), false},
		{"real signed zero with different imaginary component", complex(negativeZero, 1), complex(0, 2), false},
		{"imaginary signed zero with different real component", complex(1, negativeZero), complex(2, 0), false},
	} {
		for _, bits := range []int{64, 128} {
			t.Run(fmt.Sprintf("complex%d/%s", bits, test.name), func(t *testing.T) {
				var a, b interface{} = test.a, test.b
				if bits == 64 {
					a, b = complex64(test.a), complex64(test.b)
				}
				for _, reverse := range []bool{false, true} {
					if reverse {
						a, b = b, a
					}
					diff := deep.Equal(a, b)
					if test.equal && diff != nil {
						t.Errorf("Equal(%v, %v) should be nil: %v", a, b, diff)
					} else if !test.equal && len(diff) != 1 {
						t.Errorf("Equal(%v, %v) should have one difference: %v", a, b, diff)
					}
				}
			})
		}
	}
}

type nilUnsafeError struct{ msg string }

func (e *nilUnsafeError) Error() string { return e.msg }

func TestErrorInterfaceFieldHoldingTypedNil(t *testing.T) {
	type tWithError struct {
		Err error
	}
	var nilErr *nilUnsafeError

	// Two typed nil errors in interface fields are equal and Error() must not
	// be called on them.
	diff := deep.Equal(tWithError{Err: nilErr}, tWithError{Err: nilErr})
	if len(diff) != 0 {
		t.Errorf("expected zero diffs, got %d: %s", len(diff), diff)
	}

	// A typed nil error differs from a non-nil error without calling Error()
	// on the nil pointer.
	diff = deep.Equal(tWithError{Err: nilErr}, tWithError{Err: &nilUnsafeError{msg: "it broke"}})
	if len(diff) != 1 {
		t.Errorf("expected 1 diff, got %d: %s", len(diff), diff)
	}
}

func TestNilPointersAreZeroWithInterfaceValues(t *testing.T) {
	d := deep.NewDiffer(deep.WithNilPointersAreZero(true))
	// JSON null and false are different values, even when nil pointers
	// are treated as zero.
	null := map[string]any{"enabled": nil}
	disabled := map[string]any{"enabled": false}
	if d.Equal(null, disabled) == nil {
		t.Error("nil interface compared equal to false")
	}
	if d.Equal(disabled, null) == nil {
		t.Error("false compared equal to a nil interface")
	}

	// A typed nil pointer inside an interface still gets the option.
	typedNil := map[string]any{"enabled": (*bool)(nil)}
	if diff := d.Equal(null, typedNil); diff != nil {
		t.Errorf("unexpected difference for nil pointer: %v", diff)
	}
}

type embedsError struct {
	error
	Code int
}

type embedsErrorPointer struct {
	*embedsError
	Name string
}

// ownErrorMethod embeds an error but doesn't need it to be set.
type ownErrorMethod struct {
	error
	Code int
}

func (e ownErrorMethod) Error() string {
	return fmt.Sprintf("code %d", e.Code)
}

func TestNilEmbeddedError(t *testing.T) {
	// A struct that embeds an error implements the error interface, but its
	// Error() method panics if the embedded error is nil.
	err := errors.New("it broke")
	testCases := []struct {
		name string
		a, b any
		diff []string
	}{
		{"nil, same field", embedsError{Code: 1}, embedsError{Code: 1}, nil},
		{"nil, different field", embedsError{Code: 1}, embedsError{Code: 2}, []string{"Code: 1 != 2"}},
		{"pointers", &embedsError{Code: 1}, &embedsError{Code: 2}, []string{"Code: 1 != 2"}},
		{"nil and not nil", embedsError{}, embedsError{error: err}, []string{"<nil error> != it broke"}},
		{"not nil and nil", embedsError{error: err}, embedsError{}, []string{"it broke != <nil error>"}},
		{"not nil", embedsError{error: err}, embedsError{error: err}, nil},
		{"nil embedded pointer", embedsErrorPointer{Name: "a"}, embedsErrorPointer{Name: "b"}, []string{"Name: a != b"}},
		{"nil in embedded pointer", embedsErrorPointer{&embedsError{}, "a"}, embedsErrorPointer{&embedsError{}, "b"}, []string{"Name: a != b"}},
		// Error is not called when an embedded error is nil, even if the
		// struct has its own Error method, so the fields are compared.
		{"own Error method", ownErrorMethod{Code: 1}, ownErrorMethod{Code: 2}, []string{"Code: 1 != 2"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			diff := deep.Equal(tc.a, tc.b)
			if !reflect.DeepEqual(diff, tc.diff) {
				t.Errorf("got %q, expected %q", diff, tc.diff)
			}
		})
	}
}
