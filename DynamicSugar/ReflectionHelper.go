// Go port of DynamicSugarStandard/Reflection/ReflectionHelper.cs.
//
// Mapping from C# to Go:
//   - C# properties and fields both become Go struct fields. "Public" means an
//     exported field, "private" an unexported one. Fields promoted from embedded
//     structs play the role of inherited members.
//   - Functions that throw in C# return an error in Go.
//   - Optional C# parameters are explicit Go parameters: pass nil for a
//     propertiesToInclude list to include every field (C# null).
//   - Methods are called with reflect, so only exported methods can be called.
//
// Not ported, because Go has no equivalent:
//   - GetLocals, GetLocalsEx and ParameterMetadata: Go does not keep parameter
//     names at run time.
//   - GetStaticProperty and GetPropertyStatic: Go types have no static members,
//     and reflect cannot look up package-level variables by name.
//   - ExecuteStaticMethod: Go has no static methods. ExecuteFunction calls a
//     function value instead.
//   - Constructor parameters: Go types have no constructors. Constructor returns
//     a pointer to a new zero value.
//   - Indexer methods (IndexerType, GetIndexerMethodName): Go user types have no
//     indexers. GetIndexer and SetIndexer work on maps, slices, arrays and strings.

package DynamicSugar

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unsafe"
)

// ---------------------------------------------------------------------------
// Call stack
// ---------------------------------------------------------------------------

// GetStackCall returns the call stack of its caller as
// "pkg.Func -> pkg.(*T).Method -> ...", innermost first. Functions named
// trace, trace_error or trace_method (case-insensitive) are left out.
func GetStackCall() string {
	pcs := make([]uintptr, 256)
	n := runtime.Callers(2, pcs) // skip runtime.Callers and GetStackCall
	frames := runtime.CallersFrames(pcs[:n])
	var b strings.Builder
	for n > 0 {
		frame, more := frames.Next()
		switch strings.ToLower(shortFuncName(frame.Function)) {
		case "trace", "trace_error", "trace_method":
		default:
			b.WriteString(frame.Function)
			b.WriteString(" -> ")
		}
		if !more {
			break
		}
	}
	return b.String()
}

// GetCallingMethod returns the full name of the first function on the call
// stack whose short name is not in methodsToIgnore, such as
// "fgo/DynamicSugar.TestSomething". GetCallingMethod itself is always ignored,
// so with no arguments it returns the function that called it.
// It returns "" if every function on the stack is ignored.
func GetCallingMethod(methodsToIgnore ...string) string {
	ignore := map[string]bool{"GetCallingMethod": true}
	for _, m := range methodsToIgnore {
		ignore[m] = true
	}
	pcs := make([]uintptr, 256)
	n := runtime.Callers(1, pcs) // skip runtime.Callers
	if n == 0 {
		return ""
	}
	frames := runtime.CallersFrames(pcs[:n])
	for {
		frame, more := frames.Next()
		if !ignore[shortFuncName(frame.Function)] {
			return frame.Function
		}
		if !more {
			return ""
		}
	}
}

// shortFuncName turns "pkg/path.(*T).Method" into "Method" and
// "pkg/path.List[...]" into "List".
func shortFuncName(full string) string {
	full = strings.TrimSuffix(full, "[...]")
	if i := strings.LastIndex(full, "."); i >= 0 {
		return full[i+1:]
	}
	return full
}

// ---------------------------------------------------------------------------
// Instances
// ---------------------------------------------------------------------------

// Constructor creates a new zero value of type t and returns a pointer to it
// (a *T stored in an any). It returns nil if t is nil.
func Constructor(t reflect.Type) any {
	if t == nil {
		return nil
	}
	return reflect.New(t).Interface()
}

// ConstructorAs creates a new zero value of type t, like Constructor, and
// returns the pointer as a T. T is usually an interface that *t implements.
func ConstructorAs[T any](t reflect.Type) (T, error) {
	var zero T
	if t == nil {
		return zero, errors.New("Constructor: type is nil")
	}
	result, ok := Constructor(t).(T)
	if !ok {
		return zero, fmt.Errorf("Constructor: *%v cannot be used as %v", t, reflect.TypeFor[T]())
	}
	return result, nil
}

