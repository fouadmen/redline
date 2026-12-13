// Package review stores comments on Markdown files and keeps them attached to
// the text they are about while the file changes.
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

// You is the author name for the person using the reviewer. Everyone else is
// an agent or another tool.
const You = "you"

// Reply is one message in a comment's thread.
type Reply struct {
	Author string    `json:"author"`
	Body   string    `json:"body"`
	At     time.Time `json:"at"`
}

// Comment is a note on a range of source lines.
type Comment struct {
	ID       string    `json:"id"`
	Severity string    `json:"severity"`
	Body     string    `json:"body"`
	Suggest  *string   `json:"suggest,omitempty"` // proposed replacement for the lines
	Author   string    `json:"author"`
	At       time.Time `json:"at"`
	Start    int       `json:"start"` // 1-based, inclusive
	End      int       `json:"end"`
	Quote    string    `json:"quote"`            // the text as it was when commented on
	Anchor   string    `json:"anchor,omitempty"` // the text it is attached to now, if it changed
	Heading  string    `json:"heading,omitempty"`
	Resolved bool      `json:"resolved,omitempty"`
	Sent     bool      `json:"sent,omitempty"` // the agent has seen the latest version
	Replies  []Reply   `json:"replies,omitempty"`

	Lost bool `json:"-"` // the text is no longer in the file
}

// Submission is a review handed over to whoever waits in "redline ask".
type Submission struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}

// Review is everything stored about one file.
type Review struct {
	Path      string      `json:"path"`
	Next      int         `json:"next"`
	Comments  []*Comment  `json:"comments"`
	Baseline  *string     `json:"baseline,omitempty"` // the text last reviewed, to show changes against
	Approved  string      `json:"approved,omitempty"` // hash of the approved text
	Rejected  string      `json:"rejected,omitempty"` // hash of the text you asked to change
	Read      []string    `json:"read,omitempty"`     // hashes of sections marked as read
	Submitted *Submission `json:"submitted,omitempty"`

	Mod time.Time `json:"-"` // when the stored file was written
}

// Hash identifies a piece of text.
func Hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:8])
}

// Canon returns the path a review is stored under.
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

// StateDir is where reviews are kept.
func StateDir() string {
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, "redline")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "redline")
}

// File returns where the review of a document is stored.
func File(doc string) string { return filepath.Join(StateDir(), Hash(Canon(doc))+".json") }

// Load reads the review of a document. No review yet is an empty one.
func Load(doc string) (*Review, error) {
	r, err := read(File(doc))
	if errors.Is(err, fs.ErrNotExist) {
		return &Review{Path: Canon(doc), Next: 1}, nil
	}
	return r, err
}

func read(file string) (*Review, error) {
	r := &Review{Mod: ModTime(file)} // before reading, so a later write is noticed
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, r); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return r, nil
}

// All returns every stored review.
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

// Update changes a stored review under a lock, so the reviewer and an agent's
// commands can't overwrite each other.
func Update(doc string, fn func(*Review) error) (*Review, error) {
	file := File(doc)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(file+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	defer lock.Close() // also releases the lock
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	r, err := Load(doc)
	if err != nil {
		return nil, err
	}
	if err := fn(r); err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		return nil, err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return nil, err
	}
	err = os.Rename(tmp, file)
	r.Mod = ModTime(file)
	return r, err
}

// ModTime returns when a file last changed, or zero if it doesn't exist.
func ModTime(file string) time.Time {
	if st, err := os.Stat(file); err == nil {
		return st.ModTime()
	}
	return time.Time{}
}

