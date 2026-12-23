// Command docscheck checks the user documentation in docs/user/ as wyrd.foo
// publishes it and validates every downloadable YAML example against Trowel's
// configuration parser.
//
// Run it from the repository root:
//
//	go run ./internal/docscheck
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/extension"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/util"
	xnethtml "golang.org/x/net/html"
	"gopkg.in/yaml.v3"

	"github.com/wyrd-company/trowel/internal/config"
)

const (
	docsDir   = "docs/user"
	changelog = "CHANGELOG.md"
)

func main() {
	root := flag.String("root", ".", "path of the repository root")
	flag.Parse()

	if err := run(*root, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "docscheck:", err)
		os.Exit(1)
	}
}

func run(root string, out io.Writer) error {
	problems, summary, err := check(filepath.Join(root, filepath.FromSlash(docsDir)))
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(out, p)
		}
		return fmt.Errorf("%s has %d problem(s)", docsDir, len(problems))
	}
	fmt.Fprintf(out, "%s: %s\n", docsDir, summary)
	return nil
}

type manifest struct {
	SchemaVersion int                `yaml:"schemaVersion"`
	Assets        []string           `yaml:"assets"`
	Products      map[string]product `yaml:"products"`
}

type product struct {
	Logo        string  `yaml:"logo"`
	LogoDark    string  `yaml:"logo-dark"`
	Favicon     string  `yaml:"favicon"`
	SocialImage string  `yaml:"social-image"`
	Media       []media `yaml:"media"`
	Nav         []struct {
		Section string `yaml:"section"`
		Groups  []struct {
			Group string   `yaml:"group"`
			Pages []string `yaml:"pages"`
		} `yaml:"groups"`
	} `yaml:"nav"`
}

type media struct {
	Src string `yaml:"src"`
}

type page struct {
	rel     string
	product string
	body    []byte
	line    int
	anchors map[string]bool
	links   []link
}

type link struct {
	dest       string
	line       int // zero-based line in body
	isImage    bool
	rawHTMLSrc bool
}

var (
	// Matches GitHub blob/tree/raw and raw.githubusercontent.com URLs pointing into
	// internal design/builder docs across repositories (any wyrd-company repo /docs/
	// outside /docs/user/, or any GitHub repo /docs/technical-designs/ or /docs/design/).
	designDocsURL       = regexp.MustCompile(`^https?://(?:(?:github\.com/wyrd-company/[^/]+/(?:blob|tree|raw)/.+?|raw\.githubusercontent\.com/wyrd-company/[^/]+/.+?)/docs/|(?:github\.com/[^/]+/[^/]+/(?:blob|tree|raw)/.+?|raw\.githubusercontent\.com/[^/]+/[^/]+/.+?)/docs/(?:technical-designs|design|architecture|decisions|adr)/)`)
	sameRepoUserDocsURL = regexp.MustCompile(`^https?://(?:github\.com/wyrd-company/trowel/(?:blob|tree|raw)/.+?|raw\.githubusercontent\.com/wyrd-company/trowel/.+?)/docs/user(?:/|$|#)`)
	sameSiteURL         = regexp.MustCompile(`^https?://wyrd\.foo/docs/trowel(?:/|$|#)`)
	envRefRe            = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
)

var imageExts = map[string]bool{
	".avif": true,
	".gif":  true,
	".ico":  true,
	".jpeg": true,
	".jpg":  true,
	".png":  true,
	".svg":  true,
	".webp": true,
}

var allowedSections = map[string]bool{
	"Users":          true,
	"Administration": true,
	"Developers":     true,
	"References":     true,
}

var allowedGroups = map[string]bool{
	"Tutorials":     true,
	"How-to guides": true,
	"Explanation":   true,
	"References":    true,
}

var markdownParser = parser.New(parser.WithExtensions(extension.NewGFMParser()))

