package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func (f profileDispatchFlow) ServeWAPModifySMS(c *gin.Context) error { return f.serve(c) }

func smsSettingsHTTPState(t *testing.T) *auth.WAPModifySMSState {
	t.Helper()
	s, err := auth.NewWAPModifySMSState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-sms"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.User = auth.NewWAPUserModel()
	s.UserID, s.SiteID, s.ClassID, s.SID, s.HTTPStart = legacy.TextFromString("1000"), legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("same-sid"), legacy.TextFromString("http://wap.site.test/")
	s.Lang = legacy.TextFromString("0")
	return s
}

func TestWAPModifySMSHTTPRouterRawMethodsAndCase(t *testing.T) {
	old := gin.Mode()
	gin.SetMode(gin.TestMode)
	defer gin.SetMode(old)
	for _, path := range []string{"/bbs/modifysms.aspx", "/bbs/ModifySMS.aspx", "/BBS/MoDiFySMS.AsPx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?action=edit&sid=raw%2Bsid", strings.NewReader("remark=raw%2Bvalue&isclose=-2"))
			calls := 0
			flow := profileDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, _ := io.ReadAll(c.Request.Body)
				if c.Request != r || c.Request.URL.Path != path || c.Request.URL.RawQuery != "action=edit&sid=raw%2Bsid" || string(body) != "remark=raw%2Bvalue&isclose=-2" {
					t.Fatal("router rewrote raw request")
				}
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("sms-prefix")
				return errors.New("after prefix")
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "sms-prefix" {
				t.Fatal(calls, w.Code, w.Body.String())
			}
		}
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
			w := httptest.NewRecorder()
			Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
			want := 503
			if method == http.MethodPut {
				want = 404
			}
			if w.Code != want {
				t.Fatal(path, method, w.Code)
			}
		}
	}
}

