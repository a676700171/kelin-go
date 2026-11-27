package httpapp

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"kelin-go/internal/auth"
	"kelin-go/internal/repository"
)

// WapTool's reply dictionary is distinct from System.Web.Application, but
// this native instance is explicitly owned by the same Application. Complete
// query facts prevent the old first-page cache from leaking a different filter.
type NativeForumReplyCache struct {
	Application *auth.WAPApplicationState
	mu          sync.RWMutex
	values      map[string]repository.NativeForumReplyPage
}

func NewNativeForumReplyCache(application *auth.WAPApplicationState) *NativeForumReplyCache {
	return &NativeForumReplyCache{Application: application, values: make(map[string]repository.NativeForumReplyPage)}
}
func nativeReplyCachePrefix(site, post int64) string {
	return "bbsRe" + strconv.FormatInt(site, 10) + strconv.FormatInt(post, 10)
}
func nativeReplyCacheKey(q repository.NativeForumReplyQuery) string {
	author := "all"
	if q.AuthorID != nil {
		author = strconv.FormatInt(*q.AuthorID, 10)
	}
	return nativeReplyCachePrefix(q.SiteID, q.PostID) + "|site=" + strconv.FormatInt(q.SiteID, 10) + "|post=" + strconv.FormatInt(q.PostID, 10) + "|class=" + strconv.FormatInt(q.ClassID, 10) + "|size=" + strconv.FormatInt(q.Size, 10) + "|author=" + author
}
func nativeReplyPageClone(value repository.NativeForumReplyPage) repository.NativeForumReplyPage {
	value.Rows = slices.Clone(value.Rows)
	value.Pinned = slices.Clone(value.Pinned)
	for i := range value.Rows {
		if value.Rows[i].Profile != nil {
			copy := *value.Rows[i].Profile
			value.Rows[i].Profile = &copy
		}
	}
	return value
}
func (c *NativeForumReplyCache) get(application *auth.WAPApplicationState, q repository.NativeForumReplyQuery) (repository.NativeForumReplyPage, bool, error) {
	if c == nil || application == nil || c.Application != application {
		return repository.NativeForumReplyPage{}, false, auth.ErrNativeForumReply
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	value, ok := c.values[nativeReplyCacheKey(q)]
	return nativeReplyPageClone(value), ok, nil
}
func (c *NativeForumReplyCache) add(application *auth.WAPApplicationState, q repository.NativeForumReplyQuery, value repository.NativeForumReplyPage) error {
	if c == nil || application == nil || c.Application != application || !q.Descending || value.Page != 1 {
		return auth.ErrNativeForumReply
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	key := nativeReplyCacheKey(q)
	if _, exists := c.values[key]; !exists {
		c.values[key] = nativeReplyPageClone(value)
	}
	return nil
}
func (c *NativeForumReplyCache) clear(application *auth.WAPApplicationState, key string) error {
	if c == nil || application == nil || c.Application != application || key == "" {
		return auth.ErrNativeForumReply
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if key == "0" {
		clear(c.values)
		return nil
	}
	// Retain original ClearDataBBSRe's substring eviction, not Set(key,nil).
	for cached := range c.values {
		if strings.Contains(cached, key) {
			delete(c.values, cached)
		}
	}
	return nil
}
