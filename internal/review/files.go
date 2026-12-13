package review

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// DocInfo describes a Markdown file for a list to choose from.
type DocInfo struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"` // relative to the directory searched
	Mod      time.Time `json:"mod"`
	Age      string    `json:"age"`
	Open     int       `json:"open"`
	Unsent   int       `json:"unsent"`
	Approved bool      `json:"approved"`
	Changed  bool      `json:"changed"` // since your last review, or since the last commit if you never reviewed it
}

// maxDocs bounds a search that starts somewhere huge, such as the home directory.
const maxDocs = 2000

// Docs lists the Markdown files under dir, newest first. Hidden directories
// and installed dependencies are skipped.
func Docs(dir string) []DocInfo {
	dir = Canon(dir)
	stop := time.Now().Add(3 * time.Second)
	reviews := map[string]*Review{}
	for _, r := range All() {
		reviews[r.Path] = r
	}
	dirty := gitChanged(dir)
	var out []DocInfo
	filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable: skip it
		}
		name := e.Name()
		if e.IsDir() {
			if p != dir && (strings.HasPrefix(name, ".") || slices.Contains([]string{"node_modules", "vendor", "target", "dist", "Library"}, name)) {
				return filepath.SkipDir
			}
			return nil
		}
		if len(out) >= maxDocs || time.Now().After(stop) {
			return filepath.SkipAll
		}
		if !IsMarkdown(p) {
			return nil
		}
		if d, ok := info(p, reviews[p]); ok {
			d.Name, _ = filepath.Rel(dir, p)
			d.Changed = d.Changed || reviews[p] == nil && dirty[p]
			out = append(out, d)
		}
		return nil
	})
	slices.SortStableFunc(out, func(a, b DocInfo) int { return b.Mod.Compare(a.Mod) })
	return out
}

// gitChanged returns the files under dir that differ from the last commit.
func gitChanged(dir string) map[string]bool {
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain", "-z", "--untracked-files=all", "--no-renames", ".").Output()
	if err != nil {
		return nil // not a repository
	}
	changed := map[string]bool{}
	for _, l := range strings.Split(string(out), "\x00") {
		if len(l) > 3 { // two letters of status, a space, the path from the root
			changed[filepath.Join(Root(dir), l[3:])] = true
		}
	}
	return changed
}

// Pending lists every file with open comments, wherever it is.
func Pending() []DocInfo {
	home, _ := os.UserHomeDir()
	var out []DocInfo
	for _, r := range All() {
		if d, ok := info(r.Path, r); ok && d.Open > 0 {
			d.Name = r.Path
			if rest, ok := strings.CutPrefix(r.Path, home+"/"); ok {
				d.Name = "~/" + rest
			}
			out = append(out, d)
		}
	}
	slices.SortStableFunc(out, func(a, b DocInfo) int { return b.Mod.Compare(a.Mod) })
	return out
}

func info(path string, r *Review) (DocInfo, bool) {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return DocInfo{}, false
	}
	d := DocInfo{Path: path, Mod: st.ModTime(), Age: Age(st.ModTime())}
	if r != nil {
		d.Open, d.Unsent = len(r.Open()), len(r.Unsent())
		src, _ := os.ReadFile(path)
		d.Approved = r.Approved == Hash(string(src))
		d.Changed = r.Baseline != nil && *r.Baseline != string(src)
	}
	return d, true
}

// Age describes how long ago something happened, such as "5m".
func Age(t time.Time) string {
	switch d := time.Since(t); {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return strings.TrimSuffix(d.Truncate(time.Minute).String(), "0s")
	case d < 24*time.Hour:
		return strings.TrimSuffix(d.Truncate(time.Hour).String(), "0m0s")
	case d < 60*24*time.Hour:
		return plural(int(d.Hours()/24), "day")
	default:
		return t.Format("Jan 2006")
	}
}
