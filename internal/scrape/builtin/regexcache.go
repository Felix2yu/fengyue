package builtin

import (
	"regexp"
	"sync"
)

// mustRe 按 pattern 缓存已编译的正则：站点适配器里的模式字面量每次调用都
// regexp.MustCompile 会造成大量一次性 regexp 分配，这里按内容缓存复用。
// 语义与 regexp.MustCompile 一致：非法模式 panic。
var (
	reCacheMu sync.RWMutex
	reCache   = make(map[string]*regexp.Regexp)
)

const reCacheLimit = 512

func mustRe(pattern string) *regexp.Regexp {
	reCacheMu.RLock()
	re, ok := reCache[pattern]
	reCacheMu.RUnlock()
	if ok {
		return re
	}
	re = regexp.MustCompile(pattern)
	reCacheMu.Lock()
	if len(reCache) < reCacheLimit {
		reCache[pattern] = re
	}
	reCacheMu.Unlock()
	return re
}