func TestWAPModifySMSHTTPSharedFrameSessionAndLazyBindings(t *testing.T) {
	generated, rendered, resolves := 0, 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("eager DB")
	}}}
	s := smsSettingsHTTPState(t)
	h, w := bookAdminTransportHTTP()
	err := f.loadModifySMSHTTPWithHooks(h, s, &wapModifySMSHTTPHooks{
		Load: func(cur *auth.WAPModifySMSState, base auth.WAPHomepageSteps, p auth.WAPModifySMSPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			a, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			b, err := base.Completion.Tail.Session()
			if err != nil || a != b || cur != s || resolves != 0 {
				t.Fatal("frame/session/eager DB", err, resolves)
			}
			v := reflect.ValueOf(p)
			for i := 0; i < v.NumField(); i++ {
				if v.Field(i).IsNil() {
					t.Fatal("missing callback", v.Type().Field(i).Name)
				}
			}
			if h.options.RequestValue == nil || !p.IsPending(repository.ErrWAPSMSRegStoragePending) || !p.IsPending(auth.ErrWAPModifySMSPending) {
				t.Fatal("live request/pending binding absent")
			}
			return nil
		},
		Render: func(cur *auth.WAPModifySMSState, p render.WAPMobileAdminRenderSteps) (bool, error) {
			rendered++
			bookListLifecycleLocked(t, f.Sessions, true)
			if cur != s || p.Top == nil || p.Down == nil || p.GetLang == nil || p.Response == nil || p.VS == nil {
				t.Fatal("render frame/bindings")
			}
			write, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, write(legacy.TextFromString("sms-transport"))
		},
	})
	if err != nil || generated != 1 || rendered != 1 || resolves != 0 || w.Body.String() != "sms-transport" {
		t.Fatal(err, generated, rendered, resolves, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPModifySMSHTTPFailedLoadSkipsRenderAndUnlocks(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	h, w := bookAdminTransportHTTP()
	failure := errors.New("SMS lookup failed outside save catch")
	err := f.loadModifySMSHTTPWithHooks(h, smsSettingsHTTPState(t), &wapModifySMSHTTPHooks{
		Load: func(*auth.WAPModifySMSState, auth.WAPHomepageSteps, auth.WAPModifySMSPageSteps) error {
			_, _ = h.context.Writer.WriteString("kept-prefix")
			return failure
		},
		Render: func(*auth.WAPModifySMSState, render.WAPMobileAdminRenderSteps) (bool, error) {
			t.Fatal("render after failed load")
			return false, nil
		},
	})
	if !errors.Is(err, failure) || w.Body.String() != "kept-prefix" {
		t.Fatal(err, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPModifySMSHTTPOriginalGuestGateBeforeActionOrStorage(t *testing.T) {
	resolves, requests := 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("guest storage")
	}}}
	s := smsSettingsHTTPState(t)
	s.UserID = legacy.TextFromString("0")
	if err := s.User.(*auth.WAPUserModel).Set("managerlvl", legacy.TextFromString("04")); err != nil {
		t.Fatal(err)
	}
	h, w := bookAdminTransportHTTP()
	h.context.Request.URL.Path = "/bbs/ModifySMS.aspx"
	err := f.loadModifySMSHTTPWithHooks(h, s, &wapModifySMSHTTPHooks{
		Load: func(cur *auth.WAPModifySMSState, _ auth.WAPHomepageSteps, p auth.WAPModifySMSPageSteps) error {
			p.RequestValue = func(legacy.Text) (legacy.Text, error) {
				requests++
				return nil, errors.New("guest must not read action")
			}
			return auth.LoadWAPModifySMSPage(cur, p)
		},
		Render: func(*auth.WAPModifySMSState, render.WAPMobileAdminRenderSteps) (bool, error) {
			t.Fatal("guest reached settings form")
			return false, nil
		},
	})
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=admin%2fbasesitemodifywml.aspx%3fsiteid%3d1000&sid=same-sid"
	if err != nil || resolves != 0 || requests != 0 || w.Code != 302 || w.Header().Get("Location") != want || !h.ended || s.INFO.String() != "" || s.ERROR.String() != "" {
		t.Fatal(err, resolves, requests, w.Code, w.Header(), s.INFO, s.ERROR)
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPModifySMSHTTPOriginalManagerAndPasswordBoundaries(t *testing.T) {
	for _, level := range []string{"00", "01", "04"} {
		t.Run(level, func(t *testing.T) {
			s := smsSettingsHTTPState(t)
			if err := s.User.(*auth.WAPUserModel).Set("managerlvl", legacy.TextFromString(level)); err != nil {
				t.Fatal(err)
			}
			h, _ := bookAdminTransportHTTP()
			f := LegacyFlow{Culture: bookReNLSHTTP(t), WAPSettings: bookReplySettings(t)}
			stop := errors.New("controlled original admission boundary")
			visits, tips := 0, 0
			base := auth.WAPHomepageSteps{}
			base.Page.Visit = func(action legacy.Text) error {
				visits++
				if action.String() != "\u8fdb\u5165\u540e\u53f0\u7ba1\u7406!" {
					t.Fatal(action)
				}
				return stop
			}
			base.Body.ShowTip = func(message, back legacy.Text) error {
				tips++
				if message.String() != "\u60a8\u6ca1\u6709\u6743\u9650\uff01" || back.String() != "admin/basesitemodifywml.aspx?siteid=1000" {
					t.Fatal(message, back)
				}
				return stop
			}
			p := f.bindModifySMSPage(context.Background(), s, h, base, auth.WAPModifySMSPageSteps{
				RequestValue: func(legacy.Text) (legacy.Text, error) {
					t.Fatal("action read before admission/password")
					return nil, nil
				},
				NewBLL: func(legacy.Text) (any, error) { t.Fatal("SMS constructed before admission/password"); return nil, nil },
			})
			if err := auth.LoadWAPModifySMSPage(s, p); err != stop {
				t.Fatal(err)
			}
			if level == "04" {
				if visits != 0 || tips != 1 {
					t.Fatal(visits, tips)
				}
			} else if visits != 1 || tips != 0 {
				t.Fatal("manager skipped original password operation", visits, tips)
			}
		})
	}
}

func TestWAPModifySMSHTTPPreservesCallbacksAndNativePending(t *testing.T) {
	s := smsSettingsHTTPState(t)
	h, _ := bookAdminTransportHTTP()
	var p auth.WAPModifySMSPageSteps
	v := reflect.ValueOf(&p).Elem()
	calls := make([]int, v.NumField())
	for i := 0; i < v.NumField(); i++ {
		i := i
		typ := v.Field(i).Type()
		v.Field(i).Set(reflect.MakeFunc(typ, func([]reflect.Value) []reflect.Value {
			calls[i]++
			out := make([]reflect.Value, typ.NumOut())
			for j := range out {
				out[j] = reflect.Zero(typ.Out(j))
			}
			return out
		}))
	}
	bound := (LegacyFlow{}).bindModifySMSPage(context.Background(), s, h, auth.WAPHomepageSteps{}, p)
	b := reflect.ValueOf(bound)
	for i := 0; i < b.NumField(); i++ {
		typ := b.Field(i).Type()
		args := make([]reflect.Value, typ.NumIn())
		for j := range args {
			args[j] = reflect.Zero(typ.In(j))
		}
		b.Field(i).Call(args)
		if calls[i] != 1 {
			t.Fatal("callback replaced", b.Type().Field(i).Name, calls[i])
		}
	}
	bound = (LegacyFlow{}).bindModifySMSPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPModifySMSPageSteps{})
	inner := errors.New("uncaptured native SQL exception")
	if text, err := bound.ExceptionText(inner); text != nil || !errors.Is(err, auth.ErrWAPModifySMSPending) || !errors.Is(err, inner) || !bound.IsPending(err) {
		t.Fatal("fabricated native error output", text, err)
	}
	for _, raw := range []legacy.Text{nil, {}, legacy.TextFromString(" +0012 "), legacy.TextFromString("1.0"), {0xd800}} {
		m, err := bound.NewModel()
		if err != nil || m == nil {
			t.Fatal(m, err)
		}
		if err := bound.SetModel(m, "remark", raw); err != nil {
			t.Fatal(err)
		}
		text, err := bound.ModelText(m, "remark")
		if err != nil || !reflect.DeepEqual(text, raw) {
			t.Fatal("HTTP normalized raw UTF16 model", text, raw, err)
		}
	}
}

func TestWAPModifySMSHTTPSavedReadAndBlockedWrites(t *testing.T) {
	const query = "SELECT `id`,`siteid`,`myorder`,`myorderid`,`checkCode`,`isClose`,`remark`,`firstName`,`HangBiaoShi` FROM `wap_sms_reg` WHERE `siteid`=? LIMIT 1"
	columns := []string{"id", "siteid", "myorder", "myorderid", "checkCode", "isClose", "remark", "firstName", "HangBiaoShi"}
	for _, scenario := range []string{"display", "add", "update"} {
		t.Run(scenario, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := db.Close(); err != nil {
					t.Error(err)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Error(err)
				}
			})
			resolves := 0
			f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				if instance.String() != "saved-sms" {
					t.Fatal(instance)
				}
				return &repository.WAPBLLConnection{CommandDB: db}, nil
			}}}
			s := smsSettingsHTTPState(t)
			h, _ := bookAdminTransportHTTP()
			p := f.bindModifySMSPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPModifySMSPageSteps{
				IsCheckUserManager: func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return nil },
				RequestValue: func(name legacy.Text) (legacy.Text, error) {
					switch name.String() {
					case "action":
						if scenario != "display" {
							return legacy.TextFromString("edit"), nil
						}
						return legacy.TextFromString("other"), nil
					case "isclose":
						return legacy.TextFromString("-2"), nil
					case "remark":
						return legacy.TextFromString(" raw<>\U0001f600 "), nil
					case "myorder":
						return legacy.TextFromString("new-order"), nil
					case "myorderid":
						return legacy.TextFromString("42"), nil
					case "checkcode":
						return legacy.TextFromString("new-code"), nil
					case "firstname":
						return legacy.TextFromString("long-name"), nil
					}
					t.Fatal(name)
					return nil, nil
				},
			})
			rows := sqlmock.NewRows(columns)
			if scenario != "add" {
				rows.AddRow(11, 1000, "keep-order", 23, "keep-code", 4, "keep-remark", "keep-name", 9)
			}
			mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(1000)).WillReturnRows(rows)
			mock.ExpectClose()
			err = auth.LoadWAPModifySMSPage(s, p)
			if scenario == "display" {
				if err != nil || s.IsClose.String() != "4" || s.Remark.String() != "keep-remark" || s.MyOrder.String() != "keep-order" || s.MyOrderID.String() != "23" || s.CheckCode.String() != "keep-code" || s.FirstName.String() != "keep-name" {
					t.Fatal(s.IsClose, s.Remark, err)
				}
			} else if !errors.Is(err, repository.ErrWAPSMSRegStoragePending) || s.INFO.String() != "" || s.ERROR.String() != "" || s.IsClose.String() != "-2" || s.Remark.String() != " raw<>\U0001f600 " {
				t.Fatal("unaccepted write became success or lost submitted values", s.INFO, s.ERROR, s.IsClose, s.Remark, err)
			}
			if resolves != 1 || f.WAPBLL.LastSMSRegInstance().String() != "saved-sms" || smsSettingsNormalFlowVerified {
				t.Fatal("saved owner or rollout changed", resolves)
			}
		})
	}
}

