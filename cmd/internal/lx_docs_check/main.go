// Command lx_docs_check checks the two-language documentation in SPECS/.
//
// Every NAME.md there is English and has a Russian copy NAME.ru.md next to it,
// except the task journals and reports (HISTORY.md, IMPLEMENTATION_REPORT.md):
// those may be one Russian file. For every pair it checks:
//
//   - both files exist;
//   - the header line of each file (AGENTS.md, "Language"):
//     `> 🌐 Русская версия: **[NAME.ru.md](NAME.ru.md)**.` in the English file and
//     `> 🌐 English version: **[NAME.md](NAME.md)**.` in the Russian copy;
//   - the headings match one to one: the same count, levels and numbering.
//
// For every file in SPECS/ it checks that relative links point at existing
// files and, for Markdown targets, at existing anchors. In a Russian copy a link
// to X.md is a finding when X.ru.md exists, except the link to the file's own
// English version and a link labelled EN / English / English version.
//
// It prints one line per finding and exits with 1 if there are any.
//
//	go run ./cmd/internal/lx_docs_check [repository root]
package main

import (
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var russianOnly = map[string]bool{
	"HISTORY.md":               true,
	"IMPLEMENTATION_REPORT.md": true,
}

var (
	fenceRe      = regexp.MustCompile("^\\s*(```|~~~)")
	headingRe    = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	numberRe     = regexp.MustCompile(`^(\d+(?:\.\d+)*)[.)]?(?:\s|$)`)
	inlineCodeRe = regexp.MustCompile("`[^`\n]*`")
	linkRe       = regexp.MustCompile(`\[((?:[^\[\]]|\[[^\]]*\])*)\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	explicitIDRe = regexp.MustCompile(`<a\s+(?:id|name)="([^"]+)"`)
	slugLinkRe   = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	slugTagRe    = regexp.MustCompile(`<[^>]+>`)
	schemeRe     = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
	englishLabel = regexp.MustCompile(`(?i)^\s*(EN|English|English version)\s*$`)
)

type finding struct {
	path string
	line int
	text string
}

type checker struct {
	root     string
	findings []finding
	anchors  map[string]map[string]bool
}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	c := &checker{root: root, anchors: map[string]map[string]bool{}}
	files, err := c.specFiles()
	if err != nil {
		fmt.Fprintln(os.Stderr, "lx_docs_check:", err)
		os.Exit(2)
	}
	for _, file := range files {
		c.checkPair(file)
		c.checkLinks(file)
	}
	sort.SliceStable(c.findings, func(i, j int) bool {
		if c.findings[i].path != c.findings[j].path {
			return c.findings[i].path < c.findings[j].path
		}
		return c.findings[i].line < c.findings[j].line
	})
	for _, f := range c.findings {
		fmt.Printf("%s:%d: %s\n", f.path, f.line, f.text)
	}
	fmt.Fprintf(os.Stderr, "lx_docs_check: %d finding(s) in %d file(s)\n", len(c.findings), len(files))
	if len(c.findings) > 0 {
		os.Exit(1)
	}
}

func (c *checker) report(path string, line int, format string, args ...any) {
	c.findings = append(c.findings, finding{path: path, line: line, text: fmt.Sprintf(format, args...)})
}

