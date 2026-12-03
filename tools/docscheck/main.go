/*
Copyright (c) 2026 dateo GmbH

Project: Tyr
Created: 2026-12-03
Updated: 2026-12-03

This Source Code Form is subject to the terms of the Mozilla Public
License, v. 2.0. If a copy of the MPL was not distributed with this
file, You can obtain one at https://mozilla.org/MPL/2.0/.

SPDX-License-Identifier: MPL-2.0
*/

// Command docscheck checks that docs/ is a clean OKF bundle
// (docs/okf-types.md) and that the README matches the GitHub description:
//
//   - every page has frontmatter with type, title, a one-sentence
//     description, tags, status, timestamp and generated; type comes from
//     the table in docs/okf-types.md;
//   - the files named in sources exist, and such a page ends with
//     "# Citations";
//   - every folder has an index.md that lists its pages and subfolders;
//     only the root index.md has frontmatter (okf_version);
//   - log.md has "## YYYY-MM-DD" headings, newest first;
//   - relative links in docs/ and README.md point at files that exist;
//   - no page embeds an image exported from docs/diagrams/ (diagrams are
//     Mermaid);
//   - README.md has no frontmatter, and the first sentence of its first
//     paragraph is the description in .github/about.json.
//
// Run it from the repository root: go run ./tools/docscheck (make docs-check).
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

const docsDir = "docs"

var (
	required  = []string{"type", "title", "description", "tags", "status", "timestamp", "generated"}
	statuses  = []string{"draft", "stable", "deprecated"}
	keyRe     = regexp.MustCompile(`^([A-Za-z_]+):\s*(.*)$`)
	listRe    = regexp.MustCompile(`^\s+-\s+(.+)$`)
	linkRe    = regexp.MustCompile(`!?\[[^\]]*\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	srcRe     = regexp.MustCompile(`<(?:img|source)\s[^>]*?(?:src|srcset)="([^"]+)"`)
	typeRowRe = regexp.MustCompile("^\\|\\s*`([^`]+)`\\s*\\|")
	logHeadRe = regexp.MustCompile(`^## (\d{4}-\d{2}-\d{2})$`)
	sentEndRe = regexp.MustCompile(`[.!?]\s+\S`)
)

type page struct {
	path    string // relative to the repository root, slash-separated
	hasFM   bool
	fm      map[string]string
	sources []string
	body    []string // lines after the frontmatter, outside code fences
}

var problems []string

func fail(path, format string, args ...any) {
	problems = append(problems, path+": "+fmt.Sprintf(format, args...))
}

func main() {
	var pages []*page
	err := filepath.WalkDir(docsDir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".md") {
			pg, err := read(filepath.ToSlash(p))
			if err != nil {
				return err
			}
			pages = append(pages, pg)
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "docscheck:", err)
		os.Exit(2)
	}

	types := readTypes()
	for _, pg := range pages {
		checkPage(pg, types)
		checkLinks(pg.path, pg.body)
	}
	checkIndexes(pages)
	checkLog()
	checkReadme()

	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(os.Stderr, p)
		}
		fmt.Fprintf(os.Stderr, "docs-check: %d problem(s)\n", len(problems))
		os.Exit(1)
	}
	fmt.Printf("docs-check: %d pages OK\n", len(pages))
}

// read splits a Markdown file into its frontmatter and the lines outside
// code fences.
func read(path string) (*page, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	pg := &page{path: path, fm: map[string]string{}}
	i := 0
	if len(lines) > 0 && lines[0] == "---" {
		pg.hasFM = true
		last := ""
		for i = 1; i < len(lines) && lines[i] != "---"; i++ {
			if m := keyRe.FindStringSubmatch(lines[i]); m != nil {
				last = m[1]
				pg.fm[last] = strings.Trim(strings.TrimSpace(m[2]), `"'`)
			} else if m := listRe.FindStringSubmatch(lines[i]); m != nil && last == "sources" {
				pg.sources = append(pg.sources, strings.Trim(strings.TrimSpace(m[1]), `"'`))
			}
		}
		if i == len(lines) {
			fail(path, "frontmatter is not closed with ---")
		}
		i++
	}
	fence := ""
	for ; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if fence == "" && (strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")) {
			fence = t[:3]
			continue
		}
		if fence != "" {
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
			continue
		}
		pg.body = append(pg.body, lines[i])
	}
	return pg, nil
}

