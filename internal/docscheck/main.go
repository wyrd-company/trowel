// Command docscheck checks the user documentation in docs/user/ as wyrd.foo
// publishes it and validates every downloadable YAML example against Trowel's
// configuration parser.
//
// Run it from the repository root:
//
//	go run ./internal/docscheck
package main

import (
	"errors"
	"flag"
	"fmt"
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
	body    string
	line    int
	anchors map[string]bool
	links   []link
}

type link struct {
	dest string
	line int // zero-based line in body
}

var (
	designDocsURL = regexp.MustCompile(`^https?://(?:github\.com/wyrd-company/trowel/(?:blob|tree|raw)/[^/]+|raw\.githubusercontent\.com/wyrd-company/trowel/[^/]+)/docs/`)
	sameSiteURL   = regexp.MustCompile(`^https?://wyrd\.foo/docs/trowel(?:/|$|#)`)
	htmlAttrURL   = regexp.MustCompile(`(?i)\b(?:href|src)\s*=\s*["']([^"']+)["']`)
	refDefRe      = regexp.MustCompile(`^[ ]{0,3}\[([^\]]+)\]:[ \t]*(\S+)`)
	envRefRe      = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
)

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
	var others []string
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
		case rel == "docs.yml" || rel == changelog:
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
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(a))); err != nil {
			report("docs.yml: asset %s does not exist in %s", a, docsDir)
		}
	}
	for _, rel := range others {
		if !listed[rel] {
			report("%s: not listed in docs.yml assets, so wyrd.foo does not publish it", rel)
		}
	}

	// Track assets named by a product field or linked by exact relative path from an owning-product page.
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

	linkCount := 0
	for _, rel := range sortedKeys(pages) {
		pg := pages[rel]
		_, validProduct := m.Products[pg.product]
		if !validProduct {
			report("%s: front matter names product %q, which docs.yml does not have", rel, pg.product)
		}
		for _, l := range pg.links {
			linkCount++
			if msg := resolveLink(pg, l.dest, pages, listed, usedByProduct, validProduct); msg != "" {
				report("%s:%d: link %s %s", rel, pg.line+l.line, l.dest, msg)
			}
		}
	}

	for _, a := range m.Assets {
		if !usedByProduct[a] {
			report("docs.yml: asset %s is listed, but no owning-product page links to it by its exact relative path and no product field names it, so wyrd.foo does not publish it", a)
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

func resolveLink(pg *page, dest string, pages map[string]*page, listed, used map[string]bool, validProduct bool) string {
	u, err := url.Parse(dest)
	if err != nil {
		return "cannot be parsed: " + err.Error()
	}
	if u.Scheme != "" || u.Host != "" {
		if designDocsURL.MatchString(dest) && !strings.Contains(dest, "/docs/user/") {
			return "points into the design documents, which are not published"
		}
		if sameSiteURL.MatchString(dest) {
			return "uses a full wyrd.foo URL for a same-product link; use a file-relative link instead"
		}
		return ""
	}
	if u.Path == "" {
		if u.Fragment != "" && !pg.anchors[u.Fragment] {
			return "names a heading this page does not have"
		}
		return ""
	}
	if strings.HasPrefix(u.Path, "/") {
		if u.Path == "/docs/"+pg.product || strings.HasPrefix(u.Path, "/docs/"+pg.product+"/") {
			return "uses a root-relative same-product link; use a file-relative link instead"
		}
		if strings.HasPrefix(u.Path, "/docs/") && len(u.Path) > len("/docs/") {
			// Cross-product wyrd.foo link such as /docs/wyrwood.
			return ""
		}
		return "is absolute; link to same-product pages and assets by a path relative to the page"
	}

	// Preserve raw path without percent-decoding so publisher used-assets matching stays exact.
	rawPath := dest
	if i := strings.IndexAny(rawPath, "?#"); i >= 0 {
		rawPath = rawPath[:i]
	}

	target := path.Join(path.Dir(pg.rel), u.Path)
	if target == ".." || strings.HasPrefix(target, "../") {
		if strings.HasPrefix(target, "../") && !strings.HasPrefix(target, "../../") {
			return "points into docs/, outside " + docsDir + ": design documents are not published"
		}
		return "points outside " + docsDir + ", which wyrd.foo does not publish"
	}
	if target == changelog {
		return ""
	}
	if strings.HasSuffix(target, ".md") {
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
	// wyrd.foo's publisher checks that the exact unescaped relative path occurs in the owning page.
	expectedRel, err := filepath.Rel(filepath.Dir(filepath.FromSlash(pg.rel)), filepath.FromSlash(target))
	if err != nil {
		return "cannot compute relative path to " + target
	}
	expectedRel = filepath.ToSlash(expectedRel)
	if rawPath != expectedRel {
		return fmt.Sprintf("uses %q instead of the exact relative asset path %q required by wyrd.foo", rawPath, expectedRel)
	}
	if validProduct && strings.Contains(pg.body, expectedRel) {
		used[target] = true
	}
	return ""
}

func checkExamples(dir string) (int, []string) {
	exDir := filepath.Join(dir, "examples")
	entries, err := os.ReadDir(exDir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, []string{fmt.Sprintf("examples: %v", err)}
	}

	var problems []string
	count := 0
	var baseTutorial []byte
	var snippets []config.Source

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml") {
			continue
		}
		count++
		full := filepath.Join(exDir, name)
		raw, err := os.ReadFile(full)
		if err != nil {
			problems = append(problems, fmt.Sprintf("examples/%s: %v", name, err))
			continue
		}
		if name == "tutorial-trowel.yml" {
			baseTutorial = raw
		}
		if strings.Contains(name, "snippet") {
			snippets = append(snippets, config.Source{Path: "examples/" + name, Raw: raw})
			continue
		}
		if err := validateExampleSources([]config.Source{{Path: "examples/" + name, Raw: raw}}); err != nil {
			problems = append(problems, fmt.Sprintf("examples/%s: invalid configuration: %v", name, err))
		}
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

	pg := &page{
		rel:     rel,
		product: meta.Product,
		body:    body,
		line:    strings.Count(front, "\n") + 4,
		anchors: map[string]bool{},
	}
	parseBody(pg)
	return pg, nil
}

func parseBody(pg *page) {
	lines := strings.Split(pg.body, "\n")
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	counts := map[string]int{}

	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') {
			ch := trimmed[0]
			n := 0
			for n < len(trimmed) && trimmed[n] == ch {
				n++
			}
			if !inFence {
				inFence = true
				fenceChar = ch
				fenceLen = n
				continue
			}
			if ch == fenceChar && n >= fenceLen && strings.TrimSpace(trimmed[n:]) == "" {
				inFence = false
				continue
			}
		}
		if inFence {
			continue
		}

		// ATX headings.
		if strings.HasPrefix(trimmed, "#") {
			hashes := 0
			for hashes < len(trimmed) && trimmed[hashes] == '#' {
				hashes++
			}
			if hashes >= 1 && hashes <= 6 && hashes < len(trimmed) && trimmed[hashes] == ' ' {
				text := strings.TrimSpace(trimmed[hashes+1:])
				text = strings.TrimRight(text, "# ")
				slug := slugify(stripInlineMarkdown(text))
				if c := counts[slug]; c > 0 {
					pg.anchors[fmt.Sprintf("%s-%d", slug, c)] = true
				} else {
					pg.anchors[slug] = true
				}
				counts[slug]++
			}
		}

		// Markdown reference link definitions: [label]: dest "optional title"
		if m := refDefRe.FindStringSubmatch(line); m != nil {
			dest := strings.TrimSpace(m[2])
			if strings.HasPrefix(dest, "<") && strings.HasSuffix(dest, ">") {
				dest = dest[1 : len(dest)-1]
			}
			if dest != "" {
				pg.links = append(pg.links, link{dest: dest, line: i})
			}
			continue
		}

		// Strip inline code spans before scanning inline links and HTML attributes.
		cleaned := stripInlineCode(line)
		for _, dest := range extractMarkdownLinks(cleaned) {
			pg.links = append(pg.links, link{dest: dest, line: i})
		}
		for _, m := range htmlAttrURL.FindAllStringSubmatch(cleaned, -1) {
			pg.links = append(pg.links, link{dest: m[1], line: i})
		}
	}
}

