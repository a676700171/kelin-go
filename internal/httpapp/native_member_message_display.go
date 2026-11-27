package httpapp

import (
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// Framework's Double formatter first materializes its 15-digit Number buffer;
// F0 then rounds midpoint away from zero (not Core's newer ties-to-even rule).
func nativeMessageF0(value float64) string {
	buffer := strconv.FormatFloat(value, 'g', 15, 64)
	materialized, e := strconv.ParseFloat(buffer, 64)
	if e != nil {
		return ""
	}
	rounded := math.Round(materialized)
	if rounded == 0 {
		rounded = 0
	}
	return strconv.FormatFloat(rounded, 'f', 0, 64)
}

func nativeMessageShowTime(now time.Time, date legacy.CLRDateTimeValue) (string, error) {
	if e := date.Validate(); e != nil {
		return "", e
	}
	current, e := legacy.CLRBusinessDateTime(now, 0)
	if e != nil {
		return "", e
	}
	const dayTicks int64 = 864000000000
	days := current.Ticks/dayTicks - date.Ticks/dayTicks
	ds := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(date.Ticks/dayTicks)).Add(time.Duration(date.Ticks%dayTicks) * 100)
	prefix := ""
	switch days {
	case 0:
		prefix = "\u4eca\u5929"
	case 1:
		prefix = "\u6628\u5929"
	case 2:
		prefix = "\u524d\u5929"
	}
	if days >= 2 {
		return prefix + strconv.Itoa(int(ds.Month())) + "\u6708" + strconv.Itoa(ds.Day()) + "\u65e5", nil
	}
	ticks := current.Ticks - date.Ticks
	minutes := float64(ticks) * 1.6666666666666667e-9
	if days == 0 && minutes < 1 {
		return nativeMessageF0(float64(ticks)*1e-7) + "\u79d2\u524d", nil
	}
	if days == 0 && minutes > 0 && minutes < 60 {
		return nativeMessageF0(minutes) + "\u5206\u949f\u524d", nil
	}
	if days == 0 && minutes > 60 && minutes < 1440 {
		return nativeMessageF0(minutes/60) + "\u5c0f\u65f6\u524d", nil
	}
	period := "\u5348\u591c"
	hour := ds.Hour()
	switch {
	case hour >= 4 && hour < 8:
		period = "\u65e9\u4e0a"
	case hour >= 8 && hour < 12:
		period = "\u4e0a\u5348"
	case hour >= 12 && hour < 14:
		period = "\u4e2d\u5348"
	case hour >= 14 && hour < 18:
		period = "\u4e0b\u5348"
	case hour >= 18 && hour < 23:
		period = "\u665a\u4e0a"
	}
	return prefix + " " + period, nil
}

func nativeMessageHeadImgURL(head legacy.Text) string {
	if len(head) == 0 {
		return "/bbs/head/64.gif"
	}
	value := head.String()
	if strings.HasPrefix(value, "http://qzapp.qlogo.cn") {
		return value
	}
	if strings.Contains(value, "/") {
		return "/" + value
	}
	return "/bbs/head/" + value
}

func (s NativeMemberMessageService) showDate(value legacy.CLRDateTimeValue) (string, error) {
	now, e := s.clock()
	if e != nil {
		return "", e
	}
	return nativeMessageShowTime(now, value)
}

func nativeMessagePagination(p nativeMessagePage, total, size, current int64, pageURL string) (*frontend.MemberMessagePagination, error) {
	if total < math.MinInt32 || total > math.MaxInt32 {
		return nil, legacy.ErrCLROverflow
	}
	if total < 0 || size <= 0 {
		return nil, auth.ErrNativeMemberMessage
	}
	pages := total / size
	if total%size != 0 {
		pages++
	}
	if current > pages {
		current = pages
	} else if current < 1 {
		current = 1
	}
	u, e := url.Parse(pageURL)
	if e != nil {
		return nil, e
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return nil, e
	}
	if e := frontend.MemberMessageURL(pageURL, p.page.context); e != nil {
		return nil, e
	}
	q.Del("page")
	jumpHidden := make([]frontend.NativeHiddenField, 0, len(q))
	keys := make([]string, 0, len(q))
	for key := range q {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		values := q[key]
		if len(values) != 1 {
			return nil, auth.ErrNativeMemberMessage
		}
		jumpHidden = append(jumpHidden, frontend.NativeHiddenField{Name: key, Value: values[0]})
	}
	if q.Get("sid") == "" {
		jumpHidden = append(jumpHidden, frontend.NativeHiddenField{Name: "sid", Value: p.page.context.SID})
	}
	out := &frontend.MemberMessagePagination{Mode: "html", Page: strconv.FormatInt(current, 10), Pages: strconv.FormatInt(pages, 10), Total: strconv.FormatInt(total, 10), Jump: &frontend.MemberMessagePageJump{ActionURL: u.Path, Value: strconv.FormatInt(current+1, 10), HiddenFields: jumpHidden}}
	link := func(page int64, kind, label string) frontend.MemberMessagePageLink {
		copyQuery := make(url.Values, len(q))
		for key, values := range q {
			copyQuery[key] = slices.Clone(values)
		}
		copyQuery.Set("page", strconv.FormatInt(page, 10))
		isCurrent := kind == "number" && page == current
		target := u.Path + "?" + copyQuery.Encode()
		if isCurrent {
			target = ""
		}
		return frontend.MemberMessagePageLink{MemberMessageLink: frontend.MemberMessageLink{Key: kind + "-" + strconv.FormatInt(page, 10), Label: label, URL: target}, Current: isCurrent, Kind: kind}
	}
	ver := p.page.display.Ver.String()
	if ver == "1" || ver == "2" {
		out.Mode = "mobile"
		if pages > 0 {
			out.Jump.Value = strconv.FormatInt(current, 10)
			out.Links = append(out.Links, link(current+1, "next", "\u4e0b\u4e00\u9875"), link(current-1, "previous", "\u4e0a\u4e00\u9875"))
		} else {
			out.Jump = nil
		}
		return out, nil
	}
	if current > 1 {
		out.Links = append(out.Links, link(current-1, "previous", " "))
	}
	group := (current+7)/8 - 1
	start := group*8 + 1
	for page := start; page <= pages && page < start+8; page++ {
		out.Links = append(out.Links, link(page, "number", strconv.FormatInt(page, 10)))
	}
	// The original always exposes next, including the last and zero-total pages.
	out.Links = append(out.Links, link(current+1, "next", "\u4e0b\u4e00\u9875"))
	return out, nil
}
