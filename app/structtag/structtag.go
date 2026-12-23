package structtag

import "strconv"

// Get returns the value associated with key in the conventional struct
// tag string tag, or the empty string if key is not present. The tag
// syntax is that of reflect.StructTag: space-separated key:"value"
// pairs, where value is a quoted Go string that may contain escapes.
// Malformed tags are not an error; scanning stops at the syntax error
// and an empty string is returned unless the key was found before it.
//
// Get matches reflect.StructTag.Get for every input, including
// malformed tags and escaped quotes in values.
func Get(tag, key string) string {
	v, _ := lookup(tag, key)
	return v
}

// lookup is the key lookup behind Get, returning whether the key was
// present with a valid quoted value. It follows the reflect.StructTag
// lookup rules byte for byte.
func lookup(tag, key string) (value string, ok bool) {
	for tag != "" {
		// Skip leading space.
		i := 0
		for i < len(tag) && tag[i] == ' ' {
			i++
		}
		tag = tag[i:]
		if tag == "" {
			break
		}

		// Scan to colon. A space, a quote or a control character is a
		// syntax error.
		i = 0
		for i < len(tag) && tag[i] > ' ' && tag[i] != ':' && tag[i] != '"' && tag[i] != 0x7f {
			i++
		}
		if i == 0 || i+1 >= len(tag) || tag[i] != ':' || tag[i+1] != '"' {
			break
		}
		name := tag[:i]
		tag = tag[i+1:]

		// Scan quoted string to find value.
		i = 1
		for i < len(tag) && tag[i] != '"' {
			if tag[i] == '\\' {
				i++
			}
			i++
		}
		if i >= len(tag) {
			break
		}
		qvalue := tag[:i+1]
		tag = tag[i+1:]

		if key == name {
			value, err := strconv.Unquote(qvalue)
			if err != nil {
				break
			}
			return value, true
		}
	}
	return "", false
}