// ---------------------------------------------------------------------------
// Dictionaries
// ---------------------------------------------------------------------------

// CloneDictionary returns a new map holding the same keys and values as dic.
// The result is never nil.
func CloneDictionary[K comparable, V any](dic map[K]V) map[K]V {
	d := make(map[K]V, len(dic))
	for k, v := range dic {
		d[k] = v
	}
	return d
}

// MergeDictionary returns a new map holding the entries of dic1 and dic2.
// When a key is in both, the value from dic2 is used only if overwrite is true.
func MergeDictionary[K comparable, V any](dic1, dic2 map[K]V, overwrite bool) map[K]V {
	d := CloneDictionary(dic1)
	for k, v := range dic2 {
		if _, exists := d[k]; overwrite || !exists {
			d[k] = v
		}
	}
	return d
}

// GetDictionaryWithType returns, for each exported field of the struct o (or
// of the struct o points to), the name of the field's type, such as "int",
// "[]string" or "map[string]int". If removePackagePrefix is true, package
// qualifiers are removed ("time.Time" becomes "Time"), as the C# version
// removed "System.". propertiesToInclude limits the fields; nil means all.
func GetDictionaryWithType(o any, propertiesToInclude []string, removePackagePrefix bool) map[string]string {
	dic := map[string]string{}
	v, ok := structValue(o)
	if !ok {
		return dic
	}
	for _, f := range reflect.VisibleFields(v.Type()) {
		if isEmbeddedStruct(f) || !f.IsExported() || !included(propertiesToInclude, f.Name) {
			continue
		}
		typeName := f.Type.String()
		if removePackagePrefix {
			typeName = stripPackagePrefix(typeName)
		}
		dic[f.Name] = typeName
	}
	return dic
}

// GetDictionary returns the fields of o as a map from field name to value.
//
//   - If o is a map[string]any, a filtered copy of it is returned.
//   - If o is a struct or a pointer to a struct, its exported fields are
//     returned, including fields promoted from embedded structs. With
//     allProperties, unexported fields are included as well.
//   - Anything else gives an empty map.
//
// propertiesToInclude limits the fields; nil means all. With allowDuplicate,
// fields hidden by a field of the same name in an outer struct are included
// too, renamed "Name_<n>" where n is the number of entries already in the map.
func GetDictionary(o any, propertiesToInclude []string, allProperties bool, allowDuplicate bool) map[string]any {
	dic := map[string]any{}

	if m, ok := o.(map[string]any); ok {
		for k, v := range m {
			if included(propertiesToInclude, k) {
				dic[k] = v
			}
		}
		return dic
	}

	v, ok := structValue(o)
	if !ok {
		return dic
	}

	add := func(f reflect.StructField, fv reflect.Value) {
		if (!f.IsExported() && !allProperties) || !included(propertiesToInclude, f.Name) {
			return
		}
		name := f.Name
		if _, exists := dic[name]; exists {
			if !allowDuplicate {
				return
			}
			name = fmt.Sprintf("%s_%d", name, len(dic))
		}
		dic[name] = valueInterface(fv)
	}

	if allowDuplicate {
		walkAllFields(v, add)
		return dic
	}
	for _, f := range reflect.VisibleFields(v.Type()) {
		if isEmbeddedStruct(f) {
			continue // its fields are listed on their own
		}
		fv, err := v.FieldByIndexErr(f.Index)
		if err != nil {
			continue // promoted through a nil embedded pointer
		}
		add(f, fv)
	}
	return dic
}

// walkAllFields visits every field of the struct v, including fields of
// embedded structs that are hidden by an outer field of the same name. The
// fields of a struct are visited before those of the structs it embeds.
func walkAllFields(v reflect.Value, visit func(reflect.StructField, reflect.Value)) {
	t := v.Type()
	var embedded []reflect.Value
	for i := 0; i < t.NumField(); i++ {
		f, fv := t.Field(i), v.Field(i)
		if isEmbeddedStruct(f) {
			if fv.Kind() == reflect.Pointer {
				if fv.IsNil() {
					continue
				}
				fv = fv.Elem()
			}
			embedded = append(embedded, fv)
			continue
		}
		visit(f, fv)
	}
	for _, e := range embedded {
		walkAllFields(e, visit)
	}
}

