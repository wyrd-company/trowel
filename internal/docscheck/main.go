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
	dest   string
	line   int  // zero-based line in body
	counts bool // whether this link renders as a live usage (false for unreferenced ref definitions)
}

var (
	// Matches GitHub blob/tree/raw and raw.githubusercontent.com URLs pointing into docs/,
	// including slash-containing refs such as epic/release-0.4.0.
	designDocsURL = regexp.MustCompile(`^https?://(?:github\.com/wyrd-company/trowel/(?:blob|tree|raw)/.+?|raw\.githubusercontent\.com/wyrd-company/trowel/.+?)/docs/`)
	sameSiteURL   = regexp.MustCompile(`^https?://wyrd\.foo/docs/trowel(?:/|$|#)`)
	htmlAttrURL   = regexp.MustCompile(`(?i)\b(?:href|src)\s*=\s*["']([^"']+)["']`)
	autolinkRe    = regexp.MustCompile(`<(https?://[^<>\s]+)>`)
	refDefSameLn  = regexp.MustCompile(`^[ ]{0,3}\[([^\]]+)\]:[ \t]*(\S+)`)
	refDefLabelLn = regexp.MustCompile(`^[ ]{0,3}\[([^\]]+)\]:[ \t]*$`)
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
			if msg := resolveLink(pg, l, pages, listed, usedByProduct, validProduct); msg != "" {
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

func resolveLink(pg *page, l link, pages map[string]*page, listed, used map[string]bool, validProduct bool) string {
	dest := l.dest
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
			return ""
		}
		return "is absolute; link to same-product pages and assets by a path relative to the page"
	}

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
	expectedRel, err := filepath.Rel(filepath.Dir(filepath.FromSlash(pg.rel)), filepath.FromSlash(target))
	if err != nil {
		return "cannot compute relative path to " + target
	}
	expectedRel = filepath.ToSlash(expectedRel)
	if rawPath != expectedRel {
		return fmt.Sprintf("uses %q instead of the exact relative asset path %q required by wyrd.foo", rawPath, expectedRel)
	}
	if validProduct && l.counts && strings.Contains(pg.body, expectedRel) {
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

type refDef struct {
	dest string
	line int
}

func normalizeRefLabel(label string) string {
	return strings.ToLower(strings.Join(strings.Fields(label), " "))
}

func parseBody(pg *page) {
	lines := strings.Split(pg.body, "\n")
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	counts := map[string]int{}

	// First pass: strip fenced code blocks, collect headings and reference definitions
	// (both single-line and multiline "[label]:\n  dest"), building a masked stream
	// with identical line count for multiline inline link and autolink scanning.
	refDefs := map[string]refDef{}
	maskedLines := make([]string, len(lines))

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimLeft(line, " \t")
		if len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') {
			ch := trimmed[0]
			n := 0
			for n < len(trimmed) && trimmed[n] == ch {
				n++
			}
			if n >= 3 {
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

		// Single-line reference definition: [label]: dest
		if m := refDefSameLn.FindStringSubmatch(line); m != nil {
			key := normalizeRefLabel(m[1])
			dest := unwrapAngleDest(m[2])
			if dest != "" {
				if _, exists := refDefs[key]; !exists {
					refDefs[key] = refDef{dest: dest, line: i}
				}
			}
			continue
		}

		// Multiline reference definition:
		// [label]:
		//   dest
		if m := refDefLabelLn.FindStringSubmatch(line); m != nil && i+1 < len(lines) {
			nextFields := strings.Fields(lines[i+1])
			if len(nextFields) > 0 {
				key := normalizeRefLabel(m[1])
				dest := unwrapAngleDest(nextFields[0])
				if dest != "" {
					if _, exists := refDefs[key]; !exists {
						refDefs[key] = refDef{dest: dest, line: i + 1}
					}
					i++ // consume destination line
					continue
				}
			}
		}

		maskedLines[i] = line
	}

	// Replace inline code spans across the masked body with spaces (preserving newlines)
	// so multiline links and code spans inside link labels never confuse the scanner.
	masked := maskInlineCode(strings.Join(maskedLines, "\n"))

	// Scan inline links, reference usages, autolinks, and HTML href/src across masked text.
	usedRefs := map[string]bool{}
	scanMarkdownLinks(masked, refDefs, usedRefs, &pg.links)

	for _, m := range autolinkRe.FindAllStringSubmatchIndex(masked, -1) {
		dest := masked[m[2]:m[3]]
		ln := strings.Count(masked[:m[0]], "\n")
		pg.links = append(pg.links, link{dest: dest, line: ln, counts: true})
	}
	for _, m := range htmlAttrURL.FindAllStringSubmatchIndex(masked, -1) {
		dest := masked[m[2]:m[3]]
		ln := strings.Count(masked[:m[0]], "\n")
		pg.links = append(pg.links, link{dest: dest, line: ln, counts: true})
	}

	// Validate every reference definition; count it as an active asset usage only if referenced.
	for _, key := range sortedKeys(refDefs) {
		rd := refDefs[key]
		pg.links = append(pg.links, link{dest: rd.dest, line: rd.line, counts: usedRefs[key]})
	}
}

func unwrapAngleDest(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">") && len(s) >= 2 {
		return s[1 : len(s)-1]
	}
	return s
}

// maskInlineCode replaces CommonMark inline code spans with spaces while preserving
// newlines, so line offsets remain exact and backticks inside code never break link parsing.
func maskInlineCode(s string) string {
	out := []byte(s)
	i := 0
	for i < len(s) {
		if s[i] == '\\' && i+1 < len(s) {
			i += 2
			continue
		}
		if s[i] != '`' {
			i++
			continue
		}
		ticks := 0
		for i+ticks < len(s) && s[i+ticks] == '`' {
			ticks++
		}
		// Find a matching run of EXACTLY ticks backticks.
		j := i + ticks
		found := -1
		for j < len(s) {
			if s[j] != '`' {
				j++
				continue
			}
			run := 0
			for j+run < len(s) && s[j+run] == '`' {
				run++
			}
			if run == ticks {
				found = j + run
				break
			}
			j += run
		}
		if found < 0 {
			i += ticks
			continue
		}
		for k := i; k < found; k++ {
			if out[k] != '\n' {
				out[k] = ' '
			}
		}
		i = found
	}
	return string(out)
}

func scanMarkdownLinks(s string, refDefs map[string]refDef, usedRefs map[string]bool, out *[]link) {
	i := 0
	for i < len(s) {
		if s[i] == '\\' && i+1 < len(s) {
			i += 2
			continue
		}
		if s[i] != '[' {
			i++
			continue
		}
		labelStart := i + 1
		pos := labelStart
		depth := 1
		for pos < len(s) && depth > 0 {
			if s[pos] == '\\' && pos+1 < len(s) {
				pos += 2
				continue
			}
			switch s[pos] {
			case '[':
				depth++
			case ']':
				depth--
			}
			pos++
		}
		if depth != 0 {
			i++
			continue
		}
		labelEnd := pos - 1
		labelText := s[labelStart:labelEnd]
		ln := strings.Count(s[:i], "\n")

		// 1. Inline link/image: [text](dest) — may span multiple lines.
		if pos < len(s) && s[pos] == '(' {
			dest, endPos, ok := parseInlineDest(s, pos+1)
			if ok {
				if dest != "" {
					*out = append(*out, link{dest: dest, line: ln, counts: true})
				}
				i = endPos
				continue
			}
		}

		// 2. Full or collapsed reference link: [text][label] or [label][]
		if pos < len(s) && s[pos] == '[' {
			rStart := pos + 1
			rPos := rStart
			for rPos < len(s) && s[rPos] != ']' && s[rPos] != '[' {
				if s[rPos] == '\\' && rPos+1 < len(s) {
					rPos += 2
					continue
				}
				rPos++
			}
			if rPos < len(s) && s[rPos] == ']' {
				refLabel := s[rStart:rPos]
				if strings.TrimSpace(refLabel) == "" {
					refLabel = labelText
				}
				key := normalizeRefLabel(refLabel)
				if _, ok := refDefs[key]; ok {
					usedRefs[key] = true
				}
				i = rPos + 1
				continue
			}
		}

		// 3. Shortcut reference link: [label]
		key := normalizeRefLabel(labelText)
		if _, ok := refDefs[key]; ok {
			usedRefs[key] = true
			i = pos
			continue
		}

		i++
	}
}

func parseInlineDest(s string, pos int) (string, int, bool) {
	// Skip leading whitespace (including newlines).
	for pos < len(s) && (s[pos] == ' ' || s[pos] == '\t' || s[pos] == '\n') {
		pos++
	}
	if pos >= len(s) {
		return "", pos, false
	}
	var dest string
	if s[pos] == '<' {
		pos++
		start := pos
		for pos < len(s) && s[pos] != '>' && s[pos] != '\n' {
			if s[pos] == '\\' && pos+1 < len(s) {
				pos += 2
				continue
			}
			pos++
		}
		if pos >= len(s) || s[pos] != '>' {
			return "", pos, false
		}
		dest = s[start:pos]
		pos++
	} else {
		start := pos
		pdepth := 0
		for pos < len(s) {
			if s[pos] == '\\' && pos+1 < len(s) {
				pos += 2
				continue
			}
			if s[pos] == ' ' || s[pos] == '\t' || s[pos] == '\n' {
				break
			}
			if s[pos] == '(' {
				pdepth++
			} else if s[pos] == ')' {
				if pdepth == 0 {
					break
				}
				pdepth--
			}
			pos++
		}
		dest = s[start:pos]
	}

	// Skip optional title up to closing ')'.
	for pos < len(s) && (s[pos] == ' ' || s[pos] == '\t' || s[pos] == '\n') {
		pos++
	}
	if pos < len(s) && (s[pos] == '"' || s[pos] == '\'' || s[pos] == '(') {
		closeCh := s[pos]
		if closeCh == '(' {
			closeCh = ')'
		}
		pos++
		for pos < len(s) && s[pos] != closeCh {
			if s[pos] == '\\' && pos+1 < len(s) {
				pos += 2
				continue
			}
			pos++
		}
		if pos >= len(s) {
			return "", pos, false
		}
		pos++
		for pos < len(s) && (s[pos] == ' ' || s[pos] == '\t' || s[pos] == '\n') {
			pos++
		}
	}
	if pos >= len(s) || s[pos] != ')' {
		return "", pos, false
	}
	return strings.TrimSpace(dest), pos + 1, true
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
