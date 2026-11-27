package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func bookReplyNormalTransportFrame(t *testing.T) *auth.WAPBookReplyState {
	t.Helper()
	text := legacy.TextFromString
	s, err := auth.NewWAPBookReplyState(func(name legacy.Text) (legacy.Text, error) {
		if name.String() == "InstanceName" {
			return text("kelin"), nil
		}
		return text("0"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func bookReplyNormalTransportInput(action string) (*WAPHomepageHTTP, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost,
		"http://wap.site.test/bbs/book_re.aspx?siteid=1000&classid=42&id=999&action=add",
		strings.NewReader("id=101&action="+action+"&lpage=2&ot=0&reply=0&sendmsg=0&content=plain"))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), w
}

func bookReplyNormalTransportModels(s *auth.WAPBookReplyState) *auth.WAPBBSModel {
	text := legacy.TextFromString
	s.SiteID, s.ClassID, s.UserID = text("1000"), text("42"), text("0")
	s.HTTPStart, s.SID = text("http://wap.site.test/"), text("-4-0-0-0-320")
	s.NeedPasswordFlag, s.LPage = text("0"), text("2")
	parts := make([]string, 30)
	for i := range parts {
		parts[i] = "0"
	}
	s.Class = &auth.WAPClassModel{TypePath: text("BBS/INDEX.ASPX"), SmallImg: text(strings.Join(parts, "|")), Admin: text("")}
	site := auth.NewWAPUserModel()
	site.Version, site.CharFilter = text(strings.Repeat("0|", 31)+"0"), text("")
	s.Site, s.User = site, auth.NewWAPUserModel()
	book := auth.NewWAPBBSModel()
	book.ID, book.BookClassID, book.BookRe = 101, 42, 1
	s.Book = book
	return book
}

// The prepared receiver stops in unchanged RequireWAPLogin before storage.
// This is transport composition, not positive member/INSERT acceptance.
func TestWAPBookReplyNormalHTTPGuestUsesBoundAddAndSameSession(t *testing.T) {
	generated, resolves, cacheReads, renders := 0, 0, 0, 0
	flow := LegacyFlow{
		WAPSettings: bookReplySettings(t),
		Sessions:    bookListLifecycleSession(t, func() { generated++ }),
		WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			t.Fatal("guest redirect reached a BBS connection")
			return nil, errors.New("unexpected BBS resolve")
		}},
		Now: func() time.Time { t.Fatal("guest redirect reached business clock"); return time.Time{} },
	}
	flow.WAPCache = &auth.WAPCacheRuntime{
		Config:     func(name legacy.Text) (legacy.Text, error) { cacheReads++; return flow.WAPSettings.GetAppString(name) },
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil },
		Clock:      func() (time.Time, error) { return time.Unix(1000, 0), nil },
	}
	s := bookReplyNormalTransportFrame(t)
	frame, html := s.WAPLoadBodyState, s.HTML
	h, output := bookReplyNormalTransportInput("add")
	var addResult error
	err := flow.loadBookReplyHTTPWithHooks(h, s, &wapBookReplyHTTPHooks{
		Load: func(current *auth.WAPBookReplyState, base auth.WAPHomepageSteps, page auth.WAPBookReplyPageSteps) error {
			bookListLifecycleLocked(t, flow.Sessions, true)
			if current != s || current.WAPLoadBodyState != frame || current.HTML != html || page.Add == nil {
				t.Fatal("normal HTTP did not bind Add to the original frame")
			}
			if generated != 1 || resolves != 0 || cacheReads != 0 || h.committed || h.ended || current.Book != nil || current.BBSBLL != nil || current.BLL != nil {
				t.Fatal("HTTP binding executed a business dependency or replaced the session")
			}
			input, err := base.Input.SID.Session()
			if err != nil || input == nil {
				t.Fatal("real SID session missing", err)
			}
			tail, err := base.Completion.Tail.Session()
			if err != nil || tail != input {
				t.Fatal("HTTP Add composition split the session owner", err)
			}
			if err := input.Set(legacy.TextFromString("transport-marker"), legacy.TextFromString("preserve")); err != nil {
				t.Fatal(err)
			}
			book := bookReplyNormalTransportModels(current)
			current.ID, current.Action = legacy.TextFromString("101"), legacy.TextFromString("add")
			addResult = page.Add(current)
			if !errors.Is(addResult, ErrWAPHomepageResponseEnded) || current.Book != book || current.WAPLoadBodyState != frame || current.HTML != html {
				t.Fatal("bound Add did not terminate at original guest login", addResult)
			}
			bookListLifecycleLocked(t, flow.Sessions, true)
			if item, err := tail.Get(legacy.TextFromString("content")); err != nil || item != nil {
				t.Fatal("guest login proceeded into Session.content mutation", item, err)
			}
			marker, err := tail.Get(legacy.TextFromString("transport-marker"))
			if err != nil || marker == nil {
				t.Fatal("same-session marker lost", err)
			}
			value, err := marker.ToString()
			if err != nil || value.String() != "preserve" {
				t.Fatal("same-session marker changed", value, err)
			}
			return addResult
		},
		Render: func(*auth.WAPBookReplyState, render.WAPBookReplyRenderSteps) (bool, error) {
			renders++
			t.Fatal("terminal guest redirect reached reply rendering")
			return false, nil
		},
	})
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=bbs%2fbook_re.aspx%3fsiteid%3d1000%26classid%3d42%26id%3d101%26lpage%3d2&sid=-4-0-0-0-320"
	if err != nil || output.Code != http.StatusFound || output.Header().Get("Location") != want || !h.ended || renders != 0 || resolves != 0 || generated != 1 {
		t.Fatal("original login redirect/HTTP termination differs", err, output.Code, output.Header(), renders, resolves, generated)
	}
	if len(output.Header().Values("Set-Cookie")) != 1 || !strings.Contains(output.Body.String(), strings.ReplaceAll(want, "&", "&amp;")) || s.INFO.String() != "" || s.ERROR.String() != "" {
		t.Fatal("guest redirect lost session cookie/body or entered Add error/tail", output.Header(), output.Body.String(), s.INFO, s.ERROR)
	}
	bookListLifecycleLocked(t, flow.Sessions, false)
}