func stripInlineCode(line string) string {
	var b strings.Builder
	i := 0
	for i < len(line) {
		if line[i] != '`' {
			b.WriteByte(line[i])
			i++
			continue
		}
		ticks := 0
		for i+ticks < len(line) && line[i+ticks] == '`' {
			ticks++
		}
		delim := strings.Repeat("`", ticks)
		end := strings.Index(line[i+ticks:], delim)
		if end < 0 {
			b.WriteString(delim)
			i += ticks
			continue
		}
		i = i + ticks + end + ticks
	}
	return b.String()
}

func extractMarkdownLinks(line string) []string {
	var dests []string
	i := 0
	for i < len(line) {
		open := strings.IndexByte(line[i:], '[')
		if open < 0 {
			break
		}
		pos := i + open + 1
		depth := 1
		for pos < len(line) && depth > 0 {
			switch line[pos] {
			case '\\':
				pos++
			case '[':
				depth++
			case ']':
				depth--
			}
			pos++
		}
		if depth != 0 || pos >= len(line) || line[pos] != '(' {
			i = i + open + 1
			continue
		}
		pos++ // skip '('
		start := pos
		pdepth := 1
		for pos < len(line) && pdepth > 0 {
			switch line[pos] {
			case '\\':
				pos++
			case '(':
				pdepth++
			case ')':
				pdepth--
			}
			pos++
		}
		if pdepth != 0 {
			break
		}
		raw := strings.TrimSpace(line[start : pos-1])
		// Drop optional Markdown link title after whitespace.
		if raw != "" {
			if strings.HasPrefix(raw, "<") {
				if gt := strings.IndexByte(raw, '>'); gt > 0 {
					raw = raw[1:gt]
				}
			} else if sp := strings.IndexAny(raw, " \t"); sp > 0 {
				raw = raw[:sp]
			}
			if raw != "" {
				dests = append(dests, raw)
			}
		}
		i = pos
	}
	return dests
}

func stripInlineMarkdown(s string) string {
	s = strings.ReplaceAll(s, "`", "")
	s = strings.ReplaceAll(s, "*", "")
	return s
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