// specFiles lists the Markdown files under SPECS/, as paths relative to the root.
func (c *checker) specFiles() ([]string, error) {
	var files []string
	err := filepath.WalkDir(filepath.Join(c.root, "SPECS"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".md") {
			rel, err := filepath.Rel(c.root, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}

func (c *checker) read(rel string) (string, bool) {
	content, err := os.ReadFile(filepath.Join(c.root, filepath.FromSlash(rel)))
	if err != nil {
		return "", false
	}
	return string(content), true
}

func (c *checker) exists(rel string) bool {
	_, err := os.Stat(filepath.Join(c.root, filepath.FromSlash(rel)))
	return err == nil
}

func isRussian(rel string) bool {
	return strings.HasSuffix(rel, ".ru.md")
}

// englishOf maps X.ru.md to X.md.
func englishOf(rel string) string {
	return strings.TrimSuffix(rel, ".ru.md") + ".md"
}

func russianOf(rel string) string {
	return strings.TrimSuffix(rel, ".md") + ".ru.md"
}

// checkPair runs the pair checks once per pair, from the English side; a
// Russian copy without an English file is reported from the Russian side.
func (c *checker) checkPair(rel string) {
	if isRussian(rel) {
		base := filepath.Base(englishOf(rel))
		if !c.exists(englishOf(rel)) && !russianOnly[base] {
			c.report(rel, 1, "Russian copy without the English file %s", filepath.Base(englishOf(rel)))
		}
		return
	}
	base := filepath.Base(rel)
	ru := russianOf(rel)
	if !c.exists(ru) {
		if !russianOnly[base] {
			c.report(rel, 1, "no Russian copy %s", filepath.Base(ru))
		}
		return
	}
	en, _ := c.read(rel)
	rus, _ := c.read(ru)
	name := strings.TrimSuffix(base, ".md")
	c.checkHeader(rel, en, fmt.Sprintf("> 🌐 Русская версия: **[%s.ru.md](%s.ru.md)**.", name, name))
	c.checkHeader(ru, rus, fmt.Sprintf("> 🌐 English version: **[%s.md](%s.md)**.", name, name))

	enHeadings, ruHeadings := headings(en), headings(rus)
	if len(enHeadings) != len(ruHeadings) {
		c.report(ru, 1, "%d headings, the English file has %d", len(ruHeadings), len(enHeadings))
		return
	}
	for i := range enHeadings {
		e, r := enHeadings[i], ruHeadings[i]
		if e.level != r.level {
			c.report(ru, r.line, "heading %d is level %d, in the English file level %d (line %d)", i+1, r.level, e.level, e.line)
			return
		}
		if number(e.text) != number(r.text) {
			c.report(ru, r.line, "heading %d is numbered %q, in the English file %q (line %d)", i+1, number(r.text), number(e.text), e.line)
			return
		}
	}
}

// checkHeader looks for the language line among the first lines of the file.
func (c *checker) checkHeader(rel, content, want string) {
	lines := strings.SplitN(content, "\n", 12)
	for _, line := range lines[:min(len(lines), 11)] {
		if strings.TrimRight(line, " \r") == want {
			return
		}
	}
	c.report(rel, 1, "header line missing: %s", want)
}

type heading struct {
	line  int
	level int
	text  string
}

func headings(content string) []heading {
	var out []heading
	for i, line := range strings.Split(blankFences(content), "\n") {
		m := headingRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		out = append(out, heading{line: i + 1, level: len(m[1]), text: m[2]})
	}
	return out
}

func number(text string) string {
	m := numberRe.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return ""
	}
	return m[1]
}

// blankFences empties the lines of fenced code blocks, keeping line numbers.
func blankFences(content string) string {
	lines := strings.Split(content, "\n")
	fenced := false
	for i, line := range lines {
		if fenceRe.MatchString(line) {
			fenced = !fenced
			lines[i] = ""
			continue
		}
		if fenced {
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}

// slug follows GitHub's heading anchors closely enough for this repository.
func slug(text string) string {
	text = slugLinkRe.ReplaceAllString(text, "$1")
	text = slugTagRe.ReplaceAllString(text, "")
	text = strings.ToLower(strings.TrimSpace(text))
	var b strings.Builder
	for _, r := range text {
		switch {
		case r == ' ':
			b.WriteRune('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (c *checker) anchorSet(rel string) map[string]bool {
	if set, ok := c.anchors[rel]; ok {
		return set
	}
	content, _ := c.read(rel)
	set := map[string]bool{}
	for _, m := range explicitIDRe.FindAllStringSubmatch(content, -1) {
		set[m[1]] = true
	}
	seen := map[string]int{}
	for _, h := range headings(content) {
		s := slug(h.text)
		if n := seen[s]; n > 0 {
			set[fmt.Sprintf("%s-%d", s, n)] = true
		} else {
			set[s] = true
		}
		seen[s]++
	}
	c.anchors[rel] = set
	return set
}

func (c *checker) checkLinks(rel string) {
	content, ok := c.read(rel)
	if !ok {
		return
	}
	text := blankFences(content)
	text = inlineCodeRe.ReplaceAllStringFunc(text, func(s string) string {
		return strings.Repeat(" ", len(s))
	})
	dir := filepath.ToSlash(filepath.Dir(rel))
	ownEnglish := ""
	if isRussian(rel) {
		ownEnglish = englishOf(rel)
	}
	for _, m := range linkRe.FindAllStringSubmatchIndex(text, -1) {
		line := strings.Count(text[:m[0]], "\n") + 1
		image := m[0] > 0 && text[m[0]-1] == '!'
		label := text[m[2]:m[3]]
		target := text[m[4]:m[5]]
		if schemeRe.MatchString(target) || strings.HasPrefix(target, "//") {
			continue
		}
		file, fragment, _ := strings.Cut(target, "#")
		if decoded, err := url.PathUnescape(file); err == nil {
			file = decoded
		}
		resolved := rel
		if file != "" {
			resolved = filepath.ToSlash(filepath.Clean(filepath.Join(dir, file)))
		}
		if !c.exists(resolved) {
			c.report(rel, line, "broken link %s: no such file", target)
			continue
		}
		if fragment != "" && strings.HasSuffix(resolved, ".md") {
			if decoded, err := url.PathUnescape(fragment); err == nil {
				fragment = decoded
			}
			set := c.anchorSet(resolved)
			if !set[fragment] && !set[strings.ToLower(fragment)] {
				c.report(rel, line, "broken link %s: no such anchor", target)
				continue
			}
		}
		if image || ownEnglish == "" || !strings.HasSuffix(resolved, ".md") || isRussian(resolved) {
			continue
		}
		if resolved == ownEnglish || englishLabel.MatchString(label) {
			continue
		}
		if c.exists(russianOf(resolved)) {
			c.report(rel, line, "Russian copy links %s, the Russian copy %s exists", target, filepath.Base(russianOf(resolved)))
		}
	}
}
