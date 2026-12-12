package auth

import (
	"bytes"
	"strings"
	"testing"
)

func TestGenerate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want struct {
			prefixLength int
			scheme       string
		}
	}{
		{
			name: "Creates a token with a readable prefix.",
			want: struct {
				prefixLength int
				scheme       string
			}{prefixLength: PrefixLength, scheme: Scheme},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			first, err := Generate()
			if err != nil {
				t.Fatalf("Generate() error = %v", err)
			}

			if !strings.HasPrefix(first.Raw, tt.want.scheme) {
				t.Errorf("Generate() raw = %q, want the scheme %q", first.Raw, tt.want.scheme)
			}
			if len(first.Prefix) != tt.want.prefixLength {
				t.Errorf("Generate() prefix length = %d, want %d", len(first.Prefix), tt.want.prefixLength)
			}
			if !bytes.Equal(first.Hash, Hash(first.Raw)) {
				t.Error("Generate() hash does not match Hash(raw)")
			}

			second, err := Generate()
			if err != nil {
				t.Fatalf("Generate() second error = %v", err)
			}
			if first.Raw == second.Raw {
				t.Error("Generate() returned the same raw token twice")
			}
		})
	}
}

func TestHash(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			first  string
			second string
		}
		name string
		want bool
	}{
		{
			name: "Returns the same hash for the same token.",
			args: struct {
				first  string
				second string
			}{first: "sbs_secret", second: "sbs_secret"},
			want: true,
		},
		{
			name: "Returns a different hash for a different token.",
			args: struct {
				first  string
				second string
			}{first: "sbs_secret", second: "sbs_other"},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res := bytes.Equal(Hash(tt.args.first), Hash(tt.args.second))
			if res != tt.want {
				t.Errorf("Hash() equal = %t, want %t", res, tt.want)
			}
		})
	}
}

func TestPrefix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args string
		name string
		want string
	}{
		{
			name: "Returns the first characters of a long token.",
			args: "sbs_abcdefghijklmnop",
			want: "sbs_abcdefgh",
		},
		{
			name: "Returns a short token unchanged.",
			args: "sbs_short",
			want: "sbs_short",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if res := Prefix(tt.args); res != tt.want {
				t.Errorf("Prefix() = %q, want %q", res, tt.want)
			}
		})
	}
}
