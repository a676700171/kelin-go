package render

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type toGroupInfoRenderRow struct {
	ID, Rank int64
	Name     legacy.Text
}

type toGroupInfoRenderCase struct {
	Name, Exception   string
	Input             map[string]legacy.Text
	SmallRows         []*toGroupInfoRenderRow `json:"small_rows"`
	UserNull          bool                    `json:"user_null"`
	UserID            legacy.Text             `json:"user_id"`
	UserSite          int64                   `json:"user_site"`
	UserNumber        int64                   `json:"user_number"`
	UserTicks         int64                   `json:"user_ticks"`
	Manager, Ended    bool
	Web, Output       legacy.Text
	WMLNull           bool   `json:"wml_null"`
	FailureStage      string `json:"failure_stage"`
	FailureOccurrence int    `json:"failure_occurrence"`
	Events            []bookLockRenderEvent
}

func toGroupInfoRenderFixture(t *testing.T, v toGroupInfoRenderCase) (*bookLockRenderFixture, *auth.WAPToGroupInfoState, WAPToGroupInfoRenderSteps) {
	t.Helper()
	x := legacy.TextFromString
	f := newBookLockRenderFixture("", "", "", "")
	f.output, f.events = x("response-prefix:"), nil
	base := f.s.WAPLoadBodyState
	base.Ver, base.HTTPStart, base.SiteID, base.ClassID = v.Input["ver"], v.Input["http_start"], v.Input["siteid"], v.Input["classid"]
	base.SID, base.Lang, base.MyUA, base.R = v.Input["sid"], v.Input["lang"], v.Input["myua"], v.Input["r"]
	base.User = &struct{}{}
	if v.UserNull {
		base.User = nil
	}
	if v.WMLNull {
		base.WML = nil
	}
	s := &auth.WAPToGroupInfoState{WAPLoadBodyState: base, BackURL: v.Input["backurl"], ERROR: v.Input["ERROR"], INFO: v.Input["INFO"]}
	if v.SmallRows != nil {
		s.SmallTypes = &auth.WAPSmallTypeList{Rows: []*auth.WAPSmallTypeModel{}}
		for _, row := range v.SmallRows {
			var model *auth.WAPSmallTypeModel
			if row != nil {
				model = &auth.WAPSmallTypeModel{ID: row.ID, Rank: row.Rank, SubclassName: row.Name}
			}
			s.SmallTypes.Rows = append(s.SmallTypes.Rows, model)
		}
	}
	counts := map[string]int{}
	record := func(stage string, values ...legacy.Text) error {
		f.events = append(f.events, bookLockRenderEvent{stage, append([]legacy.Text{}, values...)})
		counts[stage]++
		if stage == v.FailureStage && counts[stage] == v.FailureOccurrence {
			return &WAPPersonalRenderError{"System.InvalidOperationException"}
		}
		return nil
	}
	num := func(value int64) legacy.Text { return x(strconv.FormatInt(value, 10)) }
	wml := func(value *auth.WAPWMLContext) legacy.Text {
		if value == nil {
			return nil
		}
		return x("wml")
	}
	null := func() error { return &WAPPersonalRenderError{"System.NullReferenceException"} }
	p := WAPToGroupInfoRenderSteps{WAPMobileAdminRenderSteps: WAPMobileAdminRenderSteps{WAPBookLockRenderSteps: WAPBookLockRenderSteps{
		GetLang: func(value legacy.Text) (legacy.Text, error) {
			return bookReplyRenderConcat(x("L["), value, x("]")), record("lang", value)
		},
		Top: func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			return bookReplyRenderConcat(x("TOP["), value, x("]")), record("top", value, wml(w))
		},
		Down: func(w *auth.WAPWMLContext) (legacy.Text, error) { return x("DOWN"), record("down", wml(w)) },
		WEB:  func(value legacy.Text) (legacy.Text, error) { return v.Web, record("web", value) },
		Convert: func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			return bookReplyRenderConcat(x("C["), value, x("]")), record("convert", value, wml(w))
		},
		Response: func() (func(legacy.Text) error, error) {
			if err := record("response"); err != nil {
				return nil, err
			}
			return func(value legacy.Text) error {
				if err := record("write", value); err != nil {
					return err
				}
				f.output = append(f.output, value...)
				return nil
			}, nil
		},
		Clear: func() error {
			if err := record("clear"); err != nil {
				return err
			}
			f.output = legacy.Text{}
			return nil
		},
		End: func() error { return record("end") },
	}, VS: func(w *auth.WAPWMLContext) (legacy.Text, error) { return x("VS"), record("vs", wml(w)) }},
		Manager: func(allow, admin legacy.Text) (bool, error) { return v.Manager, record("manager", allow, admin) },
		UserText: func(model any, name string) (legacy.Text, error) {
			if model == nil {
				return nil, null()
			}
			if name != "idname" {
				t.Fatal("unbounded toGroupInfo user text", name)
			}
			return v.UserID, record("user-text", x(name), v.UserID)
		},
		UserNumber: func(model any, name string) (int64, error) {
			if model == nil {
				return 0, null()
			}
			value := v.UserSite
			if name == "userid" {
				value = v.UserNumber
			} else if name != "siteid" {
				t.Fatal("unbounded toGroupInfo user number", name)
			}
			return value, record("user-number", x(name), num(value))
		},
		UserDate: func(model any, name string) (legacy.CLRDateTimeValue, error) {
			if model == nil {
				return legacy.CLRDateTimeValue{}, null()
			}
			return legacy.CLRDateTimeValue{Ticks: v.UserTicks}, record("user-date", x(name), num(v.UserTicks))
		},
		MyID: func(id, lang legacy.Text) (legacy.Text, error) {
			return bookReplyRenderConcat(x("ID["), id, x("|"), lang, x("]")), record("my-id", id, lang)
		},
		IDEndTime: func(site, user int64, end legacy.CLRDateTimeValue, lang legacy.Text) (legacy.Text, error) {
			return bookReplyRenderConcat(x("END["), num(site), x("|"), num(user), x("|"), num(end.Ticks), x("|"), lang, x("]")), record("id-end", num(site), num(user), num(end.Ticks), lang)
		},
		ShowImg: func(value legacy.Text) (legacy.Text, error) {
			return bookReplyRenderConcat(x("IMG["), value, x("]")), record("show-img", value)
		},
		URLEncode: func(value legacy.Text) (legacy.Text, error) {
			if err := record("url-encode", value); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			return x(legacy.URLEncode(value)), nil
		},
		SmallCount: func(list *auth.WAPSmallTypeList) (int, error) {
			if list == nil {
				return 0, null()
			}
			return len(list.Rows), record("small-count", num(int64(len(list.Rows))))
		},
		SmallItem: func(list *auth.WAPSmallTypeList, i int) (*auth.WAPSmallTypeModel, error) {
			if err := record("small-item", num(int64(i))); err != nil {
				return nil, err
			}
			return list.Rows[i], nil
		},
		SmallText: func(model *auth.WAPSmallTypeModel, name string) (legacy.Text, error) {
			if model == nil {
				return nil, null()
			}
			return model.SubclassName, record("small-text", x(name), model.SubclassName)
		},
		SmallNumber: func(model *auth.WAPSmallTypeModel, name string) (int64, error) {
			if model == nil {
				return 0, null()
			}
			value := model.ID
			if name == "rank" {
				value = model.Rank
			}
			return value, record("small-number", x(name), num(value))
		},
	}
	return f, s, p
}

