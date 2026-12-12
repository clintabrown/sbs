// Command coverage-filter removes generated files from a Go coverage profile
// and enforces a minimum total coverage.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const generatedMarker = "Code generated"

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run parses the arguments, filters the profile and enforces the coverage gate.
func run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("coverage-filter", flag.ContinueOnError)
	flags.SetOutput(stderr)
	in := flags.String("in", "coverage.out", "coverage profile to read")
	out := flags.String("out", "", "write the filtered profile here (default stdout)")
	module := flags.String("module", "github.com/clintabrown/sbs", "module path in the profile")
	root := flags.String("root", ".", "source root for the module")
	min := flags.Float64("min", 0, "minimum total coverage percent (0 disables the gate)")
	if err := flags.Parse(args); err != nil {
		return err
	}

	f := filter{module: *module, root: *root}

	target := stdout
	if *out != "" {
		file, err := os.Create(*out)
		if err != nil {
			return err
		}
		defer func() { _ = file.Close() }()
		target = file
	}

	profile, err := os.Open(*in)
	if err != nil {
		return err
	}
	defer func() { _ = profile.Close() }()

	coverage, err := f.run(profile, target)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(stderr, "total coverage: %s%%\n", percent(coverage))
	if *min > 0 && coverage < *min {
		return fmt.Errorf("coverage %s%% is below the minimum %.1f%%", percent(coverage), *min)
	}

	return nil
}

type filter struct {
	module string
	root   string
}

type totals struct {
	covered int64
	total   int64
}

func (t *totals) add(statements, count int64) {
	t.total += statements
	if count > 0 {
		t.covered += statements
	}
}

// run copies the profile without generated files and returns the total coverage.
func (f filter) run(in io.Reader, out io.Writer) (float64, error) {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return 0, err
		}
		return 0, errors.New("empty coverage profile")
	}
	if _, err := fmt.Fprintln(out, scanner.Text()); err != nil {
		return 0, err
	}

	var sum totals
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		counted, err := f.copyLine(line, out)
		if err != nil {
			return 0, err
		}
		sum.covered += counted.covered
		sum.total += counted.total
	}
	if err := scanner.Err(); err != nil {
		return 0, err
	}
	if sum.total == 0 {
		return 0, errors.New("coverage profile has no statements")
	}
	return 100 * float64(sum.covered) / float64(sum.total), nil
}

// copyLine writes one profile line unless its file is generated.
func (f filter) copyLine(line string, out io.Writer) (totals, error) {
	path, statements, count, err := parseLine(line)
	if err != nil {
		return totals{}, err
	}
	generated, err := f.isGenerated(path)
	if err != nil {
		return totals{}, err
	}
	if generated {
		return totals{}, nil
	}
	if _, err := fmt.Fprintln(out, line); err != nil {
		return totals{}, err
	}

	var t totals
	t.add(statements, count)
	return t, nil
}

func (f filter) isGenerated(path string) (bool, error) {
	rel := strings.TrimPrefix(path, f.module+"/")
	file, err := os.Open(filepath.Join(f.root, filepath.FromSlash(rel)))
	if err != nil {
		return false, fmt.Errorf("open source file: %w", err)
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	for lines := 0; lines < 10 && scanner.Scan(); lines++ {
		text := scanner.Text()
		if strings.Contains(text, generatedMarker) && strings.Contains(text, "DO NOT EDIT") {
			return true, nil
		}
	}
	return false, scanner.Err()
}

func parseLine(line string) (path string, statements int64, count int64, err error) {
	lastSpace := strings.LastIndexByte(line, ' ')
	if lastSpace < 0 {
		return "", 0, 0, fmt.Errorf("malformed coverage line %q", line)
	}
	fields := strings.Fields(line[lastSpace:])
	if len(fields) != 1 {
		return "", 0, 0, fmt.Errorf("malformed coverage line %q", line)
	}
	count, err = strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return "", 0, 0, fmt.Errorf("malformed count in %q: %w", line, err)
	}

	rest := line[:lastSpace]
	lastSpace = strings.LastIndexByte(rest, ' ')
	if lastSpace < 0 {
		return "", 0, 0, fmt.Errorf("malformed coverage line %q", line)
	}
	statements, err = strconv.ParseInt(rest[lastSpace+1:], 10, 64)
	if err != nil {
		return "", 0, 0, fmt.Errorf("malformed statement count in %q: %w", line, err)
	}

	rest = rest[:lastSpace]
	colon := strings.LastIndexByte(rest, ':')
	if colon < 0 {
		return "", 0, 0, fmt.Errorf("malformed coverage line %q", line)
	}
	return rest[:colon], statements, count, nil
}

// percent formats a coverage value for humans.
func percent(value float64) string {
	return strconv.FormatFloat(math.Round(value*10)/10, 'f', 1, 64)
}
