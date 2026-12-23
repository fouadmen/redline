package tui

import "sync"

const mostLinks = 60000

type linkTable struct {
	mu   sync.Mutex
	at   map[string]uint16
	urls []string
}

func (l *linkTable) id(url string) uint16 {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if i, ok := l.at[url]; ok {
		return i
	}
	if l.at == nil {
		l.at, l.urls = map[string]uint16{}, []string{""}
	}
	if len(l.urls) > mostLinks {
		return 0
	}
	l.at[url] = uint16(len(l.urls))
	l.urls = append(l.urls, url)
	return l.at[url]
}

func (l *linkTable) url(i uint16) string {
	if l == nil {
		return ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if int(i) < len(l.urls) {
		return l.urls[i]
	}
	return ""
}