func check(dir string) ([]string, string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "docs.yml"))
	if err != nil {
		return nil, "", err
	}
	var m manifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return nil, "", fmt.Errorf("docs.yml: %w", err)
	}

	var problems []string
	report := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}

	if m.SchemaVersion != 1 {
		report("docs.yml: schemaVersion must be 1, got %d", m.SchemaVersion)
	}

	pages := map[string]*page{}
	var changelogPage *page
	var others []string
	defaultProduct := ""
	if len(m.Products) == 1 {
		for k := range m.Products {
			defaultProduct = k
		}
	}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case rel == "docs.yml":
		case rel == changelog:
			pg, err := readChangelog(p, rel, defaultProduct)
			if err != nil {
				report("%s: %v", rel, err)
				return nil
			}
			changelogPage = pg
		case strings.HasSuffix(rel, ".md"):
			pg, err := readPage(p, rel)
			if err != nil {
				report("%s: %v", rel, err)
				return nil
			}
			pages[rel] = pg
		default:
			others = append(others, rel)
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}

	listed := map[string]bool{}
	for _, a := range m.Assets {
		if listed[a] {
			report("docs.yml: asset %s is listed twice", a)
		}
		listed[a] = true
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(a)))
		if err != nil {
			report("docs.yml: asset %s does not exist in %s", a, docsDir)
		} else if !info.Mode().IsRegular() {
			report("docs.yml: asset %s is not a regular file, so wyrd.foo cannot publish it", a)
		}
	}
	for _, rel := range others {
		if !listed[rel] {
			report("%s: not listed in docs.yml assets, so wyrd.foo does not publish it", rel)
		}
	}

	usedByProduct := map[string]bool{}
	for key, p := range m.Products {
		fields := map[string]string{
			"logo":         p.Logo,
			"logo-dark":    p.LogoDark,
			"favicon":      p.Favicon,
			"social-image": p.SocialImage,
		}
		for i, item := range p.Media {
			fields[fmt.Sprintf("media[%d].src", i)] = item.Src
		}
		for field, value := range fields {
			if value == "" {
				continue
			}
			if !listed[value] {
				report("docs.yml: products.%s.%s names %s, which assets does not list", key, field, value)
			}
			usedByProduct[value] = true
		}
	}

	var changelogAnchors map[string]bool
	if changelogPage != nil {
		changelogAnchors = changelogPage.anchors
	}

	linkCount := 0
	for _, rel := range sortedKeys(pages) {
		pg := pages[rel]
		_, validProduct := m.Products[pg.product]
		if !validProduct {
			report("%s: front matter names product %q, which docs.yml does not have", rel, pg.product)
		}
		for _, l := range pg.links {
			linkCount++
			if msg := resolveLink(pg, l, pages, changelogAnchors, listed, usedByProduct, validProduct); msg != "" {
				report("%s:%d: link %s %s", rel, pg.line+l.line, l.dest, msg)
			}
		}
	}
	if changelogPage != nil {
		for _, l := range changelogPage.links {
			linkCount++
			if msg := resolveLink(changelogPage, l, pages, changelogAnchors, listed, usedByProduct, false); msg != "" {
				report("%s:%d: link %s %s", changelogPage.rel, changelogPage.line+l.line, l.dest, msg)
			}
		}
	}

	for _, a := range m.Assets {
		if !usedByProduct[a] {
			report("docs.yml: asset %s is listed, but no owning-product page renders a link to its exact relative path and no product field names it, so wyrd.foo does not publish it", a)
		}
	}

	problems = append(problems, checkNav(m, pages)...)
	exCount, exProblems := checkExamples(dir)
	problems = append(problems, exProblems...)

	sort.Strings(problems)
	summary := fmt.Sprintf("%d pages, %d links, %d assets, and %d examples check out", len(pages), linkCount, len(m.Assets), exCount)
	return problems, summary, nil
}

