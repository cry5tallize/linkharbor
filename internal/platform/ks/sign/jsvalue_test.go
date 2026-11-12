package sign

import (
	"reflect"
	"testing"
)

// Expected values were produced by Node and are repeated verbatim from the
// reference implementation's self-test, so a regression here means the Go port
// diverged from the browser.

func TestNumberToString(t *testing.T) {
	cases := []struct {
		value float64
		want  string
	}{
		{0, "0"},
		{-0.0, "0"},
		{1, "1"},
		{-1, "-1"},
		{1.0, "1"},
		{2.5, "2.5"},
		{-0.5, "-0.5"},
		{0.1, "0.1"},
		{1e21, "1e+21"},
		{1e-6, "0.000001"},
		{1e-7, "1e-7"},
		{1e-8, "1e-8"},
		{2147483647, "2147483647"},
		{4294967295, "4294967295"},
		{9007199254740991, "9007199254740991"},
		{9007199254740993, "9007199254740992"}, // beyond 2^53, loses precision like JS
		{1.2345678901234568e+29, "1.2345678901234568e+29"},
		{123456.789, "123456.789"},
		{1e300, "1e+300"},
		{5e-324, "5e-324"},
		{100, "100"},
		{20, "20"},
	}
	for _, testCase := range cases {
		if got := NumberToString(testCase.value); got != testCase.want {
			t.Errorf("NumberToString(%v) = %q, want %q", testCase.value, got, testCase.want)
		}
	}
}

func TestToString(t *testing.T) {
	cases := []struct {
		value any
		want  string
	}{
		{nil, "null"},
		{true, "true"},
		{false, "false"},
		{"", ""},
		{"a", "a"},
		{[]any{1, 2}, "1,2"},
		{[]any{1, nil, 2}, "1,,2"},
		{[]any{[]any{1, 2}, 3}, "1,2,3"},
		{[]any{}, ""},
		{Object{}, "[object Object]"},
		{[]any{Object{}}, "[object Object]"},
	}
	for _, testCase := range cases {
		if got := ToString(testCase.value); got != testCase.want {
			t.Errorf("ToString(%v) = %q, want %q", testCase.value, got, testCase.want)
		}
	}
}

func TestJSONStringify(t *testing.T) {
	cases := []struct {
		value any
		want  string
	}{
		{
			// Integer-index keys sort first and ascending; the rest keep
			// insertion order. "01" and "-1" are ordinary keys.
			NewObject("b", 1, "2", 2, "a", 3, "10", 4, "1", 5, "01", 6, "-1", 7),
			`{"1":5,"2":2,"10":4,"b":1,"a":3,"01":6,"-1":7}`,
		},
		{
			NewObject("pcursor", 2.5, "k-1", 20, "0", "#hash"),
			`{"0":"#hash","pcursor":2.5,"k-1":20}`,
		},
		{
			NewObject("x", 1.0, "y", 1e-7, "z", []any{1.0, nil}),
			`{"x":1,"y":1e-7,"z":[1,null]}`,
		},
		{
			NewObject("s", "中文😀", "t", "a\"b\\c\nd"),
			`{"s":"中文😀","t":"a\"b\\c\nd"}`,
		},
	}
	for _, testCase := range cases {
		if got := JSONStringify(testCase.value); got != testCase.want {
			t.Errorf("JSONStringify = %q, want %q", got, testCase.want)
		}
	}
}

func TestSortByCodeUnit(t *testing.T) {
	input := []string{"😀key", "\uf000key", "𝄞clef", "\ue000tail", "a", "z"}
	want := []string{"a", "z", "𝄞clef", "😀key", "\ue000tail", "\uf000key"}
	SortByCodeUnit(input)
	if !reflect.DeepEqual(input, want) {
		t.Fatalf("SortByCodeUnit = %q, want %q", input, want)
	}
}

func TestObjectKeepsPositionOnOverwrite(t *testing.T) {
	object := NewObject("a", 1, "b", 2)
	object = object.Set("a", 9)
	if got := JSONStringify(object); got != `{"a":9,"b":2}` {
		t.Fatalf("overwriting a key must keep its position, got %s", got)
	}
}
