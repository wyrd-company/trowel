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
	mustWrite("CHANGELOG.md", `# Changelog

## 0.1.2

Initial compliance release.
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
	assertContains(t, problems, "asset assets/orphan.txt is listed, but no owning-product page renders a link")
}

func TestCheckDetectsRemovedOrCommentedSoleAssetLink(t *testing.T) {
	for _, tc := range []struct {
		name        string
		replacement string
		wantExtra   string
	}{
		{"removed", "", ""},
		{"html-commented", "<!-- ![Demo](assets/demo.gif) -->", ""},
		{"unreferenced-ref-def", "[unused-demo]: assets/demo.gif", ""},
		{"raw-html-img", `<img src="assets/demo.gif" alt="Demo">`, "uses a local src in raw HTML"},
		{"raw-html-img-unquoted", `<div><img src=assets/demo.gif alt=Demo></div>`, "uses a local src in raw HTML"},
		{"raw-html-img-root-relative", `<img src="/docs/trowel/missing.gif" alt="Demo">`, "uses a local src in raw HTML"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := setupFixture(t)
			tutPath := filepath.Join(dir, "tutorial.md")
			data, err := os.ReadFile(tutPath)
			if err != nil {
				t.Fatal(err)
			}
			updated := strings.Replace(string(data), "![Demo](assets/demo.gif)", tc.replacement, 1)
			if err := os.WriteFile(tutPath, []byte(updated), 0o644); err != nil {
				t.Fatal(err)
			}

			problems, _, err := check(dir)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertContains(t, problems, "asset assets/demo.gif is listed, but no owning-product page renders a link")
			if tc.wantExtra != "" {
				assertContains(t, problems, tc.wantExtra)
			}
		})
	}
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
	assertContains(t, problems, "asset assets/demo.gif is listed, but no owning-product page renders a link")
}

func TestCheckRejectsBlockquoteRefsBareGFMAutolinksTrailingSlashAndBadHeadingSlug(t *testing.T) {
	dir := setupFixture(t)
	ovPath := filepath.Join(dir, "overview.md")
	body := `---
title: Overview
product: trowel
---

## Architecture

## [Setup](tutorial.md)

` + "`code`" + ` followed by [inline broken](missing-after-code.md), [trailing slash](tutorial.md/), [bad slug](#setup-tutorialmd), [good slug](#setup).

> See [quoted missing][quoted] and bare GFM link https://github.com/wyrd-company/trowel/blob/epic/release-0.4.0/docs/technical-designs/spec.yml
>
> [quoted]:
>   non-existent-quoted.md

See [multiline
link](missing-multiline.md).
`
	if err := os.WriteFile(ovPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, _, err := check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, problems, "missing-after-code.md names a page that does not exist")
	assertContains(t, problems, "tutorial.md/ ends with a trailing slash")
	assertContains(t, problems, "#setup-tutorialmd names a heading this page does not have")
	assertContains(t, problems, "non-existent-quoted.md names a page that does not exist")
	assertContains(t, problems, "docs/technical-designs/spec.yml points into the design documents")
	assertContains(t, problems, "missing-multiline.md names a page that does not exist")
	for _, p := range problems {
		if strings.Contains(p, "#setup ") {
			t.Fatalf("valid rendered heading slug #setup should not fail, got: %s", p)
		}
	}
}

func TestCheckRejectsSameProductAbsoluteAndDesignDocLinks(t *testing.T) {
	dir := setupFixture(t)
	ovPath := filepath.Join(dir, "overview.md")
	body := `---
title: Overview
product: trowel
---

## Architecture

Bad [root link](/docs/trowel/tutorial), bad [design doc](https://github.com/wyrd-company/trowel/blob/main/docs/design/spec.yml), bad [other repo design doc](https://github.com/wyrd-company/wyrd.foo/blob/main/docs/technical-designs/publishing.yml), bad [same-repo github user doc](https://github.com/wyrd-company/trowel/blob/main/docs/user/install.md#missing), bad [mixed-case repo github user doc](https://github.com/wyrd-company/Trowel/blob/main/docs/user/install.md#missing), bad [fragment](tutorial.md#nonexistent), good [public docs](https://docs.nats.io/nats-concepts/jetstream), good [external product github user doc](https://github.com/wyrd-company/other/blob/main/docs/user/overview.md).
`
	if err := os.WriteFile(ovPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, _, err := check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, problems, "root-relative same-product link")
	assertContains(t, problems, "trowel/blob/main/docs/design/spec.yml points into the design documents")
	assertContains(t, problems, "wyrd.foo/blob/main/docs/technical-designs/publishing.yml points into the design documents")
	assertContains(t, problems, "trowel/blob/main/docs/user/install.md#missing uses a full GitHub URL for a same-product user docs page")
	assertContains(t, problems, "Trowel/blob/main/docs/user/install.md#missing uses a full GitHub URL for a same-product user docs page")
	assertContains(t, problems, "names a heading tutorial.md does not have")
	for _, p := range problems {
		if strings.Contains(p, "docs.nats.io") || strings.Contains(p, "wyrd-company/other") {
			t.Fatalf("public upstream/external docs URL should not fail, got: %s", p)
		}
	}
}

func TestCheckRejectsDirectoryListedAsAsset(t *testing.T) {
	dir := setupFixture(t)
	docsYML, err := os.ReadFile(filepath.Join(dir, "docs.yml"))
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(docsYML), "  - examples/sample.yml", "  - examples/sample.yml\n  - examples", 1)
	if err := os.WriteFile(filepath.Join(dir, "docs.yml"), []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	tutPath := filepath.Join(dir, "tutorial.md")
	tut, err := os.ReadFile(tutPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tutPath, append(tut, []byte("\nSee [Download examples](examples).\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, _, err := check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, problems, "asset examples is not a regular file")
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
	if err := os.WriteFile(filepath.Join(dir, "invalid-root.yml"), []byte("unknown_root_field: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, _, err := check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, problems, "examples/nested/bad.yml: invalid configuration")
	assertContains(t, problems, "invalid-root.yml: invalid configuration")
}

func TestCheckValidatesSmartypantsDuplicateAndChangelogHeadings(t *testing.T) {
	dir := setupFixture(t)
	ovPath := filepath.Join(dir, "overview.md")
	body := `---
title: Overview
product: trowel
---

## Architecture

## Run with --validate

## Run with ` + "`--validate`" + `

## Foo

## Foo 1

## Foo

Valid links: [flag text](#run-with-validate), [flag code](#run-with---validate), [dup skip](#foo-2), [notes](CHANGELOG.md#012).
Invalid links: [bad flag](#run-with---validate-bad), [bad dup](#foo-3), [bad changelog](CHANGELOG.md#missing-heading).
`
	if err := os.WriteFile(ovPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, _, err := check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, problems, "#run-with---validate-bad names a heading this page does not have")
	assertContains(t, problems, "#foo-3 names a heading this page does not have")
	assertContains(t, problems, "CHANGELOG.md#missing-heading names a heading CHANGELOG.md does not have")
	// Note: `#run-with---validate` exists because of the code-span heading, so test a page with ONLY the plain-text `--validate` heading below.
	for _, wantOK := range []string{"#run-with-validate ", "#foo-2 ", "CHANGELOG.md#012 "} {
		for _, p := range problems {
			if strings.Contains(p, wantOK) {
				t.Fatalf("valid fragment %q should not fail, got: %s", wantOK, p)
			}
		}
	}

	// Verify plain-text `## Run with --validate` alone rejects `#run-with---validate` and accepts `#run-with-validate`.
	onlyPlain := `---
title: Overview
product: trowel
---

## Architecture

## Run with --validate

[ok](#run-with-validate) and [broken](#run-with---validate).
`
	if err := os.WriteFile(ovPath, []byte(onlyPlain), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, _, err = check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, problems, "#run-with---validate names a heading this page does not have")
	for _, p := range problems {
		if strings.Contains(p, "#run-with-validate ") {
			t.Fatalf("valid smartypants heading slug #run-with-validate should not fail, got: %s", p)
		}
	}
}

func TestCheckRejectsMarkdownPageAsImageAndChangelogBrokenLinks(t *testing.T) {
	dir := setupFixture(t)
	ovPath := filepath.Join(dir, "overview.md")
	body := `---
title: Overview
product: trowel
---

## Architecture

Two-line
heading
-------

## Check <https://example.com>

Bad image: ![Not an image](tutorial.md) and ![Not an image yaml](examples/sample.yml).
Bad headings: [bad setext](#two-line-heading) and [bad autolink](#check-).
Good headings: [good setext](#two-lineheading) and [good autolink](#check-httpsexamplecom).
`
	if err := os.WriteFile(ovPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	clPath := filepath.Join(dir, "CHANGELOG.md")
	if err := os.WriteFile(clPath, []byte("# Changelog\n\n## 0.1.2\n\nSee [Migration](missing-guide.md#setup) and [Bad local](#missing-local).\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, _, err := check(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, problems, "tutorial.md uses a Markdown page as an image source")
	assertContains(t, problems, "examples/sample.yml names examples/sample.yml, which is not an image asset")
	assertContains(t, problems, "#two-line-heading names a heading this page does not have")
	assertContains(t, problems, "#check- names a heading this page does not have")
	assertContains(t, problems, "CHANGELOG.md:5: link missing-guide.md#setup names a page that does not exist")
	assertContains(t, problems, "CHANGELOG.md:5: link #missing-local names a heading this page does not have")
	for _, wantOK := range []string{"#two-lineheading ", "#check-httpsexamplecom "} {
		for _, p := range problems {
			if strings.Contains(p, wantOK) {
				t.Fatalf("valid heading slug %q should not fail, got: %s", wantOK, p)
			}
		}
	}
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
