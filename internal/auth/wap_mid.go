package auth

import (
	"encoding/binary"
	"errors"
	"slices"
	"sync"

	"kelin-go/internal/legacy"
)

type WAPTitleInput struct {
	Ver, Lang, Definition, UserID, HTTPStart legacy.Text
	SiteID, ClassID, SID                     legacy.Text
	WML                                      *WAPWMLContext
}

type WAPMidSteps struct {
	IndexOf        WAPCultureIndexOf
	IndexOfFrom    func(source, search legacy.Text, start int) (int, error)
	OpenCache      func() (legacy.Text, error)
	LookupCache    func(key legacy.Text) (legacy.Text, error)
	AddCache       func(key, value legacy.Text) error
	GetTitle       func(WAPTitleInput) (legacy.Text, error)
	Observe        func()
	CacheKeyPrefix legacy.Text
}

var (
	ErrWAPMidPending            = errors.New("original GetAllMid dependency is missing")
	ErrWAPContentCacheDuplicate = errors.New("original Dictionary.Add duplicate key")
	ErrWAPContentCacheNullKey   = errors.New("original Dictionary key was null")
)

// GetWAPAllMid preserves the original recursive replacement and two catches.
// The exclusion test is a culture-sensitive SUBSTRING search, not a module set.
func GetWAPAllMid(input WAPMidInput, p WAPMidSteps) (legacy.Text, error) {
	if p.Observe != nil {
		p.Observe()
	}
	source := input.Source
	prefix := concatWAPGateText(legacy.TextFromString("["), input.Module, legacy.TextFromString("="))
	recoverOriginal := func(err error) (legacy.Text, error) {
		if errors.Is(err, ErrWAPMidPending) {
			return nil, err
		}
		if source == nil {
			return nil, legacy.ErrCLRNullString
		}
		return replaceWAPMidText(source, prefix, legacy.TextFromString("[\u683c\u5f0f\u9519\u8befERROR=")), nil
	}
	if source == nil {
		return recoverOriginal(legacy.ErrCLRNullString)
	}
	if p.IndexOf == nil {
		return nil, ErrWAPMidPending
	}
	start, err := p.IndexOf(source, prefix)
	if err != nil {
		return recoverOriginal(err)
	}
	if start < 0 {
		return source, nil
	}
	if p.IndexOfFrom == nil {
		return nil, ErrWAPMidPending
	}
	end, err := p.IndexOfFrom(source, legacy.TextFromString("]"), start)
	if err != nil {
		return recoverOriginal(err)
	}
	if start < 0 || start+1 > len(source) || end < start+1 || end > len(source) {
		return recoverOriginal(legacy.ErrLegacySubstring)
	}
	definition := source[start+1 : end]
	if input.Module == nil {
		return recoverOriginal(ErrWAPCodeNull)
	}
	excluded, err := p.IndexOf(legacy.TextFromString("|users|link|wml|games|dl|adlink|linkactive|"), input.Module)
	if err != nil {
		return recoverOriginal(err)
	}
	cache := false
	if excluded < 0 {
		if p.OpenCache == nil {
			return nil, ErrWAPMidPending
		}
		open, err := p.OpenCache()
		if err != nil {
			return recoverOriginal(err)
		}
		cache = textEqual(open, "1")
	}
	token := concatWAPGateText(legacy.TextFromString("["), definition, legacy.TextFromString("]"))
	key := concatWAPGateText(p.CacheKeyPrefix, input.SiteID, token)
	var title legacy.Text
	if cache {
		if p.LookupCache == nil {
			return nil, ErrWAPMidPending
		}
		title, err = p.LookupCache(key)
		if err != nil {
			return recoverOriginal(err)
		}
	}
	if !cache || len(title) == 0 {
		if p.GetTitle == nil {
			return nil, ErrWAPMidPending
		}
		title, err = p.GetTitle(WAPTitleInput{Ver: input.Ver, Lang: input.Lang, Definition: definition, UserID: input.UserID, HTTPStart: input.HTTPStart, SiteID: input.SiteID, ClassID: input.ClassID, SID: input.SID, WML: input.WML})
		if err != nil {
			return recoverOriginal(err)
		}
		source = replaceWAPMidText(source, token, title)
		if cache {
			if p.AddCache == nil {
				return nil, ErrWAPMidPending
			}
			// Only Add is in the original inner catch. Empty/null cached values
			// remain misses, but duplicate Add does NOT update the existing entry.
			if err := p.AddCache(key, title); errors.Is(err, ErrWAPMidPending) {
				return nil, err
			}
		}
	} else {
		source = replaceWAPMidText(source, token, title)
	}
	input.Source = source
	result, err := GetWAPAllMid(input, p)
	if err != nil {
		return recoverOriginal(err)
	}
	return result, nil
}

func replaceWAPMidText(source, pattern, value legacy.Text) legacy.Text {
	out := make(legacy.Text, 0, len(source))
	for i := 0; i < len(source); {
		if i+len(pattern) <= len(source) && slices.Equal(source[i:i+len(pattern)], pattern) {
			out = append(out, value...)
			i += len(pattern)
		} else {
			out = append(out, source[i])
			i++
		}
	}
	return out
}

// A shared cache must be bound at the WapTool lifetime, not allocated per page.
// Default keys remain site + exact bracketed definition, just like the DLL;
// the explicit layout profile adds a namespace for its different title HTML.
type WAPContentCache struct {
	mu      sync.Mutex
	entries map[string]legacy.Text
}

func wapContentCacheKey(key legacy.Text) string {
	units := make([]byte, len(key)*2)
	for i, unit := range key {
		binary.LittleEndian.PutUint16(units[i*2:], unit)
	}
	return string(units)
}

func (c *WAPContentCache) Lookup(key legacy.Text) (legacy.Text, error) {
	if c == nil {
		return nil, legacy.ErrCLRNullString
	}
	if key == nil {
		return nil, ErrWAPContentCacheNullKey
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.entries[wapContentCacheKey(key)]), nil
}

func (c *WAPContentCache) Add(key, value legacy.Text) error {
	if c == nil {
		return legacy.ErrCLRNullString
	}
	if key == nil {
		return ErrWAPContentCacheNullKey
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]legacy.Text)
	}
	k := wapContentCacheKey(key)
	if _, exists := c.entries[k]; exists {
		return ErrWAPContentCacheDuplicate
	}
	c.entries[k] = slices.Clone(value)
	return nil
}
