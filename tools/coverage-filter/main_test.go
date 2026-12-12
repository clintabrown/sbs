package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
}

type runCase struct {
	files      map[string]string
	name       string
	profile    string
	want       float64
	wantErr    bool
	wantNotOut []string
	wantOut    []string
}

func checkOutput(t *testing.T, out string, want, notWant []string) {
	t.Helper()

	for _, s := range want {
		if !strings.Contains(out, s) {
			t.Errorf("output misses %q:\n%s", s, out)
		}
	}
	for _, s := range notWant {
		if strings.Contains(out, s) {
			t.Errorf("output contains %q:\n%s", s, out)
		}
	}
}

func TestFilter_run(t *testing.T) {
	t.Parallel()

	tests := []runCase{
		{
			name: "removes generated files",
			files: map[string]string{
				"pkg/plain.go": "package pkg\n",
				"pkg/gen.go":   "// Code generated. DO NOT EDIT.\n\npackage pkg\n",
			},
			profile: "mode: set\n" +
				"example.com/m/pkg/plain.go:1.1,2.2 2 1\n" +
				"example.com/m/pkg/gen.go:1.1,2.2 10 1\n",
			want:       100,
			wantOut:    []string{"plain.go"},
			wantNotOut: []string{"gen.go"},
		},
		{
			name:  "counts only covered statements",
			files: map[string]string{"pkg/plain.go": "package pkg\n"},
			profile: "mode: count\n" +
				"example.com/m/pkg/plain.go:1.1,2.2 2 1\n" +
				"example.com/m/pkg/plain.go:3.1,4.2 2 0\n",
			want: 50,
		},
		{
			name:    "rejects an empty profile",
			profile: "mode: set\n",
			wantErr: true,
		},
		{
			name:    "rejects a malformed line",
			profile: "mode: set\nexample.com/m/pkg/plain.go nonsense\n",
			wantErr: true,
		},
		{
			name:    "rejects a missing source",
			profile: "mode: set\nexample.com/m/pkg/missing.go:1.1,2.2 1 1\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			for path, content := range tt.files {
				writeFile(t, filepath.Join(root, path), content)
			}

			var out bytes.Buffer
			f := filter{module: "example.com/m", root: root}
			res, err := f.run(strings.NewReader(tt.profile), &out)
			if tt.wantErr {
				if err == nil {
					t.Fatal("run() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("run() error = %v", err)
			}
			if res != tt.want {
				t.Errorf("coverage = %v, want %v", res, tt.want)
			}
			checkOutput(t, out.String(), tt.wantOut, tt.wantNotOut)
		})
	}
}

func TestParseLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		line           string
		name           string
		wantCount      int64
		wantErr        bool
		wantPath       string
		wantStatements int64
	}{
		{
			name:           "valid",
			line:           "example.com/m/pkg/plain.go:1.1,2.2 3 1",
			wantPath:       "example.com/m/pkg/plain.go",
			wantStatements: 3,
			wantCount:      1,
		},
		{
			name:    "no space",
			line:    "nonsense",
			wantErr: true,
		},
		{
			name:    "bad count",
			line:    "example.com/m/pkg/plain.go:1.1,2.2 3 x",
			wantErr: true,
		},
		{
			name:    "bad statements",
			line:    "example.com/m/pkg/plain.go:1.1,2.2 x 1",
			wantErr: true,
		},
		{
			name:    "no colon",
			line:    "example.com/m/pkg/plain.go 3 1",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path, statements, count, err := parseLine(tt.line)
			if tt.wantErr {
				if err == nil {
					t.Fatal("parseLine() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("parseLine() error = %v", err)
			}
			if path != tt.wantPath || statements != tt.wantStatements || count != tt.wantCount {
				t.Errorf("parseLine() = %q, %d, %d, want %q, %d, %d",
					path, statements, count, tt.wantPath, tt.wantStatements, tt.wantCount)
			}
		})
	}
}

type runArgs struct {
	extra        []string
	profile      string
	writeProfile bool
}

type runFields struct {
	files map[string]string
}

type runWant struct {
	errText string
	outFile bool
}

// prepareRun writes the source files and the profile and returns the profile path.
func prepareRun(t *testing.T, args runArgs, files map[string]string) (in, dir string) {
	t.Helper()

	dir = t.TempDir()
	for path, content := range files {
		writeFile(t, filepath.Join(dir, path), content)
	}

	in = filepath.Join(dir, "coverage.out")
	if args.writeProfile {
		writeFile(t, in, args.profile)
	}

	return in, dir
}

