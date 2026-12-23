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

type DocInfo struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Mod      time.Time `json:"mod"`
	Age      string    `json:"age"`
	Open     int       `json:"open"`
	Unsent   int       `json:"unsent"`
	Approved bool      `json:"approved"`
	Changed  bool      `json:"changed"`
}

const maxDocs = 2000

func Docs(dir string) []DocInfo {
	dir = Canon(dir)
	stop := time.Now().Add(3 * time.Second)
	reviews := map[string]*Review{}
	for _, r := range All() {
		reviews[r.Path] = r
	}
	dirty := gitChanged(dir)
	var out []DocInfo
	_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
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

func gitChanged(dir string) map[string]bool {
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain", "-z", "--untracked-files=all", "--no-renames", ".").Output()
	if err != nil {
		return nil
	}
	changed := map[string]bool{}
	for l := range strings.SplitSeq(string(out), "\x00") {
		if len(l) > 3 {
			changed[filepath.Join(Root(dir), l[3:])] = true
		}
	}
	return changed
}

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
		current := Hash(string(src))
		d.Approved = r.Approved == current
		d.Changed = r.Seen != "" && r.Seen != current
	}
	return d, true
}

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
