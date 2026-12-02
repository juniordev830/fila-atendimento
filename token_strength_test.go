package main

import (
	"strings"
	"testing"
)

func TestValidateAPITokenStrength(t *testing.T) {
	cases := []struct {
		name  string
		token string
		valid bool
	}{
		{name: "optional token for loopback mode", token: "", valid: true},
		{name: "short token", token: "x", valid: false},
		{name: "31 characters", token: strings.Repeat("a", 31), valid: false},
		{name: "16 multibyte characters", token: "αβγδεζηθικλμνξοπ", valid: false},
		{name: "32 distinct characters", token: "abcdefghijklmnopqrstuvwxyzABCDEF", valid: true},
		{name: "generated hex token", token: "0123456789abcdef0123456789abcdef", valid: true},
		{name: "repeated characters", token: strings.Repeat("a", 32), valid: false},
		{name: "only eight distinct characters", token: strings.Repeat("abcdefgh", 4), valid: false},
		{name: "whitespace", token: strings.Repeat("a", 15) + " " + strings.Repeat("b", 16), valid: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateAPIToken(tc.token)
			if (err == nil) != tc.valid {
				t.Fatalf("validateAPIToken() error = %v, valid = %v", err, tc.valid)
			}
		})
	}
}