func TestWAPModifySMSHTTPConstructorAndReceiverFailures(t *testing.T) {
	f := WAPHomepageRuntime{}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	if err := f.ServeWAPModifySMS(c); !errors.Is(err, auth.ErrWAPModifySMSPending) || w.Body.Len() != 0 {
		t.Fatal(err, w.Body.String())
	}
	for _, s := range []*auth.WAPModifySMSState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if err := (LegacyFlow{}).loadModifySMSHTTPWithHooks(nil, s, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	for _, owner := range []any{nil, struct{}{}} {
		_, err := smsSettingsHTTPBLL(owner)
		want := repository.ErrWAPSMSRegStoragePending
		if owner == nil {
			want = legacy.ErrCLRNullString
		}
		if !errors.Is(err, want) {
			t.Fatal(owner, err)
		}
	}
}

func TestWAPModifySMSHTTPSharedWriterOriginalWMLAndHTML(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		t.Run(ver, func(t *testing.T) {
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil)}
			s := smsSettingsHTTPState(t)
			s.Ver, s.R = legacy.TextFromString(ver), legacy.TextFromString("7")
			s.IsClose, s.Remark = legacy.TextFromString("-2"), legacy.TextFromString("raw\"<b>value</b>")
			s.ToMyLink = legacy.TextFromString("http://raw.site:8443/")
			h, w := bookAdminTransportHTTP()
			err := f.loadModifySMSHTTPWithHooks(h, s, &wapModifySMSHTTPHooks{
				Load: func(cur *auth.WAPModifySMSState, _ auth.WAPHomepageSteps, _ auth.WAPModifySMSPageSteps) error {
					bookListLifecycleLocked(t, f.Sessions, true)
					if cur != s {
						t.Fatal("copied frame")
					}
					return nil
				},
				Render: func(cur *auth.WAPModifySMSState, p render.WAPMobileAdminRenderSteps) (bool, error) {
					// Only outer chrome is controlled; use the original inline renderer
					// and the actual shared HTTP Response binding for every form write.
					p.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
						return legacy.TextFromString("top-prefix"), nil
					}
					p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { return legacy.TextFromString("down-suffix"), nil }
					p.VS = func(*auth.WAPWMLContext) (legacy.Text, error) { return legacy.Text{}, nil }
					return render.RenderWAPModifySMS(cur, p)
				},
			})
			body := w.Body.String()
			if err != nil || w.Code != 200 || !strings.HasPrefix(body, "top-prefix") || !strings.HasSuffix(body, "down-suffix") || !strings.Contains(body, "bbs/ModifySMS.aspx") || !strings.Contains(body, "raw\"<b>value</b>") {
				t.Fatal(err, w.Code, body)
			}
			if ver == "1" {
				if !strings.Contains(body, "<select name=\"isclose7\" value=\"-2\">") || !strings.Contains(body, "<postfield  name=\"action\"  value=\"edit\" />") {
					t.Fatal("WML original field/action changed", body)
				}
			} else if !strings.Contains(body, "<option value=\"-2\">-2</option>") || !strings.Contains(body, "<input name=\"action\"  type=\"hidden\" value=\"edit\" />") {
				t.Fatal("HTML original raw option/action changed", body)
			}
			if strings.Contains(body, "\u4fdd\u5b58\u6210\u529f") || strings.Contains(body, "\u66f4\u65b0\u6210\u529f") {
				t.Fatal("display fabricated save success", body)
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}

func TestWAPModifySMSHTTPActionSelectedGETAndPOSTWithControlledWriters(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, update := range []bool{false, true} {
			s := smsSettingsHTTPState(t)
			query, body := "action=edit&isclose=-2&remark=raw%2B%3Cb%3E", "action=ignored"
			if method == http.MethodPost {
				query, body = "action=other&isclose=2&remark=query", "action=edit&isclose=-2&remark=raw%2B%3Cb%3E"
			}
			fields := "&myorder=new-order&myorderid=42&checkcode=new-code&firstname=long-name"
			if method == http.MethodGet {
				query += fields
			} else {
				body += fields
			}
			r := httptest.NewRequest(method, "http://wap.site.test/bbs/ModifySMS.aspx?"+query, strings.NewReader(body))
			r.Host = "raw.site:8443"
			r.Header.Set("Forwarded", "proto=https;host=ignored.site")
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			// The request parser is real; admission and writes are controlled.
			// This is not authenticated HTTP or database-save acceptance.
			h, _ := homepageHTTPForTest(r, WAPHomepageHTTPOptions{RequestValue: func(values legacy.RequestValues, name legacy.Text) (legacy.Text, error) {
				return values.RawValue(name.String()), nil
			}})
			owner, original := &struct{}{}, &auth.WAPSMSRegModel{ID: 19, MyOrder: legacy.TextFromString("keep-order"), CheckCode: legacy.TextFromString("keep-code"), MyOrderID: 23, HangBiaoShi: 9}
			writes, lookups := 0, 0
			check := func(receiver any, m *auth.WAPSMSRegModel) error {
				writes++
				if receiver != owner || m.SiteID != 1000 || m.IsClose != -2 || m.Remark.String() != "raw+<b>" || m.MyOrder.String() != "new-order" || m.MyOrderID != 42 || m.CheckCode.String() != "new-code" || m.FirstName.String() != "long-name" {
					t.Fatal("raw fields/action changed", method, receiver, m)
				}
				if update {
					if m != original || m.ID != 19 || m.HangBiaoShi != 9 {
						t.Fatal("replaced existing model/unchanged fields", m)
					}
				} else if m == original || m.ID != 0 || m.HangBiaoShi != 0 {
					t.Fatal("new model defaults changed", m)
				}
				return nil
			}
			p := (LegacyFlow{}).bindModifySMSPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPModifySMSPageSteps{
				IsCheckUserManager: func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return nil },
				NewBLL: func(instance legacy.Text) (any, error) {
					if instance.String() != "saved-sms" {
						t.Fatal(instance)
					}
					return owner, nil
				},
				GetModel: func(receiver any, site legacy.Text) (*auth.WAPSMSRegModel, error) {
					lookups++
					if receiver != owner || site.String() != "1000" {
						t.Fatal(receiver, site)
					}
					if update {
						return original, nil
					}
					return nil, nil
				},
				Add: func(receiver any, m *auth.WAPSMSRegModel) (int32, error) {
					if update {
						t.Fatal("Update became Add")
					}
					return 17, check(receiver, m)
				},
				Update: func(receiver any, m *auth.WAPSMSRegModel) error {
					if !update {
						t.Fatal("Add became Update")
					}
					return check(receiver, m)
				},
			})
			if err := auth.LoadWAPModifySMSPage(s, p); err != nil || writes != 1 || lookups != 1 || s.ToMyLink.String() != "http://raw.site:8443/" {
				t.Fatal(method, update, err, writes, lookups)
			}
			want := "ADDOK"
			if update {
				want = "UPOK"
			}
			if s.INFO.String() != want || s.ERROR.String() != "" {
				t.Fatal(s.INFO, s.ERROR)
			}
		}
	}
}
