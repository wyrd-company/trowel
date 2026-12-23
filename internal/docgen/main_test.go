package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareDetectsDriftMissingAndObsolete(t *testing.T) {
	dir := t.TempDir()
	want := map[string][]byte{
		"a.md": []byte("hello\nworld\n"),
		"b.md": []byte("second\n"),
	}
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("hello\ndrift\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stale.md"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, err := compareDir(dir, want)
	if err != nil {
		t.Fatalf("compareDir: %v", err)
	}
	joined := strings.Join(problems, "\n")
	for _, substr := range []string{"changed: docs/user/reference/a.md", "missing: docs/user/reference/b.md", "obsolete: docs/user/reference/stale.md"} {
		if !strings.Contains(joined, substr) {
			t.Fatalf("expected %q in problems:\n%s", substr, joined)
		}
	}
}

func TestParseAppSourceRejectsUnsupportedFlagType(t *testing.T) {
	dir := t.TempDir()
	src := `package app
import "flag"
func Main(args []string) int {
	fs := flag.NewFlagSet("trowel", flag.ContinueOnError)
	_ = fs.Int("workers", 4, "worker count")
	return 0
}
`
	p := filepath.Join(dir, "app.go")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := parseAppSource(p)
	if err == nil || !strings.Contains(err.Error(), "unsupported flag registration fs.Int") {
		t.Fatalf("expected unsupported fs.Int error, got: %v", err)
	}
}

func TestAppMetaPropagatesConfigDefaultAndEnvEverywhere(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	orig, err := os.ReadFile(filepath.Join(root, "internal", "app", "app.go"))
	if err != nil {
		t.Fatal(err)
	}
	mutated := strings.Replace(string(orig), `envOr("TROWEL_CONFIG", "config.yml")`, `envOr("CUSTOM_TROWEL_CFG", "trowel.yaml")`, 1)
	mutated = strings.Replace(mutated, `validate := fs.Bool("validate", false,`, `_ = fs.Bool("verbose", false, "verbose logging")
	validate := fs.Bool("check", false,`, 1)
	mutated = strings.Replace(mutated, `os.Getenv("TROWEL_LOG_LEVEL")`, `os.Getenv("TROWEL_LOG_VERBOSITY")`, 1)
	mutated = strings.Replace(mutated, `return slog.LevelInfo`, `return slog.LevelWarn`, 1)
	if mutated == string(orig) {
		t.Fatal("expected envOr, validate flag, and logLevel in app.go")
	}
	p := filepath.Join(t.TempDir(), "app.go")
	if err := os.WriteFile(p, []byte(mutated), 0o644); err != nil {
		t.Fatal(err)
	}
	meta, err := parseAppSource(p)
	if err != nil {
		t.Fatalf("parseAppSource: %v", err)
	}
	if meta.logLevelEnv != "TROWEL_LOG_VERBOSITY" || meta.logLevelDefault != "warn" || meta.validateFlag != "check" {
		t.Fatalf("unexpected mutated appMeta: env=%q def=%q validate=%q", meta.logLevelEnv, meta.logLevelDefault, meta.validateFlag)
	}
	cfgBytes, err := generateConfigReference(root, meta)
	if err != nil {
		t.Fatalf("generateConfigReference: %v", err)
	}
	cliBytes, err := generateCLIAndEndpointsReference(root, meta)
	if err != nil {
		t.Fatalf("generateCLIAndEndpointsReference: %v", err)
	}
	cliBody := string(cliBytes)
	for _, want := range []string{
		"trowel [-config PATH] [-verbose] [-check]",
		"Clean shutdown or valid configuration (`-check`).",
		"| `TROWEL_LOG_VERBOSITY` | `debug`, `warn`, `error` | `warn` |",
	} {
		if !strings.Contains(cliBody, want) {
			t.Fatalf("command-line-and-endpoints missing %q", want)
		}
	}
	if strings.Contains(cliBody, "`-validate`") || strings.Contains(cliBody, "`TROWEL_LOG_LEVEL`") {
		t.Fatalf("command-line-and-endpoints retained hardcoded -validate or TROWEL_LOG_LEVEL")
	}
	for _, doc := range []struct {
		name string
		body string
	}{
		{"configuration-reference", string(cfgBytes)},
		{"command-line-and-endpoints", string(cliBytes)},
	} {
		if !strings.Contains(doc.body, "CUSTOM_TROWEL_CFG") || !strings.Contains(doc.body, "trowel.yaml") {
			t.Fatalf("%s did not propagate mutated env/default", doc.name)
		}
		if strings.Contains(doc.body, "TROWEL_CONFIG") {
			t.Fatalf("%s still contained hardcoded TROWEL_CONFIG", doc.name)
		}
	}
}

func TestReadyzStatusPropagatesToBehaviorColumn(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	tmpRoot := t.TempDir()
	for _, rel := range []string{
		filepath.Join("internal", "app", "app.go"),
		filepath.Join("internal", "config", "types.go"),
		filepath.Join("internal", "server", "server.go"),
		filepath.Join("internal", "webhook", "handler.go"),
		filepath.Join("internal", "relay", "destination.go"),
		filepath.Join("internal", "relay", "metrics.go"),
		filepath.Join("internal", "relay", "relay.go"),
	} {
		src, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		if rel == filepath.Join("internal", "server", "server.go") {
			src = bytes.Replace(src, []byte("http.StatusServiceUnavailable"), []byte("http.StatusInternalServerError"), 1)
		}
		if rel == filepath.Join("internal", "webhook", "handler.go") {
			src = bytes.ReplaceAll(src, []byte("http.MethodPost"), []byte("http.MethodPut"))
			src = bytes.Replace(src, []byte("http.Error(w, \"subject expansion failed\", http.StatusUnprocessableEntity)"), []byte("http.Error(w, \"subject expansion failed\", http.StatusBadRequest)"), 1)
		}
		dst := filepath.Join(tmpRoot, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	meta, err := parseAppSource(filepath.Join(tmpRoot, "internal", "app", "app.go"))
	if err != nil {
		t.Fatalf("parseAppSource: %v", err)
	}
	cliBytes, err := generateCLIAndEndpointsReference(tmpRoot, meta)
	if err != nil {
		t.Fatalf("generateCLIAndEndpointsReference: %v", err)
	}
	cfgBytes, err := generateConfigReference(tmpRoot, meta)
	if err != nil {
		t.Fatalf("generateConfigReference: %v", err)
	}
	body := string(cliBytes)
	if !strings.Contains(body, "| `GET /readyz` | `200`, `500` |") || !strings.Contains(body, "`500 not ready`") {
		t.Fatalf("expected GET /readyz row to reflect 500 in both columns, got:\n%s", body)
	}
	if strings.Contains(body, "`503 not ready`") {
		t.Fatalf("GET /readyz behavior column retained hardcoded 503")
	}
	if !strings.Contains(body, "| `PUT <webhooks[].path>` |") || !strings.Contains(body, "Request method was not `PUT` (response sets `Allow: PUT`).") || !strings.Contains(body, "`PUT <path>` (server)") {
		t.Fatalf("expected webhook method PUT in route, Allow text, and server span name")
	}
	if !strings.Contains(body, "| `X-Relay-Subject` |") {
		t.Fatalf("expected X-Relay-Subject in outbound HTTP contract")
	}
	if !strings.Contains(string(cfgBytes), "fails the request with HTTP `400`") {
		t.Fatalf("expected mutated subject expansion status 400 in configuration reference")
	}
}

func TestParseWebhookSourceReflectsStatusChanges(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	orig, err := os.ReadFile(filepath.Join(root, "internal", "webhook", "handler.go"))
	if err != nil {
		t.Fatal(err)
	}
	mutated := strings.Replace(string(orig), "http.StatusAccepted", "http.StatusNoContent", 1)
	if mutated == string(orig) {
		t.Fatal("expected http.StatusAccepted in handler.go")
	}
	p := filepath.Join(t.TempDir(), "handler.go")
	if err := os.WriteFile(p, []byte(mutated), 0o644); err != nil {
		t.Fatal(err)
	}
	method, _, responses, _, err := parseWebhookSource(p)
	if err != nil {
		t.Fatalf("parseWebhookSource: %v", err)
	}
	if method != "POST" {
		t.Fatalf("expected POST, got %q", method)
	}
	for _, r := range responses {
		if r.outcome == "published" {
			if r.status != 204 {
				t.Fatalf("expected published status 204 after mutation, got %d", r.status)
			}
			return
		}
	}
	t.Fatal("published outcome not found in parsed responses")
}

func TestFormatByteSizeDerivesLabelFromValue(t *testing.T) {
	if got := formatByteSize(10 << 20); got != "`10485760` (10 MiB)" {
		t.Fatalf("unexpected 10 MiB format: %s", got)
	}
	if got := formatByteSize(20 << 20); got != "`20971520` (20 MiB)" {
		t.Fatalf("unexpected 20 MiB format: %s", got)
	}
	if got := formatByteSize(1500); got != "`1500`" {
		t.Fatalf("unexpected byte format: %s", got)
	}
}

func TestRunCheckPassesAgainstCommittedDocs(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(root, true, &out); err != nil {
		t.Fatalf("docgen -check failed:\n%s\nerr: %v", out.String(), err)
	}
}