// ---------------------------------------------------------------------------
// Properties (struct fields)
// ---------------------------------------------------------------------------

// PatchPoco sets each field of o named by a key of dic to the key's value.
// Keys that are not exported fields of o are skipped. o must be a pointer to
// a struct.
func PatchPoco(o any, dic map[string]any) error {
	for name, value := range dic {
		if PropertyExist(o, name) {
			if err := SetProperty(o, name, value, false); err != nil {
				return err
			}
		}
	}
	return nil
}

// PropertyExist reports whether o, a struct or a pointer to one, has an
// exported field named propertyName (case-sensitive).
func PropertyExist(o any, propertyName string) bool {
	v, ok := structValue(o)
	if !ok {
		return false
	}
	f, ok := v.Type().FieldByName(propertyName)
	return ok && f.IsExported()
}

// MethodExist reports whether o has an exported method named methodName,
// with a value or a pointer receiver.
func MethodExist(o any, methodName string) bool {
	if o == nil {
		return false
	}
	t := reflect.TypeOf(o)
	if _, ok := t.MethodByName(methodName); ok {
		return true
	}
	if t.Kind() != reflect.Pointer {
		_, ok := reflect.PointerTo(t).MethodByName(methodName)
		return ok
	}
	return false
}

// GetProperty returns the value of the field propertyName of o, a struct or a
// pointer to one. With isPrivate false only exported fields are found; with
// isPrivate true only unexported ones, as the C# version looked up only
// non-public members. defaultValue is returned when the field is not found.
func GetProperty(o any, propertyName string, defaultValue any, isPrivate bool) any {
	v, ok := structValue(o)
	if !ok {
		return defaultValue
	}
	f, ok := v.Type().FieldByName(propertyName)
	if !ok || f.IsExported() == isPrivate {
		return defaultValue
	}
	fv, err := v.FieldByIndexErr(f.Index)
	if err != nil {
		return defaultValue
	}
	return valueInterface(fv)
}

// SetProperty sets the exported field propertyName (case-insensitive) of o,
// which must be a pointer to a struct. A nil value is ignored unless setIfNull
// is true, in which case the field is set to its zero value. Numeric values
// are converted to the field's type when no precision is lost.
func SetProperty(o any, propertyName string, value any, setIfNull bool) error {
	if o == nil {
		return errors.New("SetProperty: parameter o cannot be nil")
	}
	if value == nil && !setIfNull {
		return nil
	}
	v, err := pointerToStruct(o)
	if err != nil {
		return fmt.Errorf("SetProperty: %w", err)
	}
	f, ok := findExportedField(v.Type(), propertyName)
	if !ok {
		return fmt.Errorf("SetProperty: type %v has no exported field %q", v.Type(), propertyName)
	}
	fv, err := v.FieldByIndexErr(f.Index)
	if err != nil {
		return fmt.Errorf("SetProperty: field %q: %w", f.Name, err)
	}
	if !fv.CanSet() {
		return fmt.Errorf("SetProperty: field %q cannot be set", f.Name)
	}
	cv, err := convertValue(value, f.Type)
	if err != nil {
		return fmt.Errorf("SetProperty: field %q: %w", f.Name, err)
	}
	fv.Set(cv)
	return nil
}

// findExportedField finds an exported field by name, preferring an exact
// match over a case-insensitive one.
func findExportedField(t reflect.Type, name string) (reflect.StructField, bool) {
	if f, ok := t.FieldByName(name); ok && f.IsExported() {
		return f, true
	}
	for _, f := range reflect.VisibleFields(t) {
		if f.IsExported() && strings.EqualFold(f.Name, name) {
			return f, true
		}
	}
	return reflect.StructField{}, false
}