// readTypes returns the type values of the table in docs/okf-types.md.
func readTypes() []string {
	path := docsDir + "/okf-types.md"
	f, err := os.Open(path)
	if err != nil {
		fail(path, "missing: the bundle's type list")
		return nil
	}
	defer f.Close()
	var types []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if m := typeRowRe.FindStringSubmatch(sc.Text()); m != nil && m[1] != "type" {
			types = append(types, m[1])
		}
	}
	if len(types) == 0 {
		fail(path, "no types in its table")
	}
	return types
}

func checkPage(pg *page, types []string) {
	base := filepath.Base(pg.path)
	switch {
	case pg.path == docsDir+"/index.md":
		if pg.fm["okf_version"] == "" {
			fail(pg.path, "the root index needs frontmatter with okf_version")
		}
		return
	case base == "index.md" || pg.path == docsDir+"/log.md":
		if pg.hasFM {
			fail(pg.path, "must not have frontmatter")
		}
		return
	}
	if !pg.hasFM {
		fail(pg.path, "no frontmatter")
		return
	}
	for _, k := range required {
		if pg.fm[k] == "" {
			fail(pg.path, "frontmatter lacks %s", k)
		}
	}
	if t := pg.fm["type"]; t != "" && !slices.Contains(types, t) {
		fail(pg.path, "type %q is not in docs/okf-types.md", t)
	}
	if s := pg.fm["status"]; s != "" && !slices.Contains(statuses, s) {
		fail(pg.path, "status %q is not one of %s", s, strings.Join(statuses, ", "))
	}
	if ts := pg.fm["timestamp"]; ts != "" {
		if _, err := time.Parse(time.RFC3339, ts); err != nil {
			fail(pg.path, "timestamp %q is not RFC 3339", ts)
		}
	}
	if g := pg.fm["generated"]; g != "" && !(strings.Contains(g, "by:") && strings.Contains(g, "at:")) {
		fail(pg.path, "generated needs by and at")
	}
	if d := pg.fm["description"]; d != "" {
		if !strings.HasSuffix(d, ".") || sentEndRe.MatchString(d) {
			fail(pg.path, "description is not one sentence ending in a full stop")
		}
	}
	for _, s := range pg.sources {
		if _, err := os.Stat(s); err != nil {
			fail(pg.path, "source %s does not exist", s)
		}
	}
	if len(pg.sources) > 0 && !slices.Contains(pg.body, "# Citations") {
		fail(pg.path, "lists sources but has no # Citations")
	}
}

// checkLinks checks relative links and embedded images in the lines of
// file (outside code fences).
func checkLinks(file string, lines []string) {
	exported := diagramExports()
	dir := filepath.Dir(file)
	for _, l := range lines {
		var targets []string
		for _, m := range linkRe.FindAllStringSubmatch(l, -1) {
			targets = append(targets, m[1])
		}
		for _, m := range srcRe.FindAllStringSubmatch(l, -1) {
			targets = append(targets, m[1])
		}
		for _, t := range targets {
			if strings.Contains(t, "://") || strings.HasPrefix(t, "mailto:") || strings.HasPrefix(t, "#") {
				continue
			}
			if strings.HasPrefix(t, "/") {
				fail(file, "link %s is not relative", t)
				continue
			}
			t, _, _ = strings.Cut(t, "#")
			target := filepath.ToSlash(filepath.Clean(filepath.Join(dir, t)))
			if _, err := os.Stat(target); err != nil {
				fail(file, "link %s: %s does not exist", t, target)
			}
			if strings.HasPrefix(file, docsDir+"/") && exported[target] {
				fail(file, "embeds %s, exported from docs/diagrams/: use a Mermaid block", target)
			}
		}
	}
}