func TestWAPToGroupInfoRenderOriginalWholeTemplate(t *testing.T) {
	archive, err := os.ReadFile("testdata/csharp_wap_to_group_info_render.json.gz")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(archive)) != "17EDCD1D9B4DB71AC5CA138ED22E000CA8FE434AFFC8EF4D30806A02478B684C" {
		t.Fatal("new toGroupInfo archive differs", err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(reader)
	closeErr := reader.Close()
	if err != nil || closeErr != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "D85F846CA9AB47835DDEACD3AB3EC3EF2529A06502597F80A329458564771387" {
		t.Fatal("new unchanged-inline receipt differs", err, closeErr)
	}
	var data struct {
		Manifest struct {
			Version, Cases int
			Page, Encoding string
			Template       string `json:"template_sha256"`
			Audit          struct {
				Original   bool `json:"original_fragments_unchanged"`
				Contiguous bool `json:"whole_contiguous_inline"`
				Unknown    int  `json:"unknown_calls"`
				Handlers   int
				Before     legacy.Text `json:"before_utf16"`
				After      legacy.Text `json:"after_utf16"`
			}
		}
		Cases []toGroupInfoRenderCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Page != "to-group-info" || m.Encoding != "UTF-8 BOM" || m.Cases != 162 || len(data.Cases) != 162 || m.Template != "EA0F253D2F16EDC6605FD7DBAD26C519103EBF64DA952FE828F845E979673D10" || !m.Audit.Original || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("new entire template/literal accounting differs")
	}
	seen := map[string]bool{}
	for _, v := range data.Cases {
		if seen[v.Name] {
			t.Fatal("duplicate new-page profile", v.Name)
		}
		seen[v.Name] = true
		t.Run(v.Name, func(t *testing.T) {
			f, s, p := toGroupInfoRenderFixture(t, v)
			ended, err := RenderWAPToGroupInfo(s, p)
			kind := ""
			if err != nil {
				var typed *WAPPersonalRenderError
				if !errors.As(err, &typed) {
					t.Fatal("unexpected non-standalone error", err)
				}
				kind = typed.Kind
			}
			if kind != v.Exception || ended != v.Ended || !slices.Equal(f.output, v.Output) || !reflect.DeepEqual(f.events, v.Events) {
				t.Fatalf("whole new-page UTF16/output/helper/getter prefix differs: ended=%v/%v error=%q/%q output=%q/%q events=%v/%v", ended, v.Ended, kind, v.Exception, f.output.String(), v.Output.String(), f.events, v.Events)
			}
		})
	}
}

func toGroupInfoRenderNormal(ver string) toGroupInfoRenderCase {
	x := legacy.TextFromString
	return toGroupInfoRenderCase{Input: map[string]legacy.Text{"ver": x(ver), "http_start": x("/root/"), "siteid": x("1000"), "classid": x("0"), "sid": x("SID"), "lang": x("0"), "backurl": x("bbs/source.aspx?a= +&b=x"), "ERROR": x("UNWRITTEN-HTML-ERROR"), "INFO": x("UNWRITTEN-INFO")}, UserID: x("17"), UserSite: 1000, UserNumber: 7, UserTicks: 638448068400000000, Manager: true, Web: legacy.Text{}}
}

func TestWAPToGroupInfoRenderManagerErrorNullAndDefaultID(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		for _, empty := range []bool{false, true} {
			v := toGroupInfoRenderNormal(ver)
			if empty {
				v.SmallRows = []*toGroupInfoRenderRow{}
			}
			f, s, p := toGroupInfoRenderFixture(t, v)
			ended, err := RenderWAPToGroupInfo(s, p)
			output := f.output.String()
			if err != nil || ended || strings.Contains(output, "UNWRITTEN-HTML-ERROR") != (ver == "1") || strings.Contains(output, "UNWRITTEN-INFO") || strings.Contains(output, "\u6ca1\u6709\u5efa\u5206\u7c7b") == empty {
				t.Fatal("ERROR/INFO/null-empty branch differs", ver, empty, err, output)
			}
			defaultID := "<b>0</b>_\u666e\u901a\u4f1a\u5458__\uffe50.00(\u9ed8\u8ba4)"
			if ver != "1" {
				defaultID = "<b>0</b>.\u666e\u901a\u4f1a\u5458_\uffe50.00(\u9ed8\u8ba4)"
			}
			if !strings.Contains(output, defaultID) {
				t.Fatal("literal default id0 was normalized", output)
			}
			manager, user := -1, -1
			for i, e := range f.events {
				if e.Stage == "manager" {
					manager = i
					if !reflect.DeepEqual(e.Values, []legacy.Text{legacy.TextFromString("|00|01"), legacy.Text{}}) {
						t.Fatal("manager original raw arguments differ", e)
					}
				}
				if e.Stage == "user-text" {
					user = i
				}
			}
			if manager < 0 || user < 0 || (manager < user) != (ver == "1") {
				t.Fatal("manager admission moved across original user getter", f.events)
			}
		}
	}
}

