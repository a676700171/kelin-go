package httpapp

import (
	"errors"
	"html"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Latest GetHeadImgHTML (7E4B0DDD..., line9025), with attributes escaped and
// the normal frontend inert-fragment validator still applied. It is not UBB.
func nativeMemberProfileHeadImage(prefix, head string) (frontend.BookViewContent, error) {
	content, err := nativeMemberProfileHeadImageSource(prefix, head)
	if err != nil {
		return frontend.BookViewContent{}, err
	}
	if _, err := frontend.RenderBookViewContent(&content); err != nil {
		return frontend.BookViewContent{}, err
	}
	return content, nil
}

func nativeMemberProfileHeadImageSource(prefix, head string) (frontend.BookViewContent, error) {
	if prefix != "/" {
		return frontend.BookViewContent{}, ErrNativeMemberProfilePage
	}
	src, style := prefix+"bbs/head/64.gif", ""
	if head != "" {
		style = ` style="max-width:320;max-height:320;"`
		switch {
		case strings.HasPrefix(head, "http://qzapp.qlogo.cn"):
			src = head
		case strings.Contains(head, "/"):
			src = prefix + head
		default:
			src = prefix + "bbs/head/" + head
		}
	}
	content := frontend.BookViewContent{HTML: `<img src="` + html.EscapeString(src) + `"` + style + ` alt="` + "\u5934\u50cf" + `"/>`}
	return content, nil
}

func nativeMemberProfileAvatarForm(prefix string, page nativeMemberResolvedPage, values legacy.RequestValues, snapshot repository.NativeMemberProfileSnapshot) (*frontend.MemberProfileAvatarEditor, error) {
	system, err := legacy.NativeMemberRequestValue(values, "sysimg", page.filter)
	if err != nil {
		return nil, err
	}
	if len(system) == 0 {
		system = legacy.TextFromString("1")
	}
	index, err := legacy.ParseCLRInt64ZhCN(system)
	if err != nil || index < 1 || index > 64 || strconv.FormatInt(index, 10) != system.String() {
		return nil, ErrNativeMemberProfilePage
	}
	head, err := snapshot.Value("headimg")
	if err != nil {
		return nil, err
	}
	content, err := nativeMemberProfileHeadImage(prefix, head.String)
	if err != nil {
		return nil, err
	}
	link := func(key string, index int64) frontend.BookListLink {
		result := nativeMemberProfileLink(page.context, key, "/bbs/modifyhead.html", true)
		u, _ := url.Parse(result.URL)
		q := u.Query()
		q.Set("sysimg", strconv.FormatInt(index, 10))
		u.RawQuery = q.Encode()
		result.URL = u.String()
		return result
	}
	form := &frontend.MemberProfileAvatarEditor{CurrentAvatar: content, SystemIndex: int(index), SystemImageURL: prefix + "bbs/head/" + system.String() + ".gif", HTTPPrefix: prefix,
		Male: link("male", 1), Female: link("female", 63)}
	if index > 1 && index < 64 {
		previous := link("previous", index-1)
		form.Previous = &previous
	}
	if index < 63 {
		next := link("next", index+1)
		form.Next = &next
	}
	return form, nil
}

// BackURL is presentation context, never an identity or authorization input.
// Keep native same-site destinations and the original extra UrlDecode, while
// rejecting credentials, ambiguous keys and external/legacy response bridges.
func nativeMemberProfileBack(raw string, page frontend.PageContext, depth int) (string, error) {
	if depth > 2 {
		return "", ErrNativeMemberProfilePage
	}
	if raw == "" {
		return nativeMemberProfileLink(page, "directory", frontend.MemberProfileDirectoryPath, true).URL, nil
	}
	decoded, err := url.QueryUnescape(raw)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(decoded)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Fragment != "" || u.Opaque != "" || u.ForceQuery {
		return "", ErrNativeMemberProfilePage
	}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	if strings.HasSuffix(strings.ToLower(u.Path), ".aspx") {
		u.Path = strings.ToLower(u.Path[:len(u.Path)-5]) + ".html"
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q["siteid"]) != 1 || q.Get("siteid") != page.SiteID {
		return "", ErrNativeMemberProfilePage
	}
	for key, values := range q {
		if key != strings.ToLower(key) || len(values) != 1 {
			return "", ErrNativeMemberProfilePage
		}
		switch key {
		case "password", "logpass", "needpassword", "csrf", "token", "cookie":
			return "", ErrNativeMemberProfilePage
		case "classid":
			if values[0] != page.ClassID {
				return "", ErrNativeMemberProfilePage
			}
		case "sid":
			if values[0] != "" && values[0] != page.SID {
				return "", ErrNativeMemberProfilePage
			}
		case "backurl":
			back, err := nativeMemberProfileBack(values[0], page, depth+1)
			if err != nil {
				return "", err
			}
			q.Set(key, back)
		}
	}
	u.RawQuery = q.Encode()
	native, err := frontend.NativePageURL(u.String())
	if err != nil {
		return "", errors.Join(ErrNativeMemberProfilePage, err)
	}
	return native, nil
}
