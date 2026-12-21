package DynamicSugar

import (
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Test types
// ---------------------------------------------------------------------------

type testBase struct {
	ID int
}

type testPerson struct {
	testBase
	Name   string
	Age    int
	secret string
}

func (p testPerson) Hello(name string) string { return "Hello " + name + ", I am " + p.Name }

func (p *testPerson) Birthday() int {
	p.Age++
	return p.Age
}

func (p testPerson) Divide(a, b int) (int, error) {
	if b == 0 {
		return 0, errors.New("division by zero")
	}
	return a / b, nil
}

func (p testPerson) Sum(values ...int) int {
	total := 0
	for _, v := range values {
		total += v
	}
	return total
}

func (p testPerson) MinMax(a, b int) (int, int) { return min(a, b), max(a, b) }

type testShadow struct {
	testBase
	ID string
}

type testAddress struct {
	City string
}

type testCustomer struct {
	Name    string
	Address *testAddress
}

type testOrder struct {
	Customer *testCustomer
}

type testTypes struct {
	When  time.Time
	Times []time.Time
	Count map[string]int
	Tags  []string
	note  string
}

type testAnimal interface{ Sound() string }

type testDog struct{}

func (d *testDog) Sound() string { return "woof" }

func newPerson() testPerson {
	return testPerson{testBase: testBase{ID: 7}, Name: "Ann", Age: 30, secret: "s3cr3t"}
}

// ---------------------------------------------------------------------------
// Call stack
// ---------------------------------------------------------------------------

func trace() string { return GetStackCall() }

func TestGetStackCall(t *testing.T) {
	got := trace()
	if !strings.Contains(got, "fgo/DynamicSugar.TestGetStackCall -> ") {
		t.Errorf("GetStackCall() = %q, want it to contain TestGetStackCall", got)
	}
	if strings.Contains(got, ".trace -> ") {
		t.Errorf("GetStackCall() = %q, should not contain trace", got)
	}
}

func TestGetCallingMethod_Self(t *testing.T) {
	got := GetCallingMethod()
	if got != "fgo/DynamicSugar.TestGetCallingMethod_Self" {
		t.Errorf("GetCallingMethod() = %q", got)
	}
}

func whoCalledMe() string { return GetCallingMethod("whoCalledMe") }

func TestGetCallingMethod_IgnoresNames(t *testing.T) {
	got := whoCalledMe()
	if got != "fgo/DynamicSugar.TestGetCallingMethod_IgnoresNames" {
		t.Errorf("whoCalledMe() = %q", got)
	}
}

func TestShortFuncName(t *testing.T) {
	cases := map[string]string{
		"fgo/DynamicSugar.Func":        "Func",
		"fgo/DynamicSugar.(*T).Method": "Method",
		"fgo/DynamicSugar.List[...]":   "List",
		"github.com/a/b.Func.func1":    "func1",
		"main":                         "main",
	}
	for in, want := range cases {
		if got := shortFuncName(in); got != want {
			t.Errorf("shortFuncName(%q) = %q, want %q", in, got, want)
		}
	}
}

// ---------------------------------------------------------------------------
// Instances
// ---------------------------------------------------------------------------

func TestConstructor(t *testing.T) {
	o := Constructor(reflect.TypeFor[testPerson]())
	p, ok := o.(*testPerson)
	if !ok {
		t.Fatalf("Constructor returned %T, want *testPerson", o)
	}
	if p.Name != "" || p.Age != 0 {
		t.Errorf("Constructor returned %+v, want zero value", *p)
	}
	if Constructor(nil) != nil {
		t.Error("Constructor(nil) should return nil")
	}
}

func TestConstructorAs(t *testing.T) {
	a, err := ConstructorAs[testAnimal](reflect.TypeFor[testDog]())
	if err != nil {
		t.Fatal(err)
	}
	if a.Sound() != "woof" {
		t.Errorf("Sound() = %q", a.Sound())
	}

	if _, err := ConstructorAs[testAnimal](reflect.TypeFor[testPerson]()); err == nil {
		t.Error("ConstructorAs with a type that does not implement the interface should fail")
	}
}

// ---------------------------------------------------------------------------
// Dictionaries
// ---------------------------------------------------------------------------

func TestCloneDictionary(t *testing.T) {
	src := map[string]int{"a": 1, "b": 2}
	clone := CloneDictionary(src)
	if !reflect.DeepEqual(clone, src) {
		t.Fatalf("clone = %v, want %v", clone, src)
	}
	clone["a"] = 100
	if src["a"] != 1 {
		t.Error("changing the clone changed the source")
	}
	if CloneDictionary[string, int](nil) == nil {
		t.Error("CloneDictionary(nil) should return an empty, non-nil map")
	}
}

func TestMergeDictionary(t *testing.T) {
	d1 := map[string]int{"a": 1, "b": 2}
	d2 := map[string]int{"b": 20, "c": 30}

	got := MergeDictionary(d1, d2, false)
	want := map[string]int{"a": 1, "b": 2, "c": 30}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("no overwrite: got %v, want %v", got, want)
	}

	got = MergeDictionary(d1, d2, true)
	want = map[string]int{"a": 1, "b": 20, "c": 30}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("overwrite: got %v, want %v", got, want)
	}

	if d1["b"] != 2 || len(d1) != 2 {
		t.Error("MergeDictionary changed dic1")
	}
}