// Only storage and continuation endpoints are controlled in these siblings;
// the actual Page_Load still owns request precedence and action dispatch.
func TestWAPBookReplyNormalHTTPPageLoadDispatchSiblings(t *testing.T) {
	for _, action := range []string{"add", "class"} {
		t.Run(action, func(t *testing.T) {
			flow := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
			flow.WAPCache = &auth.WAPCacheRuntime{Config: flow.WAPSettings.GetAppString,
				Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil },
				Clock:      func() (time.Time, error) { return time.Unix(1000, 0), nil }}
			s := bookReplyNormalTransportFrame(t)
			frame := s.WAPLoadBodyState
			h, output := bookReplyNormalTransportInput(action)
			var stages []string
			owner := &struct{ label string }{"controlled-page-load-bbs"}
			var book *auth.WAPBBSModel
			err := flow.loadBookReplyHTTPWithHooks(h, s, &wapBookReplyHTTPHooks{
				Load: func(current *auth.WAPBookReplyState, _ auth.WAPHomepageSteps, page auth.WAPBookReplyPageSteps) error {
					bookListLifecycleLocked(t, flow.Sessions, true)
					if current != s || current.WAPLoadBodyState != frame || page.Add == nil {
						t.Fatal("normal HTTP Add binding or shared frame missing")
					}
					book = bookReplyNormalTransportModels(current)
					current.Book = nil
					page.NewBBSBLL = func(instance legacy.Text) (any, error) {
						stages = append(stages, "bbs")
						if instance.String() != "kelin" {
							t.Fatal("Page_Load changed saved constructor instance", instance)
						}
						return owner, nil
					}
					page.GetModel = func(saved any, id int64) (*auth.WAPBBSModel, error) {
						stages = append(stages, "get-model")
						if saved != owner || current.BBSBLL != owner || id != 101 {
							t.Fatal("Page_Load lost saved owner or Form-before-Query ID", saved, id)
						}
						return book, nil
					}
					continuation := func(stage string) func(*auth.WAPBookReplyState) error {
						return func(got *auth.WAPBookReplyState) error {
							stages = append(stages, stage)
							bookListLifecycleLocked(t, flow.Sessions, true)
							if got != current || got.WAPLoadBodyState != frame || got.Book != book || got.BBSBLL != owner || got.Action.String() != action || got.NeedPasswordFlag.String() != "0" || got.Reply.String() != "0" || got.SendMsg.String() != "0" {
								t.Fatal("Page_Load changed original fields before dispatch")
							}
							return nil
						}
					}
					page.Add, page.ShowClass = continuation("add"), continuation("showclass")
					return auth.LoadWAPBookReplyPage(current, page)
				},
				Render: func(got *auth.WAPBookReplyState, _ render.WAPBookReplyRenderSteps) (bool, error) {
					stages = append(stages, "render")
					bookListLifecycleLocked(t, flow.Sessions, true)
					if got != s || got.WAPLoadBodyState != frame || got.Book != book {
						t.Fatal("render did not receive the loaded frame")
					}
					return false, h.Write(legacy.TextFromString("dispatch"))
				},
			})
			stage := "showclass"
			if action == "add" {
				stage = "add"
			}
			if err != nil || !reflect.DeepEqual(stages, []string{"bbs", "get-model", stage, "render"}) || output.Code != http.StatusOK || output.Body.String() != "dispatch" {
				t.Fatal("Page_Load action sibling changed dispatch/render order", action, stages, err, output.Code, output.Body.String())
			}
			bookListLifecycleLocked(t, flow.Sessions, false)
		})
	}
}