func TestRun_WritesTheProfile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   runArgs
		fields runFields
		name   string
		want   runWant
	}{
		{
			name: "Writes the filtered profile to stdout.",
			args: runArgs{profile: "mode: set\nexample.com/m/pkg/plain.go:1.1,2.2 2 1\n", writeProfile: true},
			fields: runFields{
				files: map[string]string{"pkg/plain.go": "package pkg\n"},
			},
		},
		{
			name: "Writes the filtered profile to a file.",
			args: runArgs{profile: "mode: set\nexample.com/m/pkg/plain.go:1.1,2.2 2 1\n", writeProfile: true},
			fields: runFields{
				files: map[string]string{"pkg/plain.go": "package pkg\n"},
			},
			want: runWant{outFile: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			in, dir := prepareRun(t, tt.args, tt.fields.files)
			args := []string{"-in", in, "-module", "example.com/m", "-root", dir}
			args = append(args, tt.args.extra...)

			var outFile string
			if tt.want.outFile {
				outFile = filepath.Join(dir, "filtered.out")
				args = append(args, "-out", outFile)
			}

			var stdout, stderr bytes.Buffer
			if err := run(args, &stdout, &stderr); err != nil {
				t.Fatalf("run() error = %v", err)
			}

			content := stdout.String()
			if tt.want.outFile {
				written, err := os.ReadFile(outFile) //nolint:gosec // the path is a test temporary file
				if err != nil {
					t.Fatalf("read output file: %v", err)
				}
				content = string(written)
			}
			if !strings.Contains(content, "plain.go") {
				t.Errorf("output misses the filtered line:\n%s", content)
			}
		})
	}
}

func TestRun_ReportsErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   runArgs
		fields runFields
		name   string
		want   runWant
	}{
		{
			name: "Rejects a profile below the minimum.",
			args: runArgs{
				extra:        []string{"-min", "90"},
				profile:      "mode: set\nexample.com/m/pkg/plain.go:1.1,2.2 2 0\n",
				writeProfile: true,
			},
			fields: runFields{
				files: map[string]string{"pkg/plain.go": "package pkg\n"},
			},
			want: runWant{errText: "below the minimum"},
		},
		{
			name: "Rejects a missing profile.",
			args: runArgs{},
		},
		{
			name: "Rejects an output path that cannot be created.",
			args: runArgs{
				extra:        []string{"-out", "/nonexistent-sbs-dir/filtered.out"},
				profile:      "mode: set\nexample.com/m/pkg/plain.go:1.1,2.2 2 1\n",
				writeProfile: true,
			},
			fields: runFields{
				files: map[string]string{"pkg/plain.go": "package pkg\n"},
			},
		},
		{
			name: "Rejects an unknown flag.",
			args: runArgs{extra: []string{"-unknown"}},
		},
		{
			name: "Rejects a profile with no statements.",
			args: runArgs{profile: "mode: set\n", writeProfile: true},
		},
		{
			name: "Rejects a malformed profile line.",
			args: runArgs{profile: "mode: set\nnonsense\n", writeProfile: true},
		},
		{
			name: "Rejects a profile with a missing source file.",
			args: runArgs{profile: "mode: set\nexample.com/m/pkg/missing.go:1.1,2.2 1 1\n", writeProfile: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			in, dir := prepareRun(t, tt.args, tt.fields.files)
			args := []string{"-in", in, "-module", "example.com/m", "-root", dir}
			args = append(args, tt.args.extra...)

			var stdout, stderr bytes.Buffer
			err := run(args, &stdout, &stderr)
			if err == nil {
				t.Fatal("run() error = nil, want error")
			}
			if tt.want.errText != "" && !strings.Contains(err.Error(), tt.want.errText) {
				t.Errorf("run() error = %v, want it to contain %q", err, tt.want.errText)
			}
		})
	}
}

func TestPercent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value float64
		want  string
	}{
		{name: "rounds down", value: 92.345, want: "92.3"},
		{name: "whole number", value: 100, want: "100.0"},
		{name: "zero", value: 0, want: "0.0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if res := percent(tt.value); res != tt.want {
				t.Errorf("percent(%v) = %q, want %q", tt.value, res, tt.want)
			}
		})
	}
}
