// Package review stores feedback separately from Markdown files and tracks comments across revisions.
package review

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"redline/internal/mdparse"
)

const You = "you"

type Reply struct {
	Author string    `json:"author"`
	Body   string    `json:"body"`
	At     time.Time `json:"at"`
}

type Comment struct {
	ID       string    `json:"id"`
	Severity string    `json:"severity"`
	Body     string    `json:"body"`
	Suggest  *string   `json:"suggest,omitempty"`
	Author   string    `json:"author"`
	At       time.Time `json:"at"`
	Start    int       `json:"start"`
	End      int       `json:"end"`
	Quote    string    `json:"quote"`
	Anchor   string    `json:"anchor,omitempty"`
	Heading  string    `json:"heading,omitempty"`
	Resolved bool      `json:"resolved,omitempty"`
	Sent     bool      `json:"sent,omitempty"`
	Replies  []Reply   `json:"replies,omitempty"`

	Lost bool `json:"-"`
}

type Submission struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}

type Review struct {
	Path      string      `json:"path"`
	Next      int         `json:"next"`
	Comments  []*Comment  `json:"comments"`
	Seen      string      `json:"seen,omitempty"`
	Approved  string      `json:"approved,omitempty"`
	Rejected  string      `json:"rejected,omitempty"`
	Read      []string    `json:"read,omitempty"`
	Submitted *Submission `json:"submitted,omitempty"`

	Mod time.Time `json:"-"`

	OldSnapshot     *string `json:"baseline,omitempty"`
	unsavedSnapshot *string
}

func Hash(s string) string {
	const atOnce = 32 << 10
	hash := sha256.New()
	buffer := make([]byte, 0, min(len(s), atOnce))
	for s != "" {
		n := min(len(s), atOnce)
		buffer = append(buffer[:0], s[:n]...)
		_, _ = hash.Write(buffer)
		s = s[n:]
	}
	return hex.EncodeToString(hash.Sum(nil)[:8])
}

func Canon(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}

func StateDir() string {
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, "redline")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "redline")
}

func File(doc string) string { return filepath.Join(StateDir(), Hash(Canon(doc))+".json") }

func Load(doc string) (*Review, error) {
	r, err := read(File(doc))
	if errors.Is(err, fs.ErrNotExist) {
		return &Review{Path: Canon(doc), Next: 1}, nil
	}
	return r, err
}

func read(file string) (*Review, error) {
	r := &Review{Mod: ModTime(file)}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, r); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	r.adoptOldSnapshot()
	return r, nil
}

func All() []*Review {
	files, _ := filepath.Glob(filepath.Join(StateDir(), "*.json"))
	var out []*Review
	for _, f := range files {
		if r, err := read(f); err == nil {
			out = append(out, r)
		}
	}
	return out
}

func Update(doc string, fn func(*Review) error) (*Review, error) {
	file := File(doc)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(file+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	r, err := Load(doc)
	if err != nil {
		return nil, err
	}
	seenBefore := r.Seen
	if err := fn(r); err != nil {
		return nil, err
	}
	if r.unsavedSnapshot != nil {
		if err := writeSnapshot(snapshotFile(doc, r.Seen), *r.unsavedSnapshot); err != nil {
			return nil, err
		}
		r.unsavedSnapshot = nil
	}
	b, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		return nil, err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, file); err != nil {
		return nil, err
	}
	r.Mod = ModTime(file)
	if seenBefore != "" && seenBefore != r.Seen {
		_ = os.Remove(snapshotFile(doc, seenBefore))
	}
	return r, nil
}

func ModTime(file string) time.Time {
	if st, err := os.Stat(file); err == nil {
		return st.ModTime()
	}
	return time.Time{}
}

