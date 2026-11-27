package render

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

type bookReplyRenderOracleRow struct {
	ID, UserID, Top, Money, Reply, Down int64
	Nickname, Content                   legacy.Text
	Ticks                               string
	Kind                                int32
}

type bookReplyRenderOracleInput struct {
	Strings                                 map[string]legacy.Text
	Builder, Position, SmallImg, Admin, Web legacy.Text
	BookPub                                 legacy.Text `json:"book_pub"`
	Faces, Images                           []legacy.Text
	K, Page, Size, ResponseNullAt           int32
	Total, AllMoney                         string
	IsLock, SendMoney                       int64
	BookNull, ClassNull, SiteNull, WMLNull  bool
	Manager, NullResults                    bool
	Failure, Mutation                       string
	Rows                                    []*bookReplyRenderOracleRow
}

// JSON names with underscores differ from the CLR field names in the frame.
func (v *bookReplyRenderOracleInput) UnmarshalJSON(raw []byte) error {
	type plain bookReplyRenderOracleInput
	var fields struct {
		*plain
		AllMoney, Total               string
		AllMoneyJSON                  string `json:"all_money"`
		SendMoney                     int64  `json:"send_money"`
		IsLock                        int64  `json:"islock"`
		BookNull, ClassNull, SiteNull bool
		BookNullJSON                  bool  `json:"book_null"`
		ClassNullJSON                 bool  `json:"class_null"`
		SiteNullJSON                  bool  `json:"site_null"`
		WMLNull                       bool  `json:"wml_null"`
		NullResults                   bool  `json:"null_results"`
		ResponseNullAt                int32 `json:"response_null_at"`
	}
	fields.plain = (*plain)(v)
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	v.Total, v.AllMoney = fields.Total, fields.AllMoneyJSON
	v.SendMoney, v.IsLock = fields.SendMoney, fields.IsLock
	v.BookNull, v.ClassNull, v.SiteNull = fields.BookNullJSON, fields.ClassNullJSON, fields.SiteNullJSON
	v.WMLNull, v.NullResults, v.ResponseNullAt = fields.WMLNull, fields.NullResults, fields.ResponseNullAt
	return nil
}

type bookReplyRenderOracleEvent struct {
	Stage  string `json:"stage"`
	Values []any  `json:"values"`
}

type bookReplyRenderOracleCase struct {
	Name                           string
	Input                          bookReplyRenderOracleInput
	Error                          *string
	Body, InitialBody, Output      legacy.Text
	Events                         []bookReplyRenderOracleEvent
	Ended                          bool
	K                              int32
	Index                          string
	Timer, URL                     legacy.Text
	SameBuilder, SameList, SameWML bool
}

func (c *bookReplyRenderOracleCase) UnmarshalJSON(raw []byte) error {
	type plain bookReplyRenderOracleCase
	var data struct {
		*plain
		InitialBody legacy.Text `json:"initial_body"`
		SameBuilder bool        `json:"same_builder"`
		SameList    bool        `json:"same_list"`
		SameWML     bool        `json:"same_wml"`
	}
	data.plain = (*plain)(c)
	if err := json.Unmarshal(raw, &data); err != nil {
		return err
	}
	c.InitialBody, c.SameBuilder, c.SameList, c.SameWML = data.InitialBody, data.SameBuilder, data.SameList, data.SameWML
	return nil
}

func bookReplyRenderJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func replayBookReplyRender(t *testing.T, c bookReplyRenderOracleCase, indexOf func(legacy.Text, legacy.Text) (int, error)) {
	t.Helper()
	s, err := auth.NewWAPBookReplyState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	i := c.Input
	for key, out := range map[string]*legacy.Text{
		"INFO": &s.INFO, "ERROR": &s.ERROR, "siteid": &s.SiteID, "classid": &s.ClassID,
		"id": &s.ID, "lpage": &s.LPage, "sid": &s.SID, "http_start": &s.HTTPStart,
		"r": &s.R, "reply": &s.Reply, "reShowInfo": &s.ReplyShowInfo, "lang": &s.Lang,
		"userid": &s.UserID, "ot": &s.OT, "linkURL": &s.LinkURL, "getexpr": &s.GetExpr,
		"contentmax": &s.ContentMax, "KL_CheckIPTime": &s.CheckIPTime, "KL_CheckBBSreCount": &s.CheckBBSReCount, "ver": &s.Ver,
	} {
		*out = i.Strings[key]
	}
	var initialBuilder *legacy.Text
	if i.Builder != nil {
		builder := append(legacy.Text{}, i.Builder...)
		initialBuilder = &builder
	}
	s.HTML = initialBuilder
	s.Faces, s.FaceImages = i.Faces, i.Images
	s.K, s.CurrentPage, s.PageSize = i.K, i.Page, i.Size
	s.Total, err = strconv.ParseInt(i.Total, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	s.AllMoney, err = strconv.ParseInt(i.AllMoney, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	s.Class.Position, s.Class.SmallImg, s.Class.Admin = i.Position, i.SmallImg, i.Admin
	if i.ClassNull {
		s.Class = nil
	}
	site := auth.NewWAPUserModel()
	site.IsCheck, site.SiteMoneyName = 1, legacy.TextFromString("money<&>")
	s.Site = site
	if i.SiteNull {
		s.Site = nil
	}
	s.Book = auth.NewWAPBBSModel()
	s.Book.IsLock, s.Book.SendMoney, s.Book.BookPub = i.IsLock, i.SendMoney, i.BookPub
	if i.BookNull {
		s.Book = nil
	}
	var initialList *auth.WAPBBSReplyList
	if i.Rows != nil {
		initialList = &auth.WAPBBSReplyList{Rows: make([]*auth.WAPBBSReplyModel, len(i.Rows))}
		for n, row := range i.Rows {
			if row == nil {
				continue
			}
			ticks, err := strconv.ParseInt(row.Ticks, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			initialList.Rows[n] = &auth.WAPBBSReplyModel{ID: row.ID, UserID: row.UserID, BookTop: row.Top, MyGetMoney: row.Money, Reply: row.Reply, IsDown: row.Down, Nickname: row.Nickname, Content: row.Content, ReDate: legacy.CLRDateTimeValue{Ticks: ticks, Kind: row.Kind}}
		}
		s.ReplyList = initialList
	} else {
		s.ReplyList = nil
	}
	s.WML = &auth.WAPWMLContext{}
	if i.WMLNull {
		s.WML = nil
	}
	initialWML := s.WML
	output := legacy.TextFromString("response-prefix:")
	events := []bookReplyRenderOracleEvent{}
	counts := map[string]int{}
	probe := errors.New("controlled original render failure")
	end := errors.New("controlled original Response.End")
	observedEnd := false
	wmlName := func(w *auth.WAPWMLContext) legacy.Text {
		if w == nil {
			return legacy.TextFromString("null")
		}
		if w == initialWML {
			return legacy.TextFromString("initial")
		}
		return legacy.TextFromString("replacement")
	}
	record := func(stage string, args ...any) error {
		counts[stage]++
		name := stage + strconv.Itoa(counts[stage])
		values := make([]any, len(args))
		for n, arg := range args {
			switch value := arg.(type) {
			case int64:
				values[n] = strconv.FormatInt(value, 10)
			case int32:
				values[n] = strconv.FormatInt(int64(value), 10)
			default:
				values[n] = value
			}
		}
		events = append(events, bookReplyRenderOracleEvent{name, values})
		if i.Failure == name {
			return probe
		}
		if i.Mutation == name {
			builder := legacy.TextFromString("replacement:")
			s.HTML, s.HTTPStart, s.SID = &builder, legacy.TextFromString("/changed/"), legacy.TextFromString("changed-sid")
			switch stage {
			case "money":
				s.AllMoney, s.GetExpr = 99, legacy.TextFromString("changed-exp")
				s.WML = &auth.WAPWMLContext{URL: legacy.TextFromString("changed-url")}
			case "lang":
				if counts[stage] == 1 {
					s.WML = &auth.WAPWMLContext{}
					if s.Ver.String() == "1" {
						s.Ver = legacy.TextFromString("2")
					} else {
						s.Ver = legacy.TextFromString("1")
					}
				}
			case "date":
				s.ReplyList = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{}}
				s.K = 2147483647
			case "manager":
				s.ReplyList = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{}}
			case "convert":
				s.WML = &auth.WAPWMLContext{}
			}
		}
		return nil
	}
	result := func(value legacy.Text) legacy.Text {
		if i.NullResults {
			return nil
		}
		return value
	}
	txt := legacy.TextFromString
	write := func(value legacy.Text) error {
		if err := record("write", value); err != nil {
			return err
		}
		output = append(output, value...)
		return nil
	}
	p := WAPBookReplyRenderSteps{
		GetLang: func(v legacy.Text) (legacy.Text, error) {
			return result(bookReplyRenderConcat(txt("L["), v, txt("]"))), record("lang", v)
		},
		Top: func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			return result(bookReplyRenderConcat(txt("TOP["), v, txt("]"))), record("top", v, wmlName(w))
		},
		SiteMoneyName: func(v, lang legacy.Text) (legacy.Text, error) {
			return result(bookReplyRenderConcat(txt("COIN["), v, txt("/"), lang, txt("]"))), record("money", v, lang)
		},
		WEB:          func(v legacy.Text) (legacy.Text, error) { return i.Web, record("web", v) },
		CheckManager: func(allow, admin legacy.Text) (bool, error) { return i.Manager, record("manager", allow, admin) },
		ArrayPart: func(v legacy.Text, delimiter uint16, at int) (legacy.Text, error) {
			return auth.BasePageArrayPart(v, delimiter, at), record("array", v, txt(string(rune(delimiter))), int32(at))
		},
		FormatDate: func(v legacy.CLRDateTimeValue) (legacy.Text, error) {
			if err := record("date", txt("{0:MM-dd HH:mm}"), v.Ticks, int32(v.Kind)); err != nil {
				return nil, err
			}
			if i.NullResults {
				return nil, nil
			}
			return legacy.FormatCLRReplyDateZhCN(txt("{0:MM-dd HH:mm}"), v)
		},
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) { return result(txt("VS")), record("vs", wmlName(w)) },
		Convert: func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			return result(bookReplyRenderConcat(txt("C["), v, txt("]"))), record("convert", v, wmlName(w))
		},
		Down: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return result(txt("DOWN")), record("down", wmlName(w))
		},
		Response: func() (func(legacy.Text) error, error) {
			if err := record("response"); err != nil {
				return nil, err
			}
			if counts["response"] == int(i.ResponseNullAt) {
				return nil, nil
			}
			return write, nil
		},
		Write: write,
		Clear: func() error {
			if err := record("clear"); err != nil {
				return err
			}
			output = legacy.Text{}
			return nil
		},
		End: func() error {
			if err := record("end"); err != nil {
				return err
			}
			observedEnd = true
			return end
		},
		IndexOf: indexOf,
	}
	_, err = RenderWAPBookReply(s, p)
	errorType := ""
	if err != nil {
		switch {
		case errors.Is(err, probe):
			errorType = "System.InvalidOperationException"
		case errors.Is(err, end):
			errorType = "StandaloneReplyProbe+EndBoundary"
		case errors.Is(err, legacy.ErrCLRNullString):
			errorType = "System.NullReferenceException"
		default:
			var typed interface{ CLRType() string }
			if errors.As(err, &typed) {
				errorType = typed.CLRType()
			} else {
				errorType = err.Error()
			}
		}
	}
	wantError := ""
	if c.Error != nil {
		wantError = *c.Error
	}
	var body, initial, timer, url legacy.Text
	if s.HTML != nil {
		body = *s.HTML
	}
	if initialBuilder != nil {
		initial = *initialBuilder
	}
	if s.WML != nil {
		timer, url = s.WML.Timer, s.WML.URL
	}
	if wantError != errorType || bookReplyRenderJSON(c.Events) != bookReplyRenderJSON(events) || !bookReplyRenderEqual(c.Body, body) || !bookReplyRenderEqual(c.InitialBody, initial) || !bookReplyRenderEqual(c.Output, output) || c.K != s.K || c.Index != strconv.FormatInt(s.Index, 10) || !bookReplyRenderEqual(c.Timer, timer) || !bookReplyRenderEqual(c.URL, url) || c.SameBuilder != (s.HTML == initialBuilder) || c.SameList != (s.ReplyList == initialList || initialList == nil && s.ReplyList == nil) || c.SameWML != (s.WML == initialWML) || c.Ended != observedEnd {
		t.Fatalf("original standalone render differs: wantErr=%s gotErr=%s\nevents want=%s\ngot=%s\nbody want=%s\ngot=%s\ninitial want=%s\ngot=%s\noutput want=%s\ngot=%s\nK=%d/%d index=%s/%d timer=%s/%s url=%s/%s", wantError, errorType, bookReplyRenderJSON(c.Events), bookReplyRenderJSON(events), bookReplyRenderJSON(c.Body), bookReplyRenderJSON(body), bookReplyRenderJSON(c.InitialBody), bookReplyRenderJSON(initial), bookReplyRenderJSON(c.Output), bookReplyRenderJSON(output), c.K, s.K, c.Index, s.Index, bookReplyRenderJSON(c.Timer), bookReplyRenderJSON(timer), bookReplyRenderJSON(c.URL), bookReplyRenderJSON(url))
	}
}

func TestBookReplyRenderOriginalWholeASPX(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_book_reply_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "B23EA31623EC9A3C303DDDD9C76D938D053293FCA00C254623055D65F65A3176" {
		t.Fatal("original standalone render fixture hash changed")
	}
	var fixture struct {
		Cases []bookReplyRenderOracleCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 149 {
		t.Fatal("original standalone render case accounting", err)
	}
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicit original NLS resource; no ordinal marker fallback")
	}
	culture, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			replayBookReplyRender(t, c, func(a, b legacy.Text) (int, error) { return culture.IndexOf(a, b) })
		})
	}
}