func TestGetDictionary_Struct(t *testing.T) {
	got := GetDictionary(newPerson(), nil, false, false)
	want := map[string]any{"ID": 7, "Name": "Ann", "Age": 30}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestGetDictionary_Pointer(t *testing.T) {
	p := newPerson()
	got := GetDictionary(&p, nil, false, false)
	want := map[string]any{"ID": 7, "Name": "Ann", "Age": 30}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestGetDictionary_AllProperties(t *testing.T) {
	got := GetDictionary(newPerson(), nil, true, false)
	want := map[string]any{"ID": 7, "Name": "Ann", "Age": 30, "secret": "s3cr3t"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestGetDictionary_PropertiesToInclude(t *testing.T) {
	got := GetDictionary(newPerson(), []string{"Name", "Missing"}, false, false)
	want := map[string]any{"Name": "Ann"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestGetDictionary_Map(t *testing.T) {
	src := map[string]any{"a": 1, "b": "two"}
	got := GetDictionary(src, []string{"b"}, false, false)
	want := map[string]any{"b": "two"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestGetDictionary_NotAStruct(t *testing.T) {
	if got := GetDictionary(42, nil, false, false); len(got) != 0 {
		t.Errorf("got %v, want empty", got)
	}
	if got := GetDictionary(nil, nil, false, false); len(got) != 0 {
		t.Errorf("got %v, want empty", got)
	}
}

func TestGetDictionary_AllowDuplicate(t *testing.T) {
	s := testShadow{testBase: testBase{ID: 7}, ID: "outer"}

	got := GetDictionary(s, nil, false, false)
	want := map[string]any{"ID": "outer"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("without duplicates: got %v, want %v", got, want)
	}

	got = GetDictionary(s, nil, false, true)
	want = map[string]any{"ID": "outer", "ID_1": 7}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("with duplicates: got %v, want %v", got, want)
	}
}

func TestGetDictionaryWithType(t *testing.T) {
	got := GetDictionaryWithType(testTypes{}, nil, false)
	want := map[string]string{
		"When":  "time.Time",
		"Times": "[]time.Time",
		"Count": "map[string]int",
		"Tags":  "[]string",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	got = GetDictionaryWithType(testTypes{}, []string{"When", "Times"}, true)
	want = map[string]string{"When": "Time", "Times": "[]Time"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("removePackagePrefix: got %v, want %v", got, want)
	}
}

// ---------------------------------------------------------------------------
// Properties
// ---------------------------------------------------------------------------

func TestPropertyExist(t *testing.T) {
	p := newPerson()
	for _, name := range []string{"Name", "Age", "ID"} {
		if !PropertyExist(p, name) {
			t.Errorf("PropertyExist(%q) = false", name)
		}
	}
	for _, name := range []string{"name", "secret", "Missing"} {
		if PropertyExist(p, name) {
			t.Errorf("PropertyExist(%q) = true", name)
		}
	}
	if PropertyExist(nil, "Name") {
		t.Error("PropertyExist(nil) = true")
	}
}

func TestMethodExist(t *testing.T) {
	p := newPerson()
	if !MethodExist(p, "Hello") {
		t.Error("Hello not found")
	}
	if !MethodExist(p, "Birthday") {
		t.Error("Birthday (pointer receiver) not found on value")
	}
	if !MethodExist(&p, "Birthday") {
		t.Error("Birthday not found on pointer")
	}
	if MethodExist(p, "Missing") {
		t.Error("Missing found")
	}
	if MethodExist(nil, "Hello") {
		t.Error("MethodExist(nil) = true")
	}
}

func TestGetProperty(t *testing.T) {
	p := newPerson()
	if got := GetProperty(p, "Name", nil, false); got != "Ann" {
		t.Errorf("Name = %v", got)
	}
	if got := GetProperty(&p, "ID", nil, false); got != 7 {
		t.Errorf("ID = %v", got)
	}
	if got := GetProperty(p, "secret", "default", false); got != "default" {
		t.Errorf("secret (public lookup) = %v, want default", got)
	}
	if got := GetProperty(p, "secret", nil, true); got != "s3cr3t" {
		t.Errorf("secret (private lookup) = %v", got)
	}
	if got := GetProperty(p, "Name", "default", true); got != "default" {
		t.Errorf("Name (private lookup) = %v, want default", got)
	}
	if got := GetProperty(nil, "Name", "default", false); got != "default" {
		t.Errorf("nil object = %v, want default", got)
	}
}

func TestSetProperty(t *testing.T) {
	p := newPerson()

	if err := SetProperty(&p, "name", "Bob", false); err != nil {
		t.Fatal(err)
	}
	if p.Name != "Bob" {
		t.Errorf("Name = %q, want Bob (case-insensitive set)", p.Name)
	}

	if err := SetProperty(&p, "Age", int64(41), false); err != nil {
		t.Fatal(err)
	}
	if p.Age != 41 {
		t.Errorf("Age = %d, want 41", p.Age)
	}

	if err := SetProperty(&p, "ID", 9, false); err != nil {
		t.Fatal(err)
	}
	if p.ID != 9 {
		t.Errorf("ID = %d, want 9 (promoted field)", p.ID)
	}
}

func TestSetProperty_Nil(t *testing.T) {
	p := newPerson()
	if err := SetProperty(&p, "Name", nil, false); err != nil {
		t.Fatal(err)
	}
	if p.Name != "Ann" {
		t.Errorf("nil without setIfNull changed Name to %q", p.Name)
	}
	if err := SetProperty(&p, "Name", nil, true); err != nil {
		t.Fatal(err)
	}
	if p.Name != "" {
		t.Errorf("nil with setIfNull: Name = %q, want empty", p.Name)
	}
}

func TestSetProperty_Errors(t *testing.T) {
	p := newPerson()
	cases := []struct {
		name  string
		o     any
		prop  string
		value any
	}{
		{"nil object", nil, "Name", "x"},
		{"not a pointer", p, "Name", "x"},
		{"missing field", &p, "Missing", "x"},
		{"unexported field", &p, "secret", "x"},
		{"wrong type", &p, "Age", "thirty"},
		{"lossy number", &p, "Age", 3.5},
	}
	for _, c := range cases {
		if err := SetProperty(c.o, c.prop, c.value, false); err == nil {
			t.Errorf("%s: expected an error", c.name)
		}
	}
}

func TestPatchPoco(t *testing.T) {
	p := newPerson()
	err := PatchPoco(&p, map[string]any{"Name": "Zoe", "Age": 25, "Unknown": 1})
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Zoe" || p.Age != 25 {
		t.Errorf("got %+v", p)
	}
}

// ---------------------------------------------------------------------------
// Path evaluation
// ---------------------------------------------------------------------------

func TestEvaluatePath(t *testing.T) {
	o := testOrder{Customer: &testCustomer{Name: "Ann", Address: &testAddress{City: "Boston"}}}

	items := EvaluatePath(o, "Customer.Address.City")
	if len(items) != 3 {
		t.Fatalf("got %d items, want 3", len(items))
	}
	if items[2].Value != "Boston" {
		t.Errorf("City = %v", items[2].Value)
	}
	want := "Customer:[*testCustomer]Address:[*testAddress]City:Boston"
	if got := items.String(); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestEvaluatePath_Missing(t *testing.T) {
	o := testOrder{Customer: &testCustomer{Name: "Ann"}}
	items := EvaluatePath(o, "Customer.Missing.City")
	want := "Customer:[*testCustomer]Missing:nullCity:null"
	if got := items.String(); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

// ---------------------------------------------------------------------------
// Indexers
// ---------------------------------------------------------------------------

func TestGetIndexer(t *testing.T) {
	m := map[string]int{"a": 1}
	if got, err := GetIndexer(m, "a"); err != nil || got != 1 {
		t.Errorf("map: got %v, %v", got, err)
	}
	if _, err := GetIndexer(m, "missing"); err == nil {
		t.Error("missing key should fail")
	}

	s := []string{"x", "y"}
	if got, err := GetIndexer(s, 1); err != nil || got != "y" {
		t.Errorf("slice: got %v, %v", got, err)
	}
	if got, err := GetIndexer(&s, uint8(0)); err != nil || got != "x" {
		t.Errorf("pointer to slice: got %v, %v", got, err)
	}
	if _, err := GetIndexer(s, 2); err == nil {
		t.Error("index out of range should fail")
	}
	if _, err := GetIndexer(s, "0"); err == nil {
		t.Error("string index on slice should fail")
	}

	if _, err := GetIndexer(newPerson(), 0); err == nil {
		t.Error("struct has no indexer")
	}
	if _, err := GetIndexer(nil, 0); err == nil {
		t.Error("nil has no indexer")
	}
}

func TestSetIndexer(t *testing.T) {
	m := map[string]int64{}
	if err := SetIndexer(m, "a", 5); err != nil {
		t.Fatal(err)
	}
	if m["a"] != 5 {
		t.Errorf("map[a] = %d, want 5", m["a"])
	}

	s := []string{"x", "y"}
	if err := SetIndexer(s, 0, "z"); err != nil {
		t.Fatal(err)
	}
	if s[0] != "z" {
		t.Errorf("s[0] = %q, want z", s[0])
	}

	arr := [2]int{1, 2}
	if err := SetIndexer(arr, 0, 9); err == nil {
		t.Error("setting an array passed by value should fail")
	}
	if err := SetIndexer(&arr, 0, 9); err != nil || arr[0] != 9 {
		t.Errorf("array through pointer: arr = %v, err = %v", arr, err)
	}

	var nilMap map[string]int
	if err := SetIndexer(nilMap, "a", 1); err == nil {
		t.Error("nil map should fail")
	}
	if err := SetIndexer("abc", 0, 'x'); err == nil {
		t.Error("string elements cannot be set")
	}
}

// ---------------------------------------------------------------------------
// Methods and functions
// ---------------------------------------------------------------------------

func TestExecuteMethod(t *testing.T) {
	p := newPerson()

	got, err := ExecuteMethod(p, "Hello", "Bob")
	if err != nil || got != "Hello Bob, I am Ann" {
		t.Errorf("Hello: got %v, %v", got, err)
	}

	got, err = ExecuteMethod(&p, "Birthday")
	if err != nil || got != 31 || p.Age != 31 {
		t.Errorf("Birthday: got %v, %v, Age = %d", got, err, p.Age)
	}

	got, err = ExecuteMethod(p, "Sum", 1, 2, 3)
	if err != nil || got != 6 {
		t.Errorf("Sum: got %v, %v", got, err)
	}

	got, err = ExecuteMethod(p, "Divide", 10, 2)
	if err != nil || got != 5 {
		t.Errorf("Divide: got %v, %v", got, err)
	}

	got, err = ExecuteMethod(p, "MinMax", 5, 2)
	if err != nil || !reflect.DeepEqual(got, []any{2, 5}) {
		t.Errorf("MinMax: got %v, %v", got, err)
	}
}

func TestExecuteMethod_PointerReceiverOnValue(t *testing.T) {
	p := newPerson()
	got, err := ExecuteMethod(p, "Birthday")
	if err != nil || got != 31 {
		t.Errorf("Birthday: got %v, %v", got, err)
	}
	if p.Age != 30 {
		t.Errorf("Age = %d, want 30: the method should run on a copy", p.Age)
	}
}

func TestExecuteMethod_Errors(t *testing.T) {
	p := newPerson()

	if _, err := ExecuteMethod(p, "Divide", 1, 0); err == nil || err.Error() != "division by zero" {
		t.Errorf("Divide by zero: err = %v", err)
	}
	if _, err := ExecuteMethod(p, "Missing"); err == nil {
		t.Error("missing method should fail")
	}
	if _, err := ExecuteMethod(p, "Hello"); err == nil {
		t.Error("missing parameter should fail")
	}
	if _, err := ExecuteMethod(p, "Hello", 42); err == nil {
		t.Error("wrong parameter type should fail")
	}
	if _, err := ExecuteMethod(nil, "Hello"); err == nil {
		t.Error("nil instance should fail")
	}
}

func TestExecuteFunction(t *testing.T) {
	got, err := ExecuteFunction(strings.ToUpper, "abc")
	if err != nil || got != "ABC" {
		t.Errorf("ToUpper: got %v, %v", got, err)
	}
	if _, err := ExecuteFunction(42); err == nil {
		t.Error("non-function should fail")
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

func TestTypeHelpers(t *testing.T) {
	sliceType := reflect.TypeFor[[]string]()
	mapType := reflect.TypeFor[map[string]int]()
	intType := reflect.TypeFor[int]()

	if GetListType(sliceType) != reflect.TypeFor[string]() {
		t.Error("GetListType([]string) should be string")
	}
	if GetListType(reflect.TypeFor[[3]int]()) != intType {
		t.Error("GetListType([3]int) should be int")
	}
	if GetListType(intType) != nil || GetListType(nil) != nil {
		t.Error("GetListType of a non-list should be nil")
	}

	k, v, ok := GetDictionaryType(mapType)
	if !ok || k != reflect.TypeFor[string]() || v != intType {
		t.Errorf("GetDictionaryType = %v, %v, %v", k, v, ok)
	}
	if _, _, ok := GetDictionaryType(sliceType); ok {
		t.Error("GetDictionaryType([]string) should not be ok")
	}

	if !IsDictionaryOfKV(mapType) || IsDictionaryOfKV(sliceType) || IsDictionaryOfKV(nil) {
		t.Error("IsDictionaryOfKV is wrong")
	}
	if !IsTypeListOfT(sliceType) || IsTypeListOfT(mapType) || IsTypeListOfT(nil) {
		t.Error("IsTypeListOfT is wrong")
	}
}

// ---------------------------------------------------------------------------
// AssertPoco
// ---------------------------------------------------------------------------

func TestAssertPoco_Match(t *testing.T) {
	p := newPerson()
	expected := map[string]any{
		"Name": regexp.MustCompile(`^A`),
		"Age":  int64(30),
		"ID":   7.0,
	}
	if err := AssertPoco(p, expected); err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	expectedStruct := struct {
		Name string
		Age  int
	}{"Ann", 30}
	if err := AssertPoco(&p, expectedStruct); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestAssertPoco_Mismatch(t *testing.T) {
	p := newPerson()
	err := AssertPoco(p, map[string]any{
		"Name":    "Bob",
		"Age":     30,
		"Missing": 1,
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	msg := err.Error()
	for _, want := range []string{
		"Assert Object: testPerson:",
		"Property: Name, expected:Bob, actual:Ann",
		"Property: Missing, not found",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q should contain %q", msg, want)
		}
	}
	if strings.Contains(msg, "Property: Age") {
		t.Errorf("error %q should not mention Age", msg)
	}
}

func TestAssertPoco_Time(t *testing.T) {
	when := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	o := testTypes{When: when}
	if err := AssertPoco(o, map[string]any{"When": when.In(time.FixedZone("X", 3600))}); err != nil {
		t.Errorf("same instant in another zone should match: %v", err)
	}
}