func checkNav(m manifest, pages map[string]*page) []string {
	var problems []string
	for _, key := range sortedKeys(m.Products) {
		p := m.Products[key]
		if len(p.Nav) == 0 {
			problems = append(problems, fmt.Sprintf("docs.yml: products.%s.nav must be set", key))
			continue
		}
		slugs := map[string]string{}
		for rel, pg := range pages {
			if pg.product != key {
				continue
			}
			slug := strings.TrimSuffix(path.Base(rel), ".md")
			if prev, dup := slugs[slug]; dup {
				problems = append(problems, fmt.Sprintf("%s: duplicate page slug %q (also at %s)", rel, slug, prev))
			}
			slugs[slug] = rel
		}
		seen := map[string]int{}
		for _, s := range p.Nav {
			if !allowedSections[s.Section] {
				problems = append(problems, fmt.Sprintf("docs.yml: products.%s.nav section %q is not an allowed audience or References section", key, s.Section))
			}
			if len(s.Groups) == 0 {
				problems = append(problems, fmt.Sprintf("docs.yml: products.%s.nav section %q has no groups", key, s.Section))
			}
			for _, g := range s.Groups {
				if !allowedGroups[g.Group] {
					problems = append(problems, fmt.Sprintf("docs.yml: products.%s.nav group %q in %q is not an allowed page-kind group", key, g.Group, s.Section))
				}
				if len(g.Pages) == 0 {
					problems = append(problems, fmt.Sprintf("docs.yml: products.%s.nav group %q in %q has no pages", key, g.Group, s.Section))
				}
				for _, slug := range g.Pages {
					seen[slug]++
					if _, ok := slugs[slug]; !ok {
						problems = append(problems, fmt.Sprintf("docs.yml: products.%s.nav lists %s in %s / %s, which is not a page of the product", key, slug, s.Section, g.Group))
					}
				}
			}
		}
		for _, slug := range sortedKeys(slugs) {
			switch n := seen[slug]; {
			case n == 0:
				problems = append(problems, fmt.Sprintf("%s: products.%s.nav does not list the page %s", slugs[slug], key, slug))
			case n > 1:
				problems = append(problems, fmt.Sprintf("%s: products.%s.nav lists the page %s %d times", slugs[slug], key, slug, n))
			}
		}
	}
	return problems
}

func resolveLink(pg *page, l link, pages map[string]*page, changelogAnchors map[string]bool, listed, used map[string]bool, validProduct bool) string {
	dest := l.dest
	u, err := url.Parse(dest)
	if err != nil {
		return "cannot be parsed: " + err.Error()
	}
	if l.rawHTMLSrc {
		if u.Scheme == "" && u.Host == "" {
			return "uses a local src in raw HTML, which wyrd.foo does not rewrite or verify; use a Markdown image instead"
		}
		if sameRepoUserDocsURL.MatchString(dest) {
			return "uses a full GitHub URL for a same-product user docs page; use a file-relative link instead"
		}
		if designDocsURL.MatchString(dest) && !strings.Contains(dest, "/docs/user/") {
			return "points into the design documents, which are not published"
		}
		if sameSiteURL.MatchString(dest) {
			return "uses a full wyrd.foo URL for a same-product link; use a file-relative link instead"
		}
		return ""
	}
	if u.Scheme != "" || u.Host != "" {
		if sameRepoUserDocsURL.MatchString(dest) {
			return "uses a full GitHub URL for a same-product user docs page; use a file-relative link instead"
		}
		if designDocsURL.MatchString(dest) && !strings.Contains(dest, "/docs/user/") {
			return "points into the design documents, which are not published"
		}
		if sameSiteURL.MatchString(dest) {
			return "uses a full wyrd.foo URL for a same-product link; use a file-relative link instead"
		}
		return ""
	}
	if u.Path == "" {
		if l.isImage {
			return "has no image file path"
		}
		if u.Fragment != "" && !pg.anchors[u.Fragment] {
			return "names a heading this page does not have"
		}
		return ""
	}
	if strings.HasPrefix(u.Path, "/") {
		if l.isImage {
			return "is an absolute image path; link to a published image asset by a path relative to the page"
		}
		if pg.product != "" && (u.Path == "/docs/"+pg.product || strings.HasPrefix(u.Path, "/docs/"+pg.product+"/")) {
			return "uses a root-relative same-product link; use a file-relative link instead"
		}
		if strings.HasPrefix(u.Path, "/docs/") && len(u.Path) > len("/docs/") {
			return ""
		}
		return "is absolute; link to same-product pages and assets by a path relative to the page"
	}

	rawPath := dest
	if i := strings.IndexAny(rawPath, "?#"); i >= 0 {
		rawPath = rawPath[:i]
	}
	if strings.HasSuffix(rawPath, "/") {
		return "ends with a trailing slash, which wyrd.foo does not rewrite to a page or file"
	}

	target := path.Join(path.Dir(pg.rel), u.Path)
	if target == ".." || strings.HasPrefix(target, "../") {
		if strings.HasPrefix(target, "../") && !strings.HasPrefix(target, "../../") {
			return "points into docs/, outside " + docsDir + ": design documents are not published"
		}
		return "points outside " + docsDir + ", which wyrd.foo does not publish"
	}
	if target == changelog {
		if l.isImage {
			return "uses a Markdown file as an image source; link to a published image asset instead"
		}
		if changelogAnchors == nil {
			return "names " + changelog + ", which does not exist"
		}
		if u.Fragment != "" && !changelogAnchors[u.Fragment] {
			return "names a heading " + changelog + " does not have"
		}
		return ""
	}
	if strings.HasSuffix(target, ".md") {
		if l.isImage {
			return "uses a Markdown page as an image source; link to a published image asset instead"
		}
		to, ok := pages[target]
		if !ok {
			return "names a page that does not exist"
		}
		if u.Fragment != "" && !to.anchors[u.Fragment] {
			return "names a heading " + target + " does not have"
		}
		return ""
	}
	if !listed[target] {
		return "names " + target + ", which docs.yml assets does not list, so wyrd.foo does not publish it"
	}
	if l.isImage {
		if !imageExts[strings.ToLower(path.Ext(target))] {
			return "names " + target + ", which is not an image asset"
		}
		if u.Fragment != "" {
			return "uses a fragment on an image asset"
		}
	}
	expectedRel, err := filepath.Rel(filepath.Dir(filepath.FromSlash(pg.rel)), filepath.FromSlash(target))
	if err != nil {
		return "cannot compute relative path to " + target
	}
	expectedRel = filepath.ToSlash(expectedRel)
	if rawPath != expectedRel {
		return fmt.Sprintf("uses %q instead of the exact relative asset path %q required by wyrd.foo", rawPath, expectedRel)
	}
	if validProduct {
		used[target] = true
	}
	return ""
}