// ---------------------------------------------------------------------------
// Path evaluation
// ---------------------------------------------------------------------------

// EvaluationPathItem is one step of EvaluatePath: a field name and its value.
type EvaluationPathItem struct {
	Name  string
	Value any
}

// String returns "Name:value" for numbers, strings and booleans,
// "Name:[TypeName]" for other values, and "Name:null" for nil.
func (i EvaluationPathItem) String() string {
	r := i.Name + ":"
	if i.Value == nil {
		return r + "null"
	}
	t := reflect.TypeOf(i.Value)
	k := t.Kind()
	if k == reflect.Bool || k == reflect.String || isNumberKind(k) {
		return r + fmt.Sprint(i.Value)
	}
	return r + "[" + stripPackagePrefix(t.String()) + "]"
}

// EvaluationPathItems is the result of EvaluatePath.
type EvaluationPathItems []EvaluationPathItem

// String concatenates the String of every item.
func (items EvaluationPathItems) String() string {
	var sb strings.Builder
	for _, i := range items {
		sb.WriteString(i.String())
	}
	return sb.String()
}

// EvaluatePath follows a dotted path of exported field names from o, such as
// "Customer.Address.City", and returns the value found at each step. Once a
// step is not found, it and the following steps have a nil Value.
func EvaluatePath(o any, path string) EvaluationPathItems {
	r := EvaluationPathItems{}
	current := o
	for _, part := range strings.Split(path, ".") {
		v := GetProperty(current, part, nil, false)
		r = append(r, EvaluationPathItem{Name: part, Value: v})
		current = v
	}
	return r
}

// ---------------------------------------------------------------------------
// Indexers
// ---------------------------------------------------------------------------

// GetIndexer returns instance[index] for a map, slice, array or string
// (or a pointer to one). A missing map key or an index out of range is an error.
func GetIndexer(instance any, index any) (any, error) {
	v, err := indexable(instance)
	if err != nil {
		return nil, fmt.Errorf("GetIndexer: %w", err)
	}
	switch v.Kind() {
	case reflect.Map:
		k, err := convertValue(index, v.Type().Key())
		if err != nil {
			return nil, fmt.Errorf("GetIndexer: key: %w", err)
		}
		e := v.MapIndex(k)
		if !e.IsValid() {
			return nil, fmt.Errorf("GetIndexer: key %v not found", index)
		}
		return valueInterface(e), nil
	default: // slice, array, string
		i, err := toIndex(index, v.Len())
		if err != nil {
			return nil, fmt.Errorf("GetIndexer: %w", err)
		}
		return valueInterface(v.Index(i)), nil
	}
}

// SetIndexer sets instance[index] = value for a map or a slice, or for an
// array through a pointer to it.
func SetIndexer(instance any, index any, value any) error {
	v, err := indexable(instance)
	if err != nil {
		return fmt.Errorf("SetIndexer: %w", err)
	}
	switch v.Kind() {
	case reflect.Map:
		if v.IsNil() {
			return errors.New("SetIndexer: map is nil")
		}
		k, err := convertValue(index, v.Type().Key())
		if err != nil {
			return fmt.Errorf("SetIndexer: key: %w", err)
		}
		val, err := convertValue(value, v.Type().Elem())
		if err != nil {
			return fmt.Errorf("SetIndexer: value: %w", err)
		}
		v.SetMapIndex(k, val)
		return nil
	case reflect.Slice, reflect.Array:
		i, err := toIndex(index, v.Len())
		if err != nil {
			return fmt.Errorf("SetIndexer: %w", err)
		}
		e := v.Index(i)
		if !e.CanSet() {
			return fmt.Errorf("SetIndexer: element of %v cannot be set; pass a pointer to the array", v.Type())
		}
		val, err := convertValue(value, e.Type())
		if err != nil {
			return fmt.Errorf("SetIndexer: value: %w", err)
		}
		e.Set(val)
		return nil
	default:
		return fmt.Errorf("SetIndexer: type %v cannot be set by index", v.Type())
	}
}

