package diagram

import (
	"regexp"
	"sync"
)

var patterns sync.Map

func compiledOnFirstUse(p string) *regexp.Regexp {
	if re, ok := patterns.Load(p); ok {
		return re.(*regexp.Regexp)
	}
	re, _ := patterns.LoadOrStore(p, regexp.MustCompile(p))
	return re.(*regexp.Regexp)
}
