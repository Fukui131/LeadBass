// Package strictjson decodes closed JSON objects with required fields.
package strictjson

import (
	"bytes"
	"encoding/json"
	"io"
	"unicode/utf8"
)

// Object enforces exact key spelling and multiplicity. Callers validate values
// (including whether null is allowed) after decoding.
func Object(data []byte, fields map[string]any) bool {
	if !utf8.Valid(data) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(data))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return false
	}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return false
		}
		name, ok := key.(string)
		dst, exists := fields[name]
		if !ok || !exists || d.Decode(dst) != nil {
			return false
		}
		delete(fields, name)
	}
	end, err := d.Token()
	if err != nil || end != json.Delim('}') || len(fields) != 0 {
		return false
	}
	_, err = d.Token()
	return err == io.EOF
}