// indexable returns the map, slice, array or string held by instance,
// following pointers.
func indexable(instance any) (reflect.Value, error) {
	if instance == nil {
		return reflect.Value{}, errors.New("instance nil has no indexer")
	}
	v := reflect.ValueOf(instance)
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return reflect.Value{}, errors.New("instance nil has no indexer")
		}
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.Map, reflect.Slice, reflect.Array, reflect.String:
		return v, nil
	}
	return reflect.Value{}, fmt.Errorf("type %v has no indexer", reflect.TypeOf(instance))
}

// toIndex checks that index is an integer in [0, length).
func toIndex(index any, length int) (int, error) {
	v := reflect.ValueOf(index)
	var i int64
	switch k := v.Kind(); {
	case isSignedKind(k):
		i = v.Int()
	case isUnsignedKind(k):
		u := v.Uint()
		if u > math.MaxInt64 {
			return 0, fmt.Errorf("index %d out of range [0, %d)", u, length)
		}
		i = int64(u)
	default:
		return 0, fmt.Errorf("index must be an integer, not %T", index)
	}
	if i < 0 || i >= int64(length) {
		return 0, fmt.Errorf("index %d out of range [0, %d)", i, length)
	}
	return int(i), nil
}

// ---------------------------------------------------------------------------
// Methods and functions
// ---------------------------------------------------------------------------

// ExecuteMethod calls the exported method named method on instance with the
// given parameters. Methods with a pointer receiver are found on a struct
// value too, but they then run on a copy: pass a pointer to see their changes.
//
// The results are returned this way: if the method's last result is an error,
// it becomes the returned error. Of the remaining results, none gives nil, one
// gives that value, and more give a []any.
func ExecuteMethod(instance any, method string, parameters ...any) (any, error) {
	if instance == nil {
		return nil, fmt.Errorf("ExecuteMethod: cannot call %s on nil", method)
	}
	v := reflect.ValueOf(instance)
	m := v.MethodByName(method)
	if !m.IsValid() && v.Kind() != reflect.Pointer {
		p := reflect.New(v.Type())
		p.Elem().Set(v)
		m = p.MethodByName(method)
	}
	if !m.IsValid() {
		return nil, fmt.Errorf("ExecuteMethod: type %v has no exported method %s", v.Type(), method)
	}
	return callFunc(m, method, parameters)
}

// ExecuteFunction calls the function fn with the given parameters. It stands
// in for C# ExecuteStaticMethod: in Go, a package-level function plays the
// part of a static method. Results are returned as by ExecuteMethod.
func ExecuteFunction(fn any, parameters ...any) (any, error) {
	v := reflect.ValueOf(fn)
	if v.Kind() != reflect.Func || v.IsNil() {
		return nil, fmt.Errorf("ExecuteFunction: %T is not a function", fn)
	}
	return callFunc(v, "function", parameters)
}

var errorType = reflect.TypeFor[error]()

func callFunc(fn reflect.Value, name string, parameters []any) (any, error) {
	ft := fn.Type()
	n := ft.NumIn()
	if ft.IsVariadic() {
		if len(parameters) < n-1 {
			return nil, fmt.Errorf("%s: expects at least %d parameters, got %d", name, n-1, len(parameters))
		}
	} else if len(parameters) != n {
		return nil, fmt.Errorf("%s: expects %d parameters, got %d", name, n, len(parameters))
	}

	args := make([]reflect.Value, len(parameters))
	for i, p := range parameters {
		var pt reflect.Type
		if ft.IsVariadic() && i >= n-1 {
			pt = ft.In(n - 1).Elem()
		} else {
			pt = ft.In(i)
		}
		a, err := convertValue(p, pt)
		if err != nil {
			return nil, fmt.Errorf("%s: parameter %d: %w", name, i, err)
		}
		args[i] = a
	}

	out := fn.Call(args)

	var err error
	if len(out) > 0 && out[len(out)-1].Type() == errorType {
		if e := out[len(out)-1]; !e.IsNil() {
			err = e.Interface().(error)
		}
		out = out[:len(out)-1]
	}
	switch len(out) {
	case 0:
		return nil, err
	case 1:
		return out[0].Interface(), err
	}
	results := make([]any, len(out))
	for i, o := range out {
		results[i] = o.Interface()
	}
	return results, err
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// GetListType returns the element type of a slice or array type, or nil.
func GetListType(t reflect.Type) reflect.Type {
	if t != nil && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) {
		return t.Elem()
	}
	return nil
}

