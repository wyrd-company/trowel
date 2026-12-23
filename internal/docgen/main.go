// Command docgen generates Trowel's published reference pages in
// docs/user/reference/ and the downloadable copy of config.example.yml in
// docs/user/examples/ from the Go source and Dev Container Feature metadata.
//
// Run it from the repository root:
//
//	go run ./internal/docgen          # write generated files
//	go run ./internal/docgen -check   # fail when generated files differ
//
// docgen owns docs/user/reference/ completely (removing obsolete files) and
// owns docs/user/examples/config.example.yml.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	refDir            = "docs/user/reference"
	exampleConfigPath = "docs/user/examples/config.example.yml"
	productKey        = "trowel"
)

func main() {
	root := flag.String("root", ".", "path of the repository root")
	check := flag.Bool("check", false, "compare generated output with committed files instead of writing")
	flag.Parse()

	if err := run(*root, *check, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "docgen:", err)
		os.Exit(1)
	}
}

func run(root string, check bool, out io.Writer) error {
	refFiles, exampleCopy, err := generateAll(root)
	if err != nil {
		return err
	}
	dir := filepath.Join(root, filepath.FromSlash(refDir))
	exPath := filepath.Join(root, filepath.FromSlash(exampleConfigPath))

	if check {
		problems, err := compareDir(dir, refFiles)
		if err != nil {
			return err
		}
		if p := compareFile(exPath, exampleConfigPath, exampleCopy); p != "" {
			problems = append(problems, p)
		}
		sort.Strings(problems)
		if len(problems) > 0 {
			for _, p := range problems {
				fmt.Fprintln(out, p)
			}
			return fmt.Errorf("generated documentation is out of date (%d difference(s)); run task docs:generate and commit the result", len(problems))
		}
		fmt.Fprintf(out, "generated docs match source (%d reference pages + %s)\n", len(refFiles), exampleConfigPath)
		return nil
	}

	if err := writeDir(dir, refFiles); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(exPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(exPath, exampleCopy, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(out, "wrote %d reference pages to %s and copied %s\n", len(refFiles), refDir, exampleConfigPath)
	return nil
}

func generateAll(root string) (map[string][]byte, []byte, error) {
	refFiles := map[string][]byte{}
	add := func(name string, data []byte, err error) error {
		if err != nil {
			return err
		}
		if _, exists := refFiles[name]; exists {
			return fmt.Errorf("duplicate generated file %s", name)
		}
		refFiles[name] = data
		return nil
	}

	appMeta, err := parseAppSource(filepath.Join(root, "internal", "app", "app.go"))
	if err != nil {
		return nil, nil, err
	}

	cfgDoc, err := generateConfigReference(root, appMeta)
	if err := add("configuration-reference.md", cfgDoc, err); err != nil {
		return nil, nil, err
	}
	cliDoc, err := generateCLIAndEndpointsReference(root, appMeta)
	if err := add("command-line-and-endpoints.md", cliDoc, err); err != nil {
		return nil, nil, err
	}
	featDoc, err := generateFeatureReference(root)
	if err := add("devcontainer-feature-reference.md", featDoc, err); err != nil {
		return nil, nil, err
	}

	exampleCopy, err := os.ReadFile(filepath.Join(root, "config.example.yml"))
	if err != nil {
		return nil, nil, fmt.Errorf("read config.example.yml: %w", err)
	}
	return refFiles, exampleCopy, nil
}

func compareDir(dir string, want map[string][]byte) ([]string, error) {
	existing, err := listFiles(dir)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, name := range sortedKeys(want) {
		rel := refDir + "/" + name
		got, ok := existing[name]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("missing: %s", rel))
		case !bytes.Equal(got, want[name]):
			problems = append(problems, fmt.Sprintf("changed: %s: %s", rel, firstDifference(got, want[name])))
		}
	}
	for _, name := range sortedKeys(existing) {
		if _, ok := want[name]; !ok {
			problems = append(problems, fmt.Sprintf("obsolete: %s/%s", refDir, name))
		}
	}
	return problems, nil
}

func compareFile(path, rel string, want []byte) string {
	got, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Sprintf("missing: %s", rel)
	}
	if err != nil {
		return fmt.Sprintf("unreadable: %s: %v", rel, err)
	}
	if !bytes.Equal(got, want) {
		return fmt.Sprintf("changed: %s: %s", rel, firstDifference(got, want))
	}
	return ""
}

func firstDifference(committed, generated []byte) string {
	a := strings.Split(string(committed), "\n")
	b := strings.Split(string(generated), "\n")
	for i := 0; i < len(a) || i < len(b); i++ {
		var got, want string
		if i < len(a) {
			got = a[i]
		}
		if i < len(b) {
			want = b[i]
		}
		if got != want || i >= len(a) || i >= len(b) {
			return fmt.Sprintf("line %d is %q, generated %q", i+1, got, want)
		}
	}
	return "files differ"
}

func writeDir(dir string, want map[string][]byte) error {
	existing, err := listFiles(dir)
	if err != nil {
		return err
	}
	for name := range existing {
		if _, ok := want[name]; !ok {
			if err := os.Remove(filepath.Join(dir, filepath.FromSlash(name))); err != nil {
				return err
			}
		}
	}
	for _, name := range sortedKeys(want) {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, want[name], 0o644); err != nil {
			return err
		}
	}
	return nil
}

func listFiles(dir string) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && p == dir {
				return filepath.SkipDir
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = data
		return nil
	})
	return files, err
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func newPage(title, source string) *bytes.Buffer {
	var b bytes.Buffer
	fmt.Fprintf(&b, "---\n# Generated by internal/docgen from %s. Do not edit: run task docs:generate.\ntitle: %s\nproduct: %s\n---\n\n", source, title, productKey)
	return &b
}

func escapeCell(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.ReplaceAll(s, "|", `\|`)
}