func checkExamples(dir string) (int, []string) {
	exDir := filepath.Join(dir, "examples")
	if _, err := os.Stat(exDir); errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}

	var problems []string
	count := 0
	var baseTutorial []byte
	var snippets []config.Source

	err := filepath.WalkDir(exDir, func(full string, d fs.DirEntry, err error) error {
		if err != nil {
			problems = append(problems, fmt.Sprintf("examples: %v", err))
			return nil
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml") {
			return nil
		}
		rel, err := filepath.Rel(dir, full)
		if err != nil {
			problems = append(problems, fmt.Sprintf("examples: %v", err))
			return nil
		}
		rel = filepath.ToSlash(rel)
		count++
		raw, err := os.ReadFile(full)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", rel, err))
			return nil
		}
		if rel == "examples/tutorial-trowel.yml" {
			baseTutorial = raw
		}
		if strings.Contains(name, "snippet") {
			snippets = append(snippets, config.Source{Path: rel, Raw: raw})
			return nil
		}
		if err := validateExampleSources([]config.Source{{Path: rel, Raw: raw}}); err != nil {
			problems = append(problems, fmt.Sprintf("%s: invalid configuration: %v", rel, err))
		}
		return nil
	})
	if err != nil {
		problems = append(problems, fmt.Sprintf("examples: %v", err))
	}

	for _, sn := range snippets {
		if len(baseTutorial) == 0 {
			problems = append(problems, fmt.Sprintf("%s: cannot validate snippet without examples/tutorial-trowel.yml", sn.Path))
			continue
		}
		srcs := []config.Source{
			{Path: "examples/tutorial-trowel.yml", Raw: baseTutorial},
			sn,
		}
		if err := validateExampleSources(srcs); err != nil {
			problems = append(problems, fmt.Sprintf("%s: invalid snippet when merged with examples/tutorial-trowel.yml: %v", sn.Path, err))
		}
	}

	return count, problems
}