// GetDictionaryType returns the key and value types of a map type. ok is false
// if t is not a map type.
func GetDictionaryType(t reflect.Type) (keyType, valueType reflect.Type, ok bool) {
	if !IsDictionaryOfKV(t) {
		return nil, nil, false
	}
	return t.Key(), t.Elem(), true
}

// IsDictionaryOfKV reports whether t is a map type.
func IsDictionaryOfKV(t reflect.Type) bool {
	return t != nil && t.Kind() == reflect.Map
}

// IsTypeListOfT reports whether t is a slice type.
func IsTypeListOfT(t reflect.Type) bool {
	return t != nil && t.Kind() == reflect.Slice
}

// ---------------------------------------------------------------------------
// AssertPoco
// ---------------------------------------------------------------------------

// AssertPoco checks that each field of expected (a struct, a pointer to one
// or a map[string]any) has the same value in source. It returns nil if all
// match, otherwise an error listing every mismatch.
//
// An expected *regexp.Regexp must match the actual value's text. Numbers are
// compared by value whatever their types (3 equals int64(3) and 3.0),
// time.Time values with Equal, and anything else with reflect.DeepEqual or,
// failing that, by comparing their fmt.Sprint text (as C# compared ToString).
//
// The C# version took a throwException flag; in Go the error is the result.
func AssertPoco(source any, expected any) error {
	expectedValues := GetDictionary(expected, nil, false, false)
	var sb strings.Builder
	fmt.Fprintf(&sb, "Assert Object: %s:\n", typeShortName(source))
	errorCount := 0

	for _, name := range slices.Sorted(maps.Keys(expectedValues)) {
		expectedValue := expectedValues[name]
		if !PropertyExist(source, name) {
			fmt.Fprintf(&sb, "Property: %s, not found\n", name)
			errorCount++
			continue
		}
		actualValue := GetProperty(source, name, nil, false)

		if re, ok := expectedValue.(*regexp.Regexp); ok {
			if !re.MatchString(fmt.Sprint(actualValue)) {
				fmt.Fprintf(&sb, "Property: %s, expected:%v, actual:%v\n", name, re, actualValue)
				errorCount++
			}
			continue
		}
		if !valuesEqual(expectedValue, actualValue) {
			fmt.Fprintf(&sb, "Property: %s, expected:%v, actual:%v\n", name, expectedValue, actualValue)
			errorCount++
		}
	}

	if errorCount > 0 {
		return errors.New(sb.String())
	}
	return nil
}

