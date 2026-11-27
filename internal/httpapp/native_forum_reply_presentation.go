package httpapp

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// The latest Book_Re template has no additional top/bottom advert block:
// showTop/showDown consume the actual common chrome already in PageContext.
// Author presentation is the latest five-argument GetColorNickName algorithm,
// not a modern card or a literal placeholder for icon/color/avatar conversion.
type NativeForumReplyOriginalPresentation struct{ Matching auth.WAPCultureSteps }

var _ NativeForumReplyPresentation = NativeForumReplyOriginalPresentation{}

func nativeReplyLang(value, lang string) string {
	parts := strings.Split(value, "|")
	index, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(lang))
	if err == nil && index >= 0 && index < int64(len(parts)) {
		return parts[index]
	}
	if len(parts) > 2 {
		return parts[2]
	}
	return parts[0]
}

func (s NativeForumReplyOriginalPresentation) Author(ctx context.Context, profile *auth.UserInfo, nickname, lang, ver string, now time.Time) (out frontend.BookViewAuthor, err error) {
	if ctx == nil || profile == nil || profile.SiteID <= 0 || profile.UserID < 0 {
		return out, auth.ErrNativeForumReply
	}
	out = frontend.BookViewAuthor{ID: strconv.FormatInt(profile.UserID, 10), Nickname: nativeMemberNoticeText(nickname)}
	end, err := legacy.CLRBusinessDateTime(profile.EndTime, 0)
	if err != nil {
		return out, err
	}
	text, err := auth.RenderWAPLayoutNickname(legacy.TextFromString(profile.IDName), legacy.TextFromString(nickname), legacy.TextFromString(lang), legacy.TextFromString(ver), end, auth.WAPLayoutNicknameSteps{
		Now: func() (legacy.CLRDateTimeValue, error) { return legacy.CLRBusinessDateTime(now, 0) }, Lower: legacy.CLRLowerZhCN, IndexOf: s.Matching.IndexOf,
		GetLang: func(value, lang legacy.Text) (legacy.Text, error) {
			return legacy.TextFromString(nativeReplyLang(value.String(), lang.String())), nil
		}, FormatDays: legacy.FormatCLRMembershipDoubleZhCN,
	})
	if err != nil {
		return out, err
	}
	z := html.NewTokenizer(strings.NewReader(text.String()))
	for token := z.Next(); token != html.ErrorToken; token = z.Next() {
		if token != html.StartTagToken && token != html.SelfClosingTagToken {
			continue
		}
		t := z.Token()
		if t.Data == "font" {
			for _, a := range t.Attr {
				if a.Key == "color" {
					out.Color = strings.TrimPrefix(a.Val, "#")
				}
			}
		}
		if t.Data == "img" {
			image := frontend.BookViewImage{}
			for _, a := range t.Attr {
				if a.Key == "src" {
					image.URL = a.Val
				}
				if a.Key == "alt" {
					image.Alt = a.Val
				}
			}
			if image.URL != "" {
				out.Icons = append(out.Icons, image)
			}
		}
	}
	if z.Err() != io.EOF {
		return out, z.Err()
	}
	head := profile.HeadImg
	if head == "" {
		head = "/bbs/head/64.gif"
	} else if strings.HasPrefix(head, "http://qzapp.qlogo.cn") {
	} else if strings.Contains(head, "/") {
		head = "/" + head
	} else {
		head = "/bbs/head/" + head
	}
	out.Avatar = &frontend.BookViewImage{URL: head, Alt: "\u5934\u50cf"}
	sex := "/Template/default/useinfo/miss-off.png"
	if profile.Sex == 1 && profile.IsOnline == "1" {
		sex = "/Template/default/useinfo/mr.png"
	} else if profile.Sex == 1 && profile.IsOnline == "0" {
		sex = "/Template/default/useinfo/mr-off.png"
	} else if profile.Sex == 0 && profile.IsOnline == "1" {
		sex = "/Template/default/useinfo/miss.png"
	}
	out.Icons = append(out.Icons, frontend.BookViewImage{URL: sex, Alt: "."})
	return out, nil
}

func (s NativeForumReplyOriginalPresentation) Chrome(ctx context.Context, r *http.Request, page frontend.PageContext, plan NativeMemberChromePlan) (*frontend.BookListFragment, *frontend.BookListFragment, *frontend.BookListFragment, *frontend.BookListFragment, error) {
	if ctx == nil || r == nil || r.URL == nil || (r.URL.Path != frontend.BookRepliesPath && r.URL.Path != frontend.BookViewPath) || plan.TopSHA256 == "" || plan.DownSHA256 == "" {
		return nil, nil, nil, nil, auth.ErrNativeForumReply
	}
	if fmt.Sprintf("%x", sha256.Sum256([]byte(plan.TopSource))) != strings.ToLower(plan.TopSHA256) || fmt.Sprintf("%x", sha256.Sum256([]byte(plan.DownSource))) != strings.ToLower(plan.DownSHA256) {
		return nil, nil, nil, nil, auth.ErrNativeForumReply
	}
	if err := frontend.ValidatePageContextNavigation(page); err != nil {
		return nil, nil, nil, nil, err
	}
	return nil, nil, nil, nil, nil
}