func validateExampleSources(srcs []config.Source) error {
	var restore []func()
	defer func() {
		for i := len(restore) - 1; i >= 0; i-- {
			restore[i]()
		}
	}()
	seen := map[string]bool{}
	for _, s := range srcs {
		for _, m := range envRefRe.FindAllSubmatch(s.Raw, -1) {
			name := string(m[1])
			if seen[name] {
				continue
			}
			seen[name] = true
			prev, had := os.LookupEnv(name)
			_ = os.Setenv(name, syntheticEnvValue(name))
			restore = append(restore, func() {
				if had {
					_ = os.Setenv(name, prev)
				} else {
					_ = os.Unsetenv(name)
				}
			})
		}
	}
	_, err := config.ParseSources(srcs)
	return err
}

func syntheticEnvValue(name string) string {
	switch {
	case strings.Contains(name, "NATS_URL"):
		return "nats://127.0.0.1:4222"
	case strings.Contains(name, "VAULT_ADDR"):
		return "unix:///run/wyrwood/vault.sock"
	case strings.Contains(name, "URL"):
		return "https://example.invalid/hook"
	case strings.Contains(name, "HOST"):
		return "hooks.example.invalid"
	default:
		return "synthetic-example-value"
	}
}

func readChangelog(file, rel, product string) (*page, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	content := strings.ReplaceAll(string(data), "\r\n", "\n")
	startLine := 1
	if strings.HasPrefix(content, "---\n") {
		if front, body, ok := strings.Cut(strings.TrimPrefix(content, "---\n"), "\n---\n"); ok {
			content = body
			startLine = strings.Count(front, "\n") + 4
		}
	}
	return parseMarkdownPage(rel, product, []byte(content), startLine), nil
}

func readPage(file, rel string) (*page, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	content := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(content, "---\n") {
		return nil, errors.New("no front matter: start the page with --- and title/product")
	}
	front, body, ok := strings.Cut(strings.TrimPrefix(content, "---\n"), "\n---\n")
	if !ok {
		return nil, errors.New("unterminated front matter")
	}
	var meta struct {
		Title   string `yaml:"title"`
		Product string `yaml:"product"`
	}
	if err := yaml.Unmarshal([]byte(front), &meta); err != nil {
		return nil, fmt.Errorf("front matter: %w", err)
	}
	if meta.Title == "" {
		return nil, errors.New("front matter has no title")
	}
	if meta.Product == "" {
		return nil, errors.New("front matter has no product")
	}
	return parseMarkdownPage(rel, meta.Product, []byte(body), strings.Count(front, "\n")+4), nil
}

func parseMarkdownPage(rel, product string, body []byte, startLine int) *page {
	pg := &page{
		rel:     rel,
		product: product,
		body:    body,
		line:    startLine,
		anchors: map[string]bool{},
	}

	doc := markdownParser.Parse(pg.body)
	lineOf := func(offset int) int {
		if offset < 0 {
			return 0
		}
		if offset > len(pg.body) {
			offset = len(pg.body)
		}
		return bytes.Count(pg.body[:offset], []byte("\n"))
	}

	occurrences := map[string]int{}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Heading:
			pg.anchors[uniqueSlug(plainText(n, pg.body), occurrences)] = true
			// Continue walking children so links inside headings (e.g. `## [Setup](install.md)`) are still checked.
		case *ast.Link:
			pg.links = append(pg.links, link{dest: n.Destination.Str(pg.body), line: lineOf(firstOffset(n, pg.body))})
		case *ast.Image:
			pg.links = append(pg.links, link{dest: n.Destination.Str(pg.body), line: lineOf(firstOffset(n, pg.body)), isImage: true})
		case *ast.AutoLink:
			dest := n.Destination.Str(pg.body)
			if !strings.HasPrefix(dest, "mailto:") {
				pg.links = append(pg.links, link{dest: dest, line: lineOf(firstOffset(n, pg.body))})
			}
		case *ast.RawHTML:
			var raw bytes.Buffer
			start := -1
			for _, s := range n.Value.Indices() {
				if start < 0 {
					start = s.Start
				}
				raw.Write(pg.body[s.Start:s.Stop])
			}
			collectHTMLLinks(&pg.links, raw.Bytes(), lineOf(start))
		case *ast.HTMLBlock:
			var raw bytes.Buffer
			start := -1
			for _, s := range n.Value.Segments() {
				if start < 0 {
					start = s.Start
				}
				raw.Write(s.Bytes(pg.body))
			}
			collectHTMLLinks(&pg.links, raw.Bytes(), lineOf(start))
		}
		return ast.WalkContinue, nil
	})
	return pg
}

