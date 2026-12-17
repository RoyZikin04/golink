package shortener

import (
	"strings"
	"testing"
)

func TestGenerateCode(t *testing.T) {
	code, err := GenerateCode(6)
	if err != nil {
		t.Fatalf("GenerateCode(6) returned unexpected error: %v", err)
	}
	if len(code) != 6 {
		t.Fatalf("expected code length 6, got %d (%q)", len(code), code)
	}
	for i := 0; i < len(code); i++ {
		if !strings.ContainsRune(base62Alphabet, rune(code[i])) {
			t.Fatalf("generated code %q contains non-base62 character %q", code, code[i])
		}
	}

	if _, err := GenerateCode(0); err == nil {
		t.Fatal("expected error for length 0, got nil")
	}
	if _, err := GenerateCode(-3); err == nil {
		t.Fatal("expected error for negative length, got nil")
	}
}

func TestValidateURL(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "valid https", input: "https://go.dev/doc", want: "https://go.dev/doc"},
		{name: "valid http with whitespace", input: "  http://example.com:8080/path?a=1  ", want: "http://example.com:8080/path?a=1"},
		{name: "empty", input: "   ", wantErr: true},
		{name: "ftp scheme", input: "ftp://example.com/file", wantErr: true},
		{name: "javascript scheme", input: "javascript:alert(1)", wantErr: true},
		{name: "missing host", input: "https:///only-path", wantErr: true},
		{name: "no scheme", input: "example.com", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ValidateURL(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %q", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestValidateCustomCode(t *testing.T) {
	tests := []struct {
		name    string
		code    string
		wantErr bool
	}{
		{name: "valid alphanumeric", code: "golang"},
		{name: "valid with hyphen and underscore", code: "my_link-01"},
		{name: "too short", code: "ab", wantErr: true},
		{name: "too long", code: strings.Repeat("a", 33), wantErr: true},
		{name: "leading space", code: " abc", wantErr: true},
		{name: "invalid symbol", code: "bad/code", wantErr: true},
		{name: "reserved api", code: "api", wantErr: true},
		{name: "reserved health uppercase", code: "Health", wantErr: true},
		{name: "reserved static", code: "static", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateCustomCode(tc.code)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error for %q, got nil", tc.code)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.code, err)
			}
		})
	}
}
