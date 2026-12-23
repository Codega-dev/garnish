package structtag

import (
	"reflect"
	"testing"
)

type tagCase struct {
	name string
	tag  string
	key  string
}

var tagCases = []tagCase{
	{"normal", `json:"name"`, "json"},
	{"several keys first", `json:"name" xml:"Name" validate:"required"`, "json"},
	{"several keys middle", `json:"name" xml:"Name" validate:"required"`, "xml"},
	{"several keys last", `json:"name" xml:"Name" validate:"required"`, "validate"},
	{"escaped quote", `json:"a\"b"`, "json"},
	{"escaped backslash and newline", `json:"a\\b\n"`, "json"},
	{"unicode escape", `json:"\u00e9"`, "json"},
	{"missing key", `json:"name"`, "xml"},
	{"malformed unterminated value", `json:"name`, "json"},
	{"malformed missing colon", `json "name"`, "json"},
	{"malformed unquoted value", `json:name`, "json"},
	{"malformed bad escape", `json:"\q"`, "json"},
	{"extra spaces", `   json:"name"    xml:"x"`, "xml"},
	{"leading and trailing spaces", `  json:"name"  `, "json"},
	{"empty tag", ``, "json"},
	{"empty key", `json:"name"`, ""},
	{"empty value", `json:""`, "json"},
	{"garnish key value", `garnish:"column=Email,display=TextInput"`, "garnish"},
}

func TestGetAgreesWithReflectStructTag(t *testing.T) {
	for _, tc := range tagCases {
		t.Run(tc.name, func(t *testing.T) {
			got := Get(tc.tag, tc.key)
			want := reflect.StructTag(tc.tag).Get(tc.key)
			if got != want {
				t.Fatalf("Get(%q, %q) = %q, want reflect.StructTag.Get = %q", tc.tag, tc.key, got, want)
			}
		})
	}
}

func FuzzGet(f *testing.F) {
	for _, tc := range tagCases {
		f.Add(tc.tag, tc.key)
	}
	f.Fuzz(func(t *testing.T, tag, key string) {
		got := Get(tag, key)
		want := reflect.StructTag(tag).Get(key)
		if got != want {
			t.Fatalf("Get(%q, %q) = %q, want %q", tag, key, got, want)
		}
	})
}
