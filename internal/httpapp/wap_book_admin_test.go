package httpapp

import (
	"context"
	"database/sql/driver"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func bookAdminTransportState(t *testing.T) *auth.WAPBookAdminState {
	t.Helper()
	s, err := auth.NewWAPBookAdminState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-menu"), nil })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func bookAdminTransportHTTP() (*WAPHomepageHTTP, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "http://wap.site.test/bbs/Book_View_admin.aspx?siteid=1000&id=7&lpage=2", strings.NewReader("id=8&lpage=3"))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), w
}

func TestWAPBookAdminTransportConstructorAndSessionFailures(t *testing.T) {
	generated := 0
	f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	if err := f.ServeWAPBookAdmin(c); !errors.Is(err, legacy.ErrAppSettingsPending) || generated != 0 || w.Body.Len() != 0 {
		t.Fatal("constructor failure reached Request or Session", err, generated)
	}
	for _, s := range []*auth.WAPBookAdminState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if err := (LegacyFlow{}).loadBookAdminHTTP(nil, s); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("invalid menu frame entered Request/Session", err)
		}
	}
	h, result := bookAdminTransportHTTP()
	err := (LegacyFlow{}).loadBookAdminHTTPWithHooks(h, bookAdminTransportState(t), &wapBookAdminHTTPHooks{
		Load: func(*auth.WAPBookAdminState, auth.WAPHomepageSteps, auth.WAPBookAdminPageSteps) error {
			t.Fatal("missing Session was bypassed")
			return nil
		},
	})
	if !errors.Is(err, ErrSessionStoreDependencies) || h.committed || h.ended || result.Body.Len() != 0 || len(result.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("missing Session fabricated output", err, result.Header())
	}
}

func TestWAPBookAdminTransportSharedFrameSessionLockAndLazyEdges(t *testing.T) {
	generated, resolves := 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }),
		WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("unexpected menu DB construction")
		}},
	}
	var savedSession *aspnetSessionEntry
	for _, existing := range []bool{false, true} {
		s := bookAdminTransportState(t)
		frame, wml := s.WAPLoadBodyState, s.WML
		h, result := bookAdminTransportHTTP()
		if existing {
			h.context.Request.Header.Set("Cookie", ASPNETSessionCookieName+"=abcdefghijklmnopqrstuvwx")
		}
		var events []string
		err := f.loadBookAdminHTTPWithHooks(h, s, &wapBookAdminHTTPHooks{
			Load: func(current *auth.WAPBookAdminState, base auth.WAPHomepageSteps, p auth.WAPBookAdminPageSteps) error {
				events = append(events, "load")
				bookListLifecycleLocked(t, f.Sessions, true)
				if current != s || current.WAPLoadBodyState != frame || current.WML != wml || current.Book != nil || p.RequestValue == nil || p.NewBLL == nil || p.GetModel == nil || p.ShowTip == nil || p.ShowImg == nil || p.Lower == nil || resolves != 0 || h.committed {
					t.Fatal("management transport replaced frame or eagerly executed an edge")
				}
				input, err := base.Input.SID.Session()
				if err != nil {
					t.Fatal(err)
				}
				tail, err := base.Completion.Tail.Session()
				if err != nil || input != tail {
					t.Fatal("management page changed the Session owner", err)
				}
				f.Sessions.mu.Lock()
				entry := f.Sessions.entries["abcdefghijklmnopqrstuvwx"]
				f.Sessions.mu.Unlock()
				if existing && entry != savedSession {
					t.Fatal("existing menu Session was replaced")
				}
				if !existing {
					savedSession = entry
				}
				current.SiteID, current.ClassID, current.UserID, current.Lang = legacy.TextFromString("1000"), legacy.TextFromString("0"), legacy.TextFromString("0"), legacy.TextFromString("0")
				site := auth.NewWAPUserModel()
				site.Version, site.CharFilter = legacy.TextFromString(strings.Repeat("0|", 31)+"0"), legacy.TextFromString("")
				current.Site, current.User = site, auth.NewWAPUserModel()
				id, err := p.RequestValue(legacy.TextFromString("id"))
				if err != nil || id.String() != "8" {
					t.Fatal("menu RequestValue lost original Form-before-Query filtering", id, err)
				}
				return nil
			},
			Render: func(current *auth.WAPBookAdminState, p render.WAPBookAdminRenderSteps) (bool, error) {
				events = append(events, "render")
				bookListLifecycleLocked(t, f.Sessions, true)
				if current != s || p.Response == nil || p.Top == nil || p.Down == nil || p.Convert == nil || p.Clear == nil || p.End == nil || p.GetLang == nil || p.GetVS == nil || p.FormatDate == nil || p.WEB == nil || p.SmallType == nil || resolves != 0 {
					t.Fatal("management renderer bindings absent or eager")
				}
				write, err := p.Response()
				if err != nil {
					return false, err
				}
				return false, write(legacy.TextFromString("original-menu-transport"))
			},
		})
		bookListLifecycleLocked(t, f.Sessions, false)
		if err != nil || !reflect.DeepEqual(events, []string{"load", "render"}) || result.Body.String() != "original-menu-transport" || !h.ended || !h.committed || generated != 1 || resolves != 0 {
			t.Fatal("management lifecycle or output sequence changed", err, events, result.Body.String(), generated, resolves)
		}
		wantCookies := 1
		if existing {
			wantCookies = 0
		}
		if len(result.Header().Values("Set-Cookie")) != wantCookies {
			t.Fatal("management page changed ASP.NET Session cookie emission", result.Header())
		}
	}
}

