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
		{name: "32 characters", token: strings.Repeat("a", 32), valid: true},
		{name: "generated hex token", token: strings.Repeat("a1", 32), valid: true},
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
