package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// jsonFieldKey uses the same Unicode simple-fold equivalence as Go's
// case-insensitive struct field matching. Thus "desk" and "Desk" cannot
// select different values for the same field (nor can escaped aliases).
func jsonFieldKey(name string) string {
	return strings.Map(func(r rune) rune {
		minimum := r
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			if next < minimum {
				minimum = next
			}
		}
		return minimum
	}, name)
}

// rejectAmbiguousJSON checks the bounded input before encoding/json silently
// combines repeated fields or replaces malformed UTF-8. Schema/type checks
// remain with the caller's DisallowUnknownFields decoder.
func rejectAmbiguousJSON(data []byte) error {
	if !utf8.Valid(data) || !validJSONSurrogates(data) {
		return errors.New("codificacao JSON invalida")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := scanJSONValue(decoder, 0); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("esperado um unico valor JSON")
	}
	return nil
}

// validJSONSurrogates checks Unicode escape pairs in JSON strings before the
// standard decoder replaces unpaired surrogate code units with U+FFFD.
// Escaped backslashes are consumed as a unit; a literal U+FFFD is valid.
func validJSONSurrogates(data []byte) bool {
	inString := false
	for i := 0; i < len(data); i++ {
		switch data[i] {
		case '"':
			inString = !inString
		case '\\':
			if !inString {
				continue // the JSON decoder will reject invalid syntax
			}
			i++
			if i >= len(data) {
				return false
			}
			if data[i] != 'u' {
				continue
			}
			if i+4 >= len(data) {
				return false
			}
			code, err := strconv.ParseUint(string(data[i+1:i+5]), 16, 16)
			if err != nil {
				return false
			}
			i += 4
			if code >= 0xdc00 && code <= 0xdfff {
				return false
			}
			if code < 0xd800 || code > 0xdbff {
				continue
			}
			if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' {
				return false
			}
			low, err := strconv.ParseUint(string(data[i+3:i+7]), 16, 16)
			if err != nil || low < 0xdc00 || low > 0xdfff {
				return false
			}
			i += 6
		}
	}
	return true
}

func scanJSONValue(decoder *json.Decoder, depth int) error {
	// All supported request/snapshot schemas are shallow. Bound recursion on
	// malformed input even before the typed decoder rejects unknown fields.
	if depth > 32 {
		return errors.New("aninhamento JSON invalido")
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		seen := make(map[string]struct{})
		for decoder.More() {
			field, err := decoder.Token()
			name, ok := field.(string)
			if err != nil || !ok {
				return errors.New("campo JSON invalido")
			}
			key := jsonFieldKey(name)
			if _, exists := seen[key]; exists {
				return errors.New("campo JSON duplicado")
			}
			seen[key] = struct{}{}
			if err := scanJSONValue(decoder, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := scanJSONValue(decoder, depth+1); err != nil {
				return err
			}
		}
	default:
		return errors.New("delimitador JSON invalido")
	}
	_, err = decoder.Token()
	return err
}