func TestWAPToGroupInfoRenderWEBEndAndThreeURLEncodes(t *testing.T) {
	for _, web := range []legacy.Text{legacy.Text{}, legacy.TextFromString("[view]/[view]"), legacy.TextFromString("no-slot"), nil} {
		v := toGroupInfoRenderNormal("2")
		v.Web = web
		f, s, p := toGroupInfoRenderFixture(t, v)
		ended, err := RenderWAPToGroupInfo(s, p)
		counts := map[string]int{}
		for _, e := range f.events {
			counts[e.Stage]++
		}
		wantEnd := web == nil || len(web) != 0
		if err != nil || ended != wantEnd || counts["url-encode"] != 3 || counts["web"] != 1 || (counts["vs"] == 0) != wantEnd || (counts["down"] == 0) != wantEnd || strings.HasSuffix(f.output.String(), "\r\n\r\n\r\n") == wantEnd {
			t.Fatal("three original URLs/WEB/VS/down/outside literal differs", web, ended, err, counts, f.output.String())
		}
		if !wantEnd && !strings.Contains(f.output.String(), "backurl=bbs%2fsource.aspx%3fa%3d+%2b%26b%3dx") {
			t.Fatal("three links lost framework encoding", f.output.String())
		}
	}
}

func TestWAPToGroupInfoRenderRepeatedItemsAndFailurePrefix(t *testing.T) {
	v := toGroupInfoRenderNormal("1")
	v.SmallRows = []*toGroupInfoRenderRow{{ID: 17, Rank: -7, Name: legacy.TextFromString("raw.gif")}}
	f, s, p := toGroupInfoRenderFixture(t, v)
	reads := 0
	p.SmallItem = func(_ *auth.WAPSmallTypeList, _ int) (*auth.WAPSmallTypeModel, error) {
		reads++
		return &auth.WAPSmallTypeModel{ID: int64(reads), Rank: int64(reads), SubclassName: legacy.TextFromString("live" + strconv.Itoa(reads))}, nil
	}
	if ended, err := RenderWAPToGroupInfo(s, p); err != nil || ended || reads != 5 || !strings.Contains(f.output.String(), "<b>1</b>.IMG[live2]") || !strings.Contains(f.output.String(), "\uffe53.00") || !strings.Contains(f.output.String(), "toid=4") || !strings.Contains(f.output.String(), "toid=5") {
		t.Fatal("single row indexer/getter was snapshotted", reads, err, f.output.String())
	}
	v.FailureStage, v.FailureOccurrence = "small-item", 2
	f, s, p = toGroupInfoRenderFixture(t, v)
	if ended, err := RenderWAPToGroupInfo(s, p); ended || err == nil || strings.Contains(f.output.String(), "<b>17</b>") || strings.Contains(f.output.String(), "DOWN") || !strings.Contains(f.output.String(), "TOP[") {
		t.Fatal("partial row appended before original single Append", err, f.output.String())
	}
	if _, err := RenderWAPToGroupInfo(nil, p); err == nil {
		t.Fatal("null state silently accepted")
	}
}