func TestWAPBookAdminTransportEndAndLaterFailureKeepOriginalPrefix(t *testing.T) {
	for _, stage := range []string{"load-end", "render-end", "render-error"} {
		t.Run(stage, func(t *testing.T) {
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
			h, result := bookAdminTransportHTTP()
			marker, renders := errors.New("later menu dependency"), 0
			err := f.loadBookAdminHTTPWithHooks(h, bookAdminTransportState(t), &wapBookAdminHTTPHooks{
				Load: func(*auth.WAPBookAdminState, auth.WAPHomepageSteps, auth.WAPBookAdminPageSteps) error {
					if stage == "load-end" {
						if err := h.Write(legacy.TextFromString("tip-prefix")); err != nil {
							return err
						}
						return h.End()
					}
					return nil
				},
				Render: func(*auth.WAPBookAdminState, render.WAPBookAdminRenderSteps) (bool, error) {
					renders++
					if err := h.Write(legacy.TextFromString("tip-prefix")); err != nil {
						return false, err
					}
					if stage == "render-end" {
						return true, h.End()
					}
					if err := h.Flush(); err != nil {
						return false, err
					}
					return false, marker
				},
			})
			if stage == "render-error" && !errors.Is(err, marker) || stage != "render-error" && err != nil || stage == "load-end" && renders != 0 || stage != "load-end" && renders != 1 || result.Body.String() != "tip-prefix" {
				t.Fatal("management End/failure changed the original prefix", stage, err, renders, result.Body.String())
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}

func TestWAPBookAdminPageBindingReadsSavedIDOnlyOwner(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	wrong, unused, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer wrong.Close()
	resolves := 0
	runtime := &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		if instance.String() == "saved-menu" {
			return &repository.WAPBLLConnection{CommandDB: db, Users: repository.Users{DB: wrong}}, nil
		}
		return &repository.WAPBLLConnection{CommandDB: wrong}, nil
	}}
	f := LegacyFlow{WAPBLL: runtime, Users: repository.Users{DB: wrong}}
	p := f.bindBookAdminPage(context.Background(), nil, auth.WAPHomepageSteps{}, auth.WAPBookAdminPageSteps{})
	if resolves != 0 {
		t.Fatal("menu binder constructed a BLL eagerly")
	}
	owner, err := p.NewBLL(legacy.TextFromString("saved-menu"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.NewBLL(legacy.TextFromString("later")); err != nil {
		t.Fatal(err)
	}
	const names = "id,userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,book_good,book_top,sysid,reDate,reShow,suport,oppose,topic,islock,ischeck,isVote,whylock,sendMoney,hasMoney,isdown,smalltype,HangBiaoShi,makerid,viewtype,viewmoney,freeMoney,freeLeftMoney,freeRule"
	projection := strings.Split(names, ",")
	for i, name := range projection {
		projection[i] = "`" + name + "` AS `" + name + "`"
	}
	query := "SELECT " + strings.Join(projection, ",") + ",COUNT(*) OVER () AS `__view_model_id_count` FROM `wap_bbs` WHERE `id`=? LIMIT 1"
	columns := append(strings.Split(names, ","), "__view_model_id_count")
	mock.ExpectQuery(query).WithArgs(int64(-7)).WillReturnRows(sqlmock.NewRows(columns)).RowsWillBeClosed()
	if model, err := p.GetModel(owner, -7); model != nil || err != nil {
		t.Fatal("id-only empty menu read changed", model, err)
	}
	values := make([]driver.Value, len(columns))
	values[0], values[1], values[2], values[3], values[4], values[5], values[33] = int64(37), int64(9000), int64(91), "raw-title<&", "author", "23", int64(1)
	mock.ExpectQuery(query).WithArgs(int64(37)).WillReturnRows(sqlmock.NewRows(columns).AddRow(values...)).RowsWillBeClosed()
	model, err := p.GetModel(owner, 37)
	if err != nil || model == nil || model.ID != 37 || model.UserID != 9000 || model.BookClassID != 91 || model.BookTitle.String() != "raw-title<&" || resolves != 2 {
		t.Fatal("menu query re-resolved, filtered site/class, or changed raw post", model, err, resolves)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := unused.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