func valuesEqual(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
	if isNumberKind(va.Kind()) && isNumberKind(vb.Kind()) {
		return numbersEqual(va, vb)
	}
	if ta, ok := a.(time.Time); ok {
		if tb, ok := b.(time.Time); ok {
			return ta.Equal(tb)
		}
	}
	if reflect.DeepEqual(a, b) {
		return true
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}

func numbersEqual(a, b reflect.Value) bool {
	ka, kb := a.Kind(), b.Kind()
	switch {
	case ka == reflect.Float32 || kb == reflect.Float32:
		return float32(toFloat64(a)) == float32(toFloat64(b))
	case isFloatKind(ka) || isFloatKind(kb):
		return toFloat64(a) == toFloat64(b)
	case isSignedKind(ka) && isSignedKind(kb):
		return a.Int() == b.Int()
	case isUnsignedKind(ka) && isUnsignedKind(kb):
		return a.Uint() == b.Uint()
	case isSignedKind(ka):
		return a.Int() >= 0 && uint64(a.Int()) == b.Uint()
	default:
		return b.Int() >= 0 && uint64(b.Int()) == a.Uint()
	}
}

func toFloat64(v reflect.Value) float64 {
	switch k := v.Kind(); {
	case isSignedKind(k):
		return float64(v.Int())
	case isUnsignedKind(k):
		return float64(v.Uint())
	default:
		return v.Float()
	}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func isSignedKind(k reflect.Kind) bool   { return k >= reflect.Int && k <= reflect.Int64 }
func isUnsignedKind(k reflect.Kind) bool { return k >= reflect.Uint && k <= reflect.Uintptr }
func isFloatKind(k reflect.Kind) bool    { return k == reflect.Float32 || k == reflect.Float64 }
func isNumberKind(k reflect.Kind) bool {
	return isSignedKind(k) || isUnsignedKind(k) || isFloatKind(k)
}

func included(propertiesToInclude []string, name string) bool {
	return propertiesToInclude == nil || slices.Contains(propertiesToInclude, name)
}

// isEmbeddedStruct reports whether f is an embedded struct or pointer to
// struct, whose fields are promoted into the outer struct.
func isEmbeddedStruct(f reflect.StructField) bool {
	if !f.Anonymous {
		return false
	}
	t := f.Type
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Kind() == reflect.Struct
}

// structValue returns the struct held by o, following pointers. The result is
// always addressable, so that unexported fields can be read.
func structValue(o any) (reflect.Value, bool) {
	v := reflect.ValueOf(o)
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return reflect.Value{}, false
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	if !v.CanAddr() {
		c := reflect.New(v.Type()).Elem()
		c.Set(v)
		v = c
	}
	return v, true
}

// pointerToStruct returns the struct o points to, so that its fields can be set.
func pointerToStruct(o any) (reflect.Value, error) {
	v := reflect.ValueOf(o)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return reflect.Value{}, fmt.Errorf("%T is not a non-nil pointer to a struct", o)
	}
	return v.Elem(), nil
}

// valueInterface returns v as an any, including values read through
// unexported fields, which reflect does not hand out directly.
func valueInterface(v reflect.Value) any {
	if !v.IsValid() {
		return nil
	}
	if v.CanInterface() {
		return v.Interface()
	}
	if v.CanAddr() {
		return reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem().Interface()
	}
	return nil
}

// convertValue returns x as a value of type t. nil gives the zero value of t.
// Numbers are converted between numeric types when no precision is lost, and
// values are converted between types of the same kind (string to a named
// string type, for example).
func convertValue(x any, t reflect.Type) (reflect.Value, error) {
	if x == nil {
		return reflect.Zero(t), nil
	}
	v := reflect.ValueOf(x)
	if v.Type().AssignableTo(t) {
		return v, nil
	}
	if isNumberKind(v.Kind()) && isNumberKind(t.Kind()) {
		if isSignedKind(v.Kind()) && isUnsignedKind(t.Kind()) && v.Int() < 0 {
			return reflect.Value{}, fmt.Errorf("%v does not fit in %v", x, t)
		}
		c := v.Convert(t)
		if isUnsignedKind(v.Kind()) && isSignedKind(t.Kind()) && c.Int() < 0 {
			return reflect.Value{}, fmt.Errorf("%v does not fit in %v", x, t)
		}
		if !c.Convert(v.Type()).Equal(v) {
			return reflect.Value{}, fmt.Errorf("%v does not fit in %v", x, t)
		}
		return c, nil
	}
	if v.Kind() == t.Kind() && v.Type().ConvertibleTo(t) {
		return v.Convert(t), nil
	}
	return reflect.Value{}, fmt.Errorf("cannot use %v (%T) as %v", x, x, t)
}

// packagePrefix matches package qualifiers in type names, such as "time." in
// "[]time.Time" or "github.com/a/b." in "*github.com/a/b.T".
var packagePrefix = regexp.MustCompile(`[\w./\-]+\.`)

func stripPackagePrefix(typeName string) string {
	return packagePrefix.ReplaceAllString(typeName, "")
}

func typeShortName(o any) string {
	t := reflect.TypeOf(o)
	if t == nil {
		return "nil"
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return stripPackagePrefix(t.String())
}
