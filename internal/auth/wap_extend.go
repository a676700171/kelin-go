package auth

import (
	"errors"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

// Lunar construction has observable range/rounding behavior. Its factory stays
// explicit while content/culture/HTTP dependencies are still being connected.
type WAPExtendLunar interface {
	Week() (legacy.Text, error)
	Date(time.Time) (legacy.Text, error)
}

type WAPExtendMessageInput struct {
	Ver, UserID, SiteID, HTTPStart, SID, ClassID legacy.Text
}

type WAPExtendSteps struct {
	Now                    func() (time.Time, error)
	NewLunar               func(time.Time) (WAPExtendLunar, error)
	FormatDate             func(string, time.Time) (legacy.Text, error)
	NewRandom              func() (WAPChromeRandom, error)
	IndexOf                WAPCultureIndexOf
	Class, Site            func(*WAPWMLContext) (any, error)
	ClassName              func(any) (legacy.Text, error)
	SiteName               func(any) (legacy.Text, error)
	UA                     func(legacy.Text, legacy.Text, legacy.Text, legacy.Text, int) (legacy.Text, error)
	VS, Nav                func(*WAPWMLContext) (legacy.Text, error)
	Hello                  func() (legacy.Text, error)
	Count                  func(string, legacy.Text) (legacy.Text, error)
	Online                 func(legacy.Text, legacy.Text) (legacy.Text, error)
	AllCount               func() (legacy.Text, error)
	Message                func(WAPExtendMessageInput, legacy.Text) (legacy.Text, error)
	AutoMessage            func(WAPExtendMessageInput) (legacy.Text, error)
	LayoutUI               func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	PreserveLayoutNewlines bool
	// Instrument actual UTF-16 Replace results, including the two domain edits.
	ObserveReplace func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error
}

var ErrWAPExtendPending = errors.New("original Extend content/lunar/culture dependencies are missing")

func NewWAPExtendLunar(date time.Time) (WAPExtendLunar, error) {
	lunar, err := legacy.NewCLRLunar(date)
	if err != nil {
		// Do not return a typed nil as a non-nil interface after constructor failure.
		return nil, err
	}
	return lunar, nil
}

// FormatWAPExtendDateZhCN matches the captured Framework zh-CN formats only.
// Time is converted to the embedded business zone, never the host's local zone.
func FormatWAPExtendDateZhCN(kind string, date time.Time) (legacy.Text, error) {
	date = date.In(legacy.Shanghai())
	var value string
	switch kind {
	case "general":
		// Framework's general pattern uses H, not HH.
		value = date.Format("2006/1/2 ") + strconv.Itoa(date.Hour()) + date.Format(":04:05")
	case "short":
		value = date.Format("2006/1/2")
	case "time":
		value = date.Format("15:04:05")
	default:
		return nil, ErrWAPExtendPending
	}
	return legacy.TextFromString(value), nil
}

// ExtendWAP preserves getExtendFun's entire order and uncaught failures. Even
// plain/empty content constructs Lunar and Random and reads models/domain.
func ExtendWAP(source legacy.Text, w *WAPWMLContext, p WAPExtendSteps) (legacy.Text, error) {
	if w == nil || source == nil {
		return nil, legacy.ErrCLRNullString
	}
	if p.Now == nil || p.NewLunar == nil || p.FormatDate == nil || p.NewRandom == nil || p.IndexOf == nil || p.Class == nil || p.Site == nil || p.ClassName == nil || p.SiteName == nil || p.UA == nil || p.VS == nil || p.Nav == nil || p.Hello == nil || p.Count == nil || p.Online == nil || p.AllCount == nil || p.Message == nil || p.AutoMessage == nil {
		return nil, ErrWAPExtendPending
	}
	text := legacy.TextFromString
	replace := func(input legacy.Text, pattern string, value legacy.Text) (legacy.Text, error) {
		if input == nil {
			return nil, legacy.ErrCLRNullString
		}
		result := replaceWAPMessageText(input, pattern, value)
		if p.ObserveReplace != nil {
			if err := p.ObserveReplace(input, text(pattern), value, result); err != nil {
				return nil, err
			}
		}
		return result, nil
	}
	var err error
	set := func(pattern string, value legacy.Text) error {
		source, err = replace(source, pattern, value)
		return err
	}
	// Original post text keeps its CRLF conversion; HTML layouts must not
	// inject break tags into restored CSS/JS in either supported mobile version.
	if !textEqual(w.Ver, "3") && !textEqual(w.Ver, "4") && !(p.PreserveLayoutNewlines && (textEqual(w.Ver, "2") || textEqual(w.Ver, "5"))) {
		if err := set("\r\n", text("<br/>")); err != nil {
			return nil, err
		}
	}
	for _, pair := range [][2]string{{"///", "<br/>"}, {"[br]", "<br/>"}, {"[tab]", "&nbsp;"}, {"&amp;gt;", "&gt;"}, {"&amp;lt;", "&lt;"}} {
		if err := set(pair[0], text(pair[1])); err != nil {
			return nil, err
		}
	}
	markup := [][2]string{{"[hr]", "<hr/>"}, {"[li]", "<li>"}, {"[/li]", "</li>"}}
	if textEqual(w.Ver, "1") || textEqual(w.CSS, "") {
		markup = [][2]string{{"[hr]", "<br/>----------<br/>"}, {"[/div][div=", "[/div]<br/>[div="}, {"[/li][li]", "<br/>"}, {"[/li]", ""}, {"[li]", ""}}
	}
	for _, pair := range markup {
		if err := set(pair[0], text(pair[1])); err != nil {
			return nil, err
		}
	}
	for _, align := range []string{"left", "center", "right"} {
		if err := set("["+align+"]", text(`</p><p align="`+align+`">`)); err != nil {
			return nil, err
		}
	}
	now, err := p.Now()
	if err != nil {
		return nil, err
	}
	lunar, err := p.NewLunar(now.In(legacy.Shanghai()))
	if err != nil {
		return nil, err
	}
	if lunar == nil {
		return nil, legacy.ErrCLRNullString
	}
	week, err := lunar.Week()
	if err != nil {
		return nil, err
	}
	if err := set("[weekday]", week); err != nil {
		return nil, err
	}
	dateToken := func(token, kind string) error {
		now, err := p.Now()
		if err != nil {
			return err
		}
		value, err := p.FormatDate(kind, now.In(legacy.Shanghai()))
		if err != nil {
			return err
		}
		return set(token, value)
	}
	if err := dateToken("[now]", "general"); err != nil {
		return nil, err
	}
	for _, part := range []string{"year", "month", "day", "hour", "minute", "second"} {
		now, err := p.Now()
		if err != nil {
			return nil, err
		}
		now = now.In(legacy.Shanghai())
		var number int
		switch part {
		case "year":
			number = now.Year()
		case "month":
			number = int(now.Month())
		case "day":
			number = now.Day()
		case "hour":
			number = now.Hour()
		case "minute":
			number = now.Minute()
		case "second":
			number = now.Second()
		}
		if err := set("["+part+"]", text(strconv.Itoa(number))); err != nil {
			return nil, err
		}
	}
	if err := dateToken("[date]", "short"); err != nil {
		return nil, err
	}
	index, err := p.IndexOf(source, text("[ttcc]"))
	if err != nil {
		return nil, err
	}
	if index >= 0 {
		now, err := p.Now()
		if err != nil {
			return nil, err
		}
		value, err := lunar.Date(now.In(legacy.Shanghai()))
		if err != nil {
			return nil, err
		}
		if err := set("[ttcc]", value); err != nil {
			return nil, err
		}
	}
	if err := dateToken("[time]", "time"); err != nil {
		return nil, err
	}
	if err := set("[nickname]", w.Nickname); err != nil {
		return nil, err
	}
	random, err := p.NewRandom()
	if err != nil {
		return nil, err
	}
	if random == nil {
		return nil, legacy.ErrCLRNullString
	}
	fid, err := random.NextRange(1000, 10000)
	if err != nil {
		return nil, err
	}
	if err := set("[fid]", text(strconv.Itoa(fid))); err != nil {
		return nil, err
	}
	for _, item := range []struct {
		token string
		value *legacy.Text
	}{{"siteid", &w.SiteID}, {"classid", &w.ClassID}, {"parentid", &w.ParentID}} {
		if err := set("["+item.token+"]", *item.value); err != nil {
			return nil, err
		}
	}
	for _, model := range []struct {
		token string
		read  func(*WAPWMLContext) (any, error)
		name  func(any) (legacy.Text, error)
	}{{"classname", p.Class, p.ClassName}, {"sitename", p.Site, p.SiteName}} {
		value, err := model.read(w)
		if err != nil {
			return nil, err
		}
		if value != nil {
			// The original getter runs again after the null check.
			value, err = model.read(w)
			if err != nil {
				return nil, err
			}
			if value == nil {
				return nil, legacy.ErrCLRNullString
			}
			name, err := model.name(value)
			if err != nil {
				return nil, err
			}
			if err := set("["+model.token+"]", name); err != nil {
				return nil, err
			}
		}
	}
	title := w.Title
	if title == nil {
		title = legacy.Text{}
	}
	if err := set("[title]", title); err != nil {
		return nil, err
	}
	id := legacy.Text{}
	if w.ID != 0 {
		id = text(strconv.FormatInt(w.ID, 10))
	}
	if err := set("[id]", id); err != nil {
		return nil, err
	}
	domain, err := replace(w.HTTPStart, "http:", legacy.Text{})
	if err != nil {
		return nil, err
	}
	domain, err = replace(domain, "/", legacy.Text{})
	if err != nil {
		return nil, err
	}
	if err := set("[domain]", domain); err != nil {
		return nil, err
	}
	for _, item := range []struct {
		token string
		value func() legacy.Text
	}{
		{"userid", func() legacy.Text { return w.UserID }}, {"sid", func() legacy.Text { return w.SID }},
		{"money", func() legacy.Text { return text(strconv.FormatInt(w.Money, 10)) }}, {"ver", func() legacy.Text { return w.Ver }},
		{"sid1", func() legacy.Text { return w.SID1 }}, {"sid2", func() legacy.Text { return w.SID2 }},
		{"cs", func() legacy.Text { return w.CS }}, {"lang", func() legacy.Text { return w.Lang }},
		{"myua", func() legacy.Text { return w.MyUA }}, {"width", func() legacy.Text { return w.Width }}, {"ip", func() legacy.Text { return w.IP }},
	} {
		if err := set("["+item.token+"]", item.value()); err != nil {
			return nil, err
		}
	}
	messageInput := func() WAPExtendMessageInput {
		return WAPExtendMessageInput{w.Ver, w.UserID, w.SiteID, w.HTTPStart, w.SID, w.ClassID}
	}
	for _, token := range []string{"ua", "ua1", "vs", "nv", "hello", "vtoday", "vyestaday", "vtotal", "vweek", "vmonth", "online", "valltotal", "message", "automsg"} {
		index, err := p.IndexOf(source, text("["+token+"]"))
		if err != nil {
			return nil, err
		}
		if index < 0 {
			continue
		}
		var value legacy.Text
		switch token {
		case "ua", "ua1":
			kind := 0
			if token == "ua1" {
				kind = 1
			}
			value, err = p.UA(w.MyUA, w.Ver, w.Lang, w.SID, kind)
		case "vs":
			value, err = p.VS(w)
		case "nv":
			value, err = p.Nav(w)
		case "hello":
			value, err = p.Hello()
		case "vtoday", "vyestaday", "vtotal", "vweek", "vmonth":
			value, err = p.Count(token, w.SiteUsername)
		case "online":
			value, err = p.Online(text("0"), w.SiteID)
		case "valltotal":
			value, err = p.AllCount()
		case "message":
			value, err = p.Message(messageInput(), text("0"))
		case "automsg":
			value, err = p.AutoMessage(messageInput())
		}
		if err != nil {
			return nil, err
		}
		if err := set("["+token+"]", value); err != nil {
			return nil, err
		}
	}
	if p.LayoutUI != nil {
		return p.LayoutUI(source, w)
	}
	return source, nil
}