func Wait(doc string, fn func() error) error {
	if err := os.MkdirAll(StateDir(), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(File(doc)+".ask", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return err
	}
	return fn()
}

func Asked(doc string) bool {
	f, err := os.OpenFile(File(doc)+".ask", os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil
}

var Severities = []struct{ Name, Mark string }{
	{"blocker", "!!"}, {"issue", "!"}, {"question", "?"}, {"nit", "~"}, {"praise", "+"}, {"note", ""},
}

func ParseSeverity(s string) (severity, body string) {
	s = strings.TrimSpace(s)
	for _, v := range Severities {
		if rest, ok := strings.CutPrefix(s, v.Mark); ok && (v.Mark == "" || strings.TrimSpace(rest) != "") {
			return v.Name, strings.TrimSpace(rest)
		}
	}
	return "note", s
}

func Mark(severity string) string {
	for _, v := range Severities {
		if v.Name == severity {
			return v.Mark
		}
	}
	return ""
}

func (r *Review) Add(d *mdparse.Book, start, end int, author, text string, suggest *string) *Comment {
	sev, body := ParseSeverity(text)
	c := &Comment{
		ID: "c" + strconv.Itoa(max(r.Next, 1)), Severity: sev, Body: body, Suggest: suggest,
		Author: author, At: time.Now(), Start: start, End: end,
		Quote:   strings.Clone(d.Lines.Join(start-1, end)),
		Heading: d.SectionPath(start),
		Sent:    author != You,
	}
	r.Next = max(r.Next, 1) + 1
	r.Comments = append(r.Comments, c)
	return c
}

func (r *Review) Get(id string) (*Comment, error) {
	for _, c := range r.Comments {
		if c.ID == id {
			return c, nil
		}
	}
	return nil, fmt.Errorf("no comment %q on %s", id, r.Path)
}

func (c *Comment) Reply(author, body string) {
	if body = strings.TrimSpace(body); body != "" {
		c.Replies = append(c.Replies, Reply{Author: author, Body: body, At: time.Now()})
		c.Sent = author != You
	}
}

func (r *Review) Open() []*Comment {
	var out []*Comment
	for _, c := range r.Comments {
		if !c.Resolved {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b *Comment) int { return a.Start - b.Start })
	return out
}

func (r *Review) Unsent() []*Comment {
	return slices.DeleteFunc(r.Open(), func(c *Comment) bool { return c.Sent })
}

func (r *Review) MarkSent(cs []*Comment) {
	for _, s := range cs {
		if c, err := r.Get(s.ID); err == nil && c.Body == s.Body && c.Severity == s.Severity && len(c.Replies) == len(s.Replies) && same(c.Suggest, s.Suggest) {
			c.Sent = true
		}
	}
}

func Submit(doc, text string) error {
	_, err := Update(doc, func(r *Review) error {
		r.Submitted = &Submission{At: time.Now(), Text: text}
		return nil
	})
	return err
}

func Delivered(doc, text string, cs []*Comment) (*Review, error) {
	return Update(doc, func(r *Review) error {
		r.MarkSent(cs)
		r.See(text)
		return nil
	})
}

func same(a, b *string) bool { return a == b || a != nil && b != nil && *a == *b }

const minSimilar = 0.5

func (r *Review) Sync(d *mdparse.Book) bool {
	changed := false
	for _, c := range r.Comments {
		start, end, ok := Locate(d, c.Start, c.End, c.Quote, c.Anchor)
		c.Lost = !ok
		if !ok {
			continue
		}
		anchor := strings.Clone(d.Lines.Join(start-1, end))
		if anchor == c.Quote {
			anchor = ""
		}
		if start != c.Start || end != c.End || anchor != c.Anchor {
			c.Start, c.End, c.Anchor = start, end, anchor
			changed = true
		}
	}
	return changed
}

func Locate(d *mdparse.Book, start, end int, versions ...string) (int, int, bool) {
	text := ""
	for _, v := range versions {
		if strings.TrimSpace(v) == "" {
			continue
		}
		text = v
		if at, ok := d.Lines.Nearest(v, start-1); ok {
			return at + 1, at + 1 + strings.Count(v, "\n"), true
		}
	}
	return locateSimilar(d, start, end, text)
}

const (
	longestWordsTried = 8
	linesAlwaysTried  = 5000
)

func locateSimilar(d *mdparse.Book, start, end int, text string) (int, int, bool) {
	want, height := words(text), end-start+1
	telling := longestWords(want, longestWordsTried)
	isLarge := d.Lines.Len() > linesAlwaysTried
	best, from, to := 0.0, start, end
	try := func(first, last int) {
		candidate := d.Lines.Join(first-1, last)
		if isLarge && !holdsAny(candidate, telling) {
			return
		}
		score := similar(want, words(candidate))
		if score > best || score == best && abs(first-start) < abs(from-start) {
			best, from, to = score, first, last
		}
	}
	for page := range d.PageCount() {
		for _, b := range d.Pages(page, page+1).Blocks {
			try(b.Start, b.End)
		}
	}
	for first := 1; first+height-1 <= d.Lines.Len(); first++ {
		try(first, first+height-1)
	}
	return from, to, best >= minSimilar
}

func longestWords(all []string, count int) []string {
	sorted := slices.Clone(all)
	slices.SortStableFunc(sorted, func(a, b string) int { return len(b) - len(a) })
	return sorted[:min(count, len(sorted))]
}

func holdsAny(text string, words []string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(text, w) })
}

func abs(n int) int { return max(n, -n) }

func similar(a, b []string) float64 {
	count, n, common := map[string]int{}, 0, 0
	for _, w := range a {
		if strings.TrimSpace(w) != "" {
			count[w]++
			n++
		}
	}
	for _, w := range b {
		if strings.TrimSpace(w) != "" {
			n++
			if count[w] > 0 {
				count[w]--
				common++
			}
		}
	}
	if n == 0 {
		return 0
	}
	return 2 * float64(common) / float64(n)
}