// diagramExports returns docs/images/<name>.svg for every
// docs/diagrams/<name>.<kind>.json (make diagrams).
func diagramExports() map[string]bool {
	out := map[string]bool{}
	files, _ := filepath.Glob(docsDir + "/diagrams/*.json")
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".json")
		if i := strings.LastIndex(name, "."); i > 0 {
			name = name[:i]
		}
		out[docsDir+"/images/"+name+".svg"] = true
	}
	return out
}

// checkIndexes checks that every folder with pages has an index.md that
// links to each of its pages and subfolders.
func checkIndexes(pages []*page) {
	dirs := map[string][]string{} // folder → its pages and subfolders
	for _, pg := range pages {
		dir, name := filepath.Dir(pg.path), filepath.Base(pg.path)
		if name != "index.md" {
			dirs[dir] = append(dirs[dir], name)
		}
		for d := dir; d != docsDir && d != "."; d = filepath.Dir(d) {
			parent, sub := filepath.Dir(d), filepath.Base(d)+"/"
			if !slices.Contains(dirs[parent], sub) {
				dirs[parent] = append(dirs[parent], sub)
			}
			if _, ok := dirs[d]; !ok {
				dirs[d] = nil
			}
		}
	}
	byPath := map[string]*page{}
	for _, pg := range pages {
		byPath[pg.path] = pg
	}
	keys := make([]string, 0, len(dirs))
	for d := range dirs {
		keys = append(keys, d)
	}
	sort.Strings(keys)
	for _, d := range keys {
		index := d + "/index.md"
		ip := byPath[filepath.ToSlash(index)]
		if ip == nil {
			fail(d, "has no index.md")
			continue
		}
		linked := map[string]bool{}
		for _, l := range ip.body {
			for _, m := range linkRe.FindAllStringSubmatch(l, -1) {
				t, _, _ := strings.Cut(m[1], "#")
				linked[t] = true
				if s, ok := strings.CutSuffix(t, "/index.md"); ok {
					linked[s+"/"] = true
				}
			}
		}
		for _, entry := range dirs[d] {
			if !linked[entry] {
				fail(ip.path, "does not list %s", entry)
			}
		}
	}
}

func checkLog() {
	path := docsDir + "/log.md"
	pg, err := read(path)
	if err != nil {
		fail(path, "missing")
		return
	}
	var dates []string
	for _, l := range pg.body {
		if m := logHeadRe.FindStringSubmatch(l); m != nil {
			if _, err := time.Parse(time.DateOnly, m[1]); err != nil {
				fail(path, "heading %s is not a date", m[1])
			}
			dates = append(dates, m[1])
		} else if strings.HasPrefix(l, "## ") {
			fail(path, "heading %q is not ## YYYY-MM-DD", l)
		}
	}
	if len(dates) == 0 {
		fail(path, "no ## YYYY-MM-DD headings")
	}
	for i := 1; i < len(dates); i++ {
		if dates[i] >= dates[i-1] {
			fail(path, "%s comes after %s: newest first, one heading per day", dates[i], dates[i-1])
		}
	}
}

// checkReadme compares the README's first sentence with about.json.
func checkReadme() {
	const path = "README.md"
	pg, err := read(path)
	if err != nil {
		fail(path, "missing")
		return
	}
	if pg.hasFM {
		fail(path, "must not have frontmatter")
	}
	checkLinks(path, pg.body)

	var para []string
	for _, l := range pg.body {
		t := strings.TrimSpace(l)
		if len(para) > 0 {
			if t == "" {
				break
			}
			para = append(para, t)
			continue
		}
		if t != "" && !strings.ContainsAny(t[:1], "<#!|[*->`") {
			para = append(para, t)
		}
	}
	text := strings.Join(para, " ")
	first := text
	if loc := sentEndRe.FindStringIndex(text); loc != nil {
		first = text[:loc[0]+1]
	}

	var about struct {
		Description string `json:"description"`
	}
	data, err := os.ReadFile(".github/about.json")
	if err == nil {
		err = json.Unmarshal(data, &about)
	}
	if err != nil {
		fail(".github/about.json", "%v", err)
		return
	}
	if first != about.Description {
		fail(path, "first sentence %q differs from the description in .github/about.json %q", first, about.Description)
	}
}