func collectHTMLLinks(links *[]link, raw []byte, line int) {
	z := xnethtml.NewTokenizer(bytes.NewReader(raw))
	for {
		tt := z.Next()
		switch tt {
		case xnethtml.ErrorToken:
			return
		case xnethtml.StartTagToken, xnethtml.SelfClosingTagToken:
			tagBytes, hasAttr := z.TagName()
			tag := strings.ToLower(string(tagBytes))
			for hasAttr {
				k, v, more := z.TagAttr()
				hasAttr = more
				attr := strings.ToLower(string(k))
				val := strings.TrimSpace(string(v))
				if val == "" {
					continue
				}
				switch attr {
				case "href":
					if tag == "a" {
						*links = append(*links, link{dest: val, line: line})
					} else {
						*links = append(*links, link{dest: val, line: line, rawHTMLSrc: true})
					}
				case "src":
					*links = append(*links, link{dest: val, line: line, rawHTMLSrc: true})
				case "srcset":
					for _, part := range strings.Split(val, ",") {
						fields := strings.Fields(part)
						if len(fields) > 0 {
							*links = append(*links, link{dest: fields[0], line: line, rawHTMLSrc: true})
						}
					}
				}
			}
		}
	}
}

func firstOffset(n ast.Node, source []byte) int {
	if p := n.Pos(); p >= 0 {
		return p
	}
	offset := 0
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		pos := c.Pos()
		if pos < 0 {
			return ast.WalkContinue, nil
		}
		switch c := c.(type) {
		case *ast.Text:
			offset = pos
		case *ast.CodeSpan:
			offset = pos + codeSpanTrim(c.Value.Bytes(source))
		default:
			return ast.WalkContinue, nil
		}
		return ast.WalkStop, nil
	})
	return offset
}

func plainText(n ast.Node, source []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch c := c.(type) {
		case *ast.Text:
			b.WriteString(smartypantsDashes(html.UnescapeString(string(c.Value.Bytes(source)))))
			if c.SoftLineBreak() {
				// Astro/HAST preserves a literal newline for soft line breaks, which github-slugger strips rather than converting to a hyphen.
				b.WriteByte('\n')
			}
		case *ast.AutoLink:
			b.WriteString(c.Label.Str(source))
		case *ast.CodeSpan:
			raw := c.Value.Bytes(source)
			trim := codeSpanTrim(raw)
			b.Write(raw[trim : len(raw)-trim])
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// smartypantsDashes mirrors @astrojs/markdown-remark's default remark-smartypants
// dashes transform: exact runs of two ASCII hyphens outside code spans become an
// em dash (which github-slugger strips), while single hyphens and runs of three
// or more hyphens stay ASCII hyphens.
func smartypantsDashes(s string) string {
	if !strings.Contains(s, "--") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == '-' {
			j := i
			for j < len(s) && s[j] == '-' {
				j++
			}
			if j-i == 2 {
				b.WriteRune('—')
			} else {
				b.WriteString(s[i:j])
			}
			i = j
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// uniqueSlug mirrors github-slugger's BananaSlug.slug collision resolution so
// duplicate headings skip over IDs already claimed by an earlier literal heading.
func uniqueSlug(heading string, occurrences map[string]int) string {
	base := slugify(heading)
	result := base
	for {
		if _, exists := occurrences[result]; !exists {
			break
		}
		occurrences[base]++
		result = fmt.Sprintf("%s-%d", base, occurrences[base])
	}
	occurrences[result] = 0
	return result
}

func codeSpanTrim(raw []byte) int {
	if len(raw) < 2 || util.IsBlank(raw) {
		return 0
	}
	first, last := raw[0], raw[len(raw)-1]
	if (first == ' ' || first == '\n') && (last == ' ' || last == '\n') {
		return 1
	}
	return 0
}

func slugify(heading string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(heading) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsMark(r), r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	return b.String()
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
