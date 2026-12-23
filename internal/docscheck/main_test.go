package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mustWrite := func(rel, content string) {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite("docs.yml", `schemaVersion: 1
assets:
  - assets/icon.svg
  - assets/demo.gif
  - examples/sample.yml
products:
  trowel:
    logo: assets/icon.svg
    nav:
      - section: Users
        groups:
          - group: Tutorials
            pages: [tutorial]
          - group: Explanation
            pages: [overview]
`)
	mustWrite("assets/icon.svg", "<svg/>")
	mustWrite("assets/demo.gif", "GIF89a")
	mustWrite("examples/sample.yml", `nats:
  url: nats://127.0.0.1:4222
webhooks:
  - path: /hooks/test
    subject: test.event
`)
	mustWrite("tutorial.md", `---
title: Tutorial
product: trowel
---

## First step

Download [sample.yml](examples/sample.yml) and see [Overview](overview.md#architecture) and [Wyrwood](/docs/wyrwood).

![Demo](assets/demo.gif)
`)
	mustWrite("overview.md", `---
title: Overview
product: trowel
---

## Architecture

See [Tutorial](tutorial.md#first-step).
`)
	return dir
}

func TestCheckPassesOnValidFixture(t *testing.T) {
	dir := setupFixture(t)
	problems, _, err := check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(problems) != 0 {
		t.Fatalf("expected no problems, got:\n%s", strings.Join(problems, "\n"))
	}
}

func TestCheckDetectsUnusedListedAsset(t *testing.T) {
	dir := setupFixture(t)
	if err := os.WriteFile(filepath.Join(dir, "assets", "orphan.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	docsYML, err := os.ReadFile(filepath.Join(dir, "docs.yml"))
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(docsYML), "  - examples/sample.yml", "  - examples/sample.yml\n  - assets/orphan.txt", 1)
	if err := os.WriteFile(filepath.Join(dir, "docs.yml"), []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, _, err := check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, problems, "asset assets/orphan.txt is listed, but no owning-product page links to it")
}

func TestCheckDetectsRemovedSoleAssetLink(t *testing.T) {
	dir := setupFixture(t)
	tutPath := filepath.Join(dir, "tutorial.md")
	data, err := os.ReadFile(tutPath)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(data), "![Demo](assets/demo.gif)", "", 1)
	if err := os.WriteFile(tutPath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, _, err := check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, problems, "asset assets/demo.gif is listed, but no owning-product page links to it")
}

func TestCheckRejectsUnreferencedAssetDefinition(t *testing.T) {
	dir := setupFixture(t)
	tutPath := filepath.Join(dir, "tutorial.md")
	data, err := os.ReadFile(tutPath)
	if err != nil {
		t.Fatal(err)
	}
	// Replace live image link with an unreferenced reference definition.
	updated := strings.Replace(string(data), "![Demo](assets/demo.gif)", "[unused-demo]: assets/demo.gif", 1)
	if err := os.WriteFile(tutPath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, _, err := check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, problems, "asset assets/demo.gif is listed, but no owning-product page links to it")
}

func TestCheckRejectsPercentEncodedAssetPath(t *testing.T) {
	dir := setupFixture(t)
	tutPath := filepath.Join(dir, "tutorial.md")
	data, err := os.ReadFile(tutPath)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(data), "![Demo](assets/demo.gif)", "![Demo](assets/%64emo.gif)", 1)
	if err := os.WriteFile(tutPath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, _, err := check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, problems, `uses "assets/%64emo.gif" instead of the exact relative asset path "assets/demo.gif"`)
	assertContains(t, problems, "asset assets/demo.gif is listed, but no owning-product page links to it")
}

func TestCheckRejectsMultilineLinksReferenceDefsAutolinksAndSlashRefs(t *testing.T) {
	dir := setupFixture(t)
	ovPath := filepath.Join(dir, "overview.md")
	body := `---
title: Overview
product: trowel
---

## Architecture

` + "`code`" + ` followed by [inline broken](missing-after-code.md).

See [multiline
link](missing-multiline.md), [missing ref][missing], [design ref][design], and autolink <https://github.com/wyrd-company/trowel/blob/epic/release-0.4.0/docs/technical-designs/spec.yml>.

[missing]:
  non-existent-handbook.md
[design]: https://github.com/wyrd-company/trowel/blob/epic/release-0.4.0/docs/design/other.yml
`
	if err := os.WriteFile(ovPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, _, err := check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, problems, "missing-after-code.md names a page that does not exist")
	assertContains(t, problems, "missing-multiline.md names a page that does not exist")
	assertContains(t, problems, "non-existent-handbook.md names a page that does not exist")
	assertContains(t, problems, "docs/technical-designs/spec.yml points into the design documents")
	assertContains(t, problems, "docs/design/other.yml points into the design documents")
}

func TestCheckRejectsSameProductAbsoluteAndDesignDocLinks(t *testing.T) {
	dir := setupFixture(t)
	ovPath := filepath.Join(dir, "overview.md")
	body := `---
title: Overview
product: trowel
---

## Architecture

Bad [root link](/docs/trowel/tutorial), bad [design doc](https://github.com/wyrd-company/trowel/blob/main/docs/design/spec.yml), bad [fragment](tutorial.md#nonexistent).
`
	if err := os.WriteFile(ovPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, _, err := check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, problems, "root-relative same-product link")
	assertContains(t, problems, "design documents, which are not published")
	assertContains(t, problems, "names a heading tutorial.md does not have")
}

func TestCheckRejectsInvalidNestedExampleYAML(t *testing.T) {
	dir := setupFixture(t)
	nestedDir := filepath.Join(dir, "examples", "nested")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nestedDir, "bad.yml"), []byte("unknown_field: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, _, err := check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, problems, "examples/nested/bad.yml: invalid configuration")
}

func assertContains(t *testing.T, problems []string, want string) {
	t.Helper()
	for _, p := range problems {
		if strings.Contains(p, want) {
			return
		}
	}
	t.Fatalf("expected a problem containing %q, got:\n%s", want, strings.Join(problems, "\n"))
}
