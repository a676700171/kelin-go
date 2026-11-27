package httpapp

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Homepage summaries never expose the public store's command methods.
type NativeHomepageForumReader interface {
	Query(context.Context, repository.NativeForumPublicQuery) (repository.NativeForumPublicList, error)
}

type NativeHomepageForumTitleReader interface {
	Titles(context.Context, repository.NativeForumTitleQuery) ([]repository.NativeForumPublicPost, error)
}

type NativeHomepageForumProvider struct {
	Storage  NativeHomepageForumReader
	Matching auth.WAPCultureSteps
}

type NativeHomepageForumSummary struct {
	Items         []frontend.HomepageItem
	Mode          int64
	SeparateRows  bool
	PendingReason string
}

var _ NativeHomepageForumReader = repository.NativeForumPublicRepository{}

// LoadForumSummary consumes the five arguments inside [bbs=N_M_X_Y_Z].
// The caller must first complete the homepage's existing common admission.
// Unsupported selectors remain explicit pending entries, not approximate data.
func (p NativeHomepageForumProvider) LoadForumSummary(ctx context.Context, page frontend.PageContext, arguments string) (out NativeHomepageForumSummary, err error) {
	if ctx == nil || page.SiteID == "" || page.ClassID == "" {
		return out, ErrNativeMemberPageSource
	}
	site, err := strconv.ParseInt(page.SiteID, 10, 64)
	if err != nil || site <= 0 || strconv.FormatInt(site, 10) != page.SiteID {
		return out, ErrNativeMemberPageSource
	}
	if _, err := frontend.NativePageURL(frontend.HomepagePath + "?" + url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}, "sid": {page.SID}}.Encode()); err != nil {
		return out, err
	}
	parts := strings.Split(arguments, "_")
	if len(parts) != 5 {
		return nativeHomepageForumPending("unproven compound forum selector"), nil
	}
	values := make([]int64, 5)
	for n, part := range parts {
		if part == "" {
			return nativeHomepageForumPending("unproven empty forum argument"), nil
		}
		for _, digit := range part {
			if digit < '0' || digit > '9' {
				return nativeHomepageForumPending("unproven compound or signed forum argument"), nil
			}
		}
		value, parseErr := strconv.ParseInt(part, 10, 64)
		if parseErr != nil || value > 2147483647 {
			return nativeHomepageForumPending("forum argument exceeds the proven Int32 range"), nil
		}
		values[n] = value
	}
	column, count, sort, size, mode := values[0], values[1], values[2], values[3], values[4]
	if mode != 0 && column != 0 {
		// Public Search includes child classes; its normal list excludes pinned
		// posts and orders by reply time. Neither is the exact GetTitle selector.
		return nativeHomepageForumPending("exact selected-class summary query is not migrated"), nil
	}
	if mode != 0 && sort != 1 {
		return nativeHomepageForumPending("requested forum summary ordering is not migrated"), nil
	}
	if count > 99 {
		return nativeHomepageForumPending("large-count forum summary delegate is not migrated"), nil
	}
	if mode != 0 && mode != 2 && mode != 3 && mode != 4 {
		return nativeHomepageForumPending("requested forum summary layout requires unavailable fields"), nil
	}
	out.Mode, out.SeparateRows = mode, mode > 0 || size == 0 || size > 5
	out.Items = []frontend.HomepageItem{}
	if count == 0 {
		return out, nil
	}
	if nativeMemberLoginMissing(p.Storage) || p.Matching.IndexOf == nil {
		return out, fmt.Errorf("%w: real forum reader or title culture", ErrNativeHomepagePending)
	}
	var posts []repository.NativeForumPublicPost
	if mode == 0 {
		reader, ok := p.Storage.(NativeHomepageForumTitleReader)
		if !ok || nativeMemberLoginMissing(reader) {
			return nativeHomepageForumPending("exact base-table summary reader is not connected"), nil
		}
		posts, err = reader.Titles(ctx, repository.NativeForumTitleQuery{SiteID: site, ClassID: column, Count: count, Sort: parts[2]})
		if err != nil {
			return out, err
		}
		if int64(len(posts)) > count {
			return out, ErrNativeMemberPageSource
		}
	} else {
		q := repository.NativeForumPublicQuery{SiteID: site, ClassID: 0, Page: 1, Size: count, Search: true}
		list, queryErr := p.Storage.Query(ctx, q)
		if queryErr != nil {
			return out, queryErr
		}
		if list.Size != count || list.Total < 0 || int64(len(list.Posts)) > count || len(list.Pinned) != 0 || (list.Total == 0 && (len(list.Posts) != 0 || list.Page != 0)) || (list.Total > 0 && list.Page != 1) {
			return out, ErrNativeMemberPageSource
		}
		posts = list.Posts
	}
	var previous int64
	seen := make(map[int64]bool)
	for n, post := range posts {
		if post.ID <= 0 || post.SiteID != site || post.ClassID < 0 || mode == 0 && column != 0 && post.ClassID != column ||
			seen[post.ID] || parts[2] == "1" && n > 0 && post.ID >= previous {
			return NativeHomepageForumSummary{}, ErrNativeMemberPageSource
		}
		seen[post.ID] = true
		previous = post.ID
		title, titleErr := auth.ShowWAPTitleImage(legacy.TextFromString(post.Title), legacy.TextFromString(strconv.FormatInt(size, 10)), legacy.TextFromString("bbs"), p.Matching.IndexOf, legacy.CLRLowerZhCN)
		if titleErr != nil || title == nil || strings.TrimSpace(title.String()) == "" {
			return NativeHomepageForumSummary{}, fmt.Errorf("%w: forum summary title: %v", ErrNativeHomepagePending, titleErr)
		}
		item := frontend.HomepageItem{Key: strconv.FormatInt(post.ID, 10), Label: title.String()}
		item.URL = frontend.BookViewPath + "?" + url.Values{"siteid": {page.SiteID}, "classid": {strconv.FormatInt(post.ClassID, 10)}, "id": {item.Key}, "sid": {page.SID}}.Encode()
		if _, err := frontend.NativePageURL(item.URL); err != nil {
			return NativeHomepageForumSummary{}, err
		}
		if mode == 2 || mode == 3 {
			date, dateErr := time.Parse("2006-01-02 15:04:05", post.Date)
			if dateErr != nil {
				return NativeHomepageForumSummary{}, ErrNativeMemberPageSource
			}
			item.Detail = date.Format("01-02")
		} else if mode == 4 {
			item.Detail = strconv.Itoa(n+1) + "."
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func nativeHomepageForumPending(reason string) NativeHomepageForumSummary {
	return NativeHomepageForumSummary{PendingReason: reason, Items: []frontend.HomepageItem{{Key: "pending", Label: "\u8bba\u575b\u5185\u5bb9\u5217\u8868", PendingReason: reason}}}
}

// Definition returns an isolated definition to merge before homepage preflight.
// It never alters the shared source, and values remain escaped template data.
func (s NativeHomepageForumSummary) Definition(key string) (*frontend.HomepageContent, error) {
	if key == "" || len(key) > 64 {
		return nil, ErrNativeMemberPageSource
	}
	for n, character := range key {
		if character < 'a' || character > 'z' {
			if n == 0 || character < '0' || character > '9' {
				return nil, ErrNativeMemberPageSource
			}
		}
	}
	if s.Mode != 0 && s.Mode != 2 && s.Mode != 3 && s.Mode != 4 {
		return nil, ErrNativeMemberPageSource
	}
	var body strings.Builder
	body.WriteString(`<div class="native-forum-summary">{{range $i,$post := .Lists.` + key + `}}`)
	if s.PendingReason != "" {
		body.WriteString(`<span class="native-module-pending">{{.Label}} <small>({{.PendingReason}})</small></span>`)
	} else {
		if s.SeparateRows {
			if s.Mode == 0 {
				body.WriteString(`{{if $i}}<br>{{else}} {{end}}`)
			} else {
				body.WriteString(`{{if $i}}<br>{{end}}`)
			}
		} else {
			body.WriteString(` `)
		}
		switch s.Mode {
		case 3:
			body.WriteString("\uff3b{{.Detail}}\uff3d")
		case 4:
			body.WriteString(`{{.Detail}}`)
		}
		body.WriteString(`<a href="{{.URL}}">{{.Label}}`)
		if s.Mode == 2 {
			body.WriteString(` <span class="right">{{.Detail}}</span>`)
		}
		body.WriteString(`</a>`)
	}
	body.WriteString(`{{end}}</div>`)
	return &frontend.HomepageContent{Template: body.String(), Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{key: slices.Clone(s.Items)}}, nil
}