// Wait holds the document's "ask" lock until fn returns. Asked reports whether
// someone holds it.
func Wait(doc string, fn func() error) error {
	if err := os.MkdirAll(StateDir(), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(File(doc)+".ask", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return err
	}
	return fn()
}

// Asked reports whether an "redline ask" is waiting for this document.
func Asked(doc string) bool {
	f, err := os.OpenFile(File(doc)+".ask", os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	defer f.Close()
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil
}

// Severities, most urgent first. A comment can start with its mark.
var Severities = []struct{ Name, Mark string }{
	{"blocker", "!!"}, {"issue", "!"}, {"question", "?"}, {"nit", "~"}, {"praise", "+"}, {"note", ""},
}

// ParseSeverity splits a leading mark such as "!!" off a comment.
func ParseSeverity(s string) (severity, body string) {
	s = strings.TrimSpace(s)
	for _, v := range Severities {
		if rest, ok := strings.CutPrefix(s, v.Mark); ok && (v.Mark == "" || strings.TrimSpace(rest) != "") {
			return v.Name, strings.TrimSpace(rest)
		}
	}
	return "note", s
}

// Mark returns the prefix that gives a comment this severity.
func Mark(severity string) string {
	for _, v := range Severities {
		if v.Name == severity {
			return v.Mark
		}
	}
	return ""
}

// Add attaches a new comment to lines start to end.
func (r *Review) Add(d *mdparse.Doc, start, end int, author, text string, suggest *string) *Comment {
	sev, body := ParseSeverity(text)
	c := &Comment{
		ID: "c" + strconv.Itoa(max(r.Next, 1)), Severity: sev, Body: body, Suggest: suggest,
		Author: author, At: time.Now(), Start: start, End: end,
		Quote:   strings.Join(d.Lines[start-1:end], "\n"),
		Heading: d.SectionPath(d.BlockAt(start)),
		Sent:    author != You, // an agent's own comment is not news to it
	}
	r.Next = max(r.Next, 1) + 1
	r.Comments = append(r.Comments, c)
	return c
}

// Get finds a comment by ID.
func (r *Review) Get(id string) (*Comment, error) {
	for _, c := range r.Comments {
		if c.ID == id {
			return c, nil
		}
	}
	return nil, fmt.Errorf("no comment %q on %s", id, r.Path)
}

// Reply adds to a comment's thread. Your own reply makes the comment unsent.
func (c *Comment) Reply(author, body string) {
	if body = strings.TrimSpace(body); body != "" {
		c.Replies = append(c.Replies, Reply{Author: author, Body: body, At: time.Now()})
		c.Sent = author != You
	}
}

// Open returns the unresolved comments, in document order.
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

// Unsent returns the open comments the agent hasn't seen.
func (r *Review) Unsent() []*Comment {
	return slices.DeleteFunc(r.Open(), func(c *Comment) bool { return c.Sent })
}

// MarkSent records that the agent has these versions of the comments. One that
// was edited since stays unsent.
func (r *Review) MarkSent(cs []*Comment) {
	for _, s := range cs {
		if c, err := r.Get(s.ID); err == nil && c.Body == s.Body && c.Severity == s.Severity && len(c.Replies) == len(s.Replies) && same(c.Suggest, s.Suggest) {
			c.Sent = true
		}
	}
}

// Submit hands a review to the waiting "redline ask".
func Submit(doc, text string) error {
	_, err := Update(doc, func(r *Review) error {
		r.Submitted = &Submission{At: time.Now(), Text: text}
		return nil
	})
	return err
}

// Delivered records that an agent has these comments on this text. What it
// changes from here on shows up as a change.
func Delivered(doc, text string, cs []*Comment) (*Review, error) {
	return Update(doc, func(r *Review) error {
		r.MarkSent(cs)
		r.Baseline = &text
		return nil
	})
}

func same(a, b *string) bool { return a == b || a != nil && b != nil && *a == *b }

// minSimilar is how alike two texts must be for a comment to move from one to
// the other.
const minSimilar = 0.5

// Sync moves every comment to where its text is now. It reports whether a
// stored position changed.
func (r *Review) Sync(d *mdparse.Doc) bool {
	changed := false
	for _, c := range r.Comments {
		start, end, ok := Locate(d, c.Start, c.End, c.Quote, c.Anchor)
		c.Lost = !ok
		if !ok {
			continue // keep the last known position: the text may come back
		}
		anchor := strings.Join(d.Lines[start-1:end], "\n")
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

// Locate finds where text that was at lines start to end is now. It tries each
// version of the text as is, then looks for the most similar place.
func Locate(d *mdparse.Doc, start, end int, versions ...string) (int, int, bool) {
	text := ""
	for _, v := range versions {
		if strings.TrimSpace(v) == "" {
			continue
		}
		text = v
		want := strings.Split(v, "\n")
		best := -1
		for i := 0; i+len(want) <= len(d.Lines); i++ {
			if slices.Equal(d.Lines[i:i+len(want)], want) && (best < 0 || abs(i+1-start) < abs(best+1-start)) {
				best = i
			}
		}
		if best >= 0 {
			return best + 1, best + len(want), true
		}
	}

	// The text was edited. Take the most similar block, or run of as many lines.
	want, n := words(text), end-start+1
	best, from, to := 0.0, start, end
	try := func(a, b int) {
		s := similar(want, words(strings.Join(d.Lines[a-1:b], "\n")))
		if s > best || s == best && abs(a-start) < abs(from-start) {
			best, from, to = s, a, b
		}
	}
	for _, b := range d.Blocks {
		try(b.Start, b.End)
	}
	for a := 1; a+n-1 <= len(d.Lines); a++ {
		try(a, a+n-1)
	}
	return from, to, best >= minSimilar
}

func abs(n int) int { return max(n, -n) }

// similar is the share of words two texts have in common, from 0 to 1.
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
