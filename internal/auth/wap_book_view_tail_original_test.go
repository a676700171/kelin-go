package auth

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type wapBookTailInput struct {
	Name, Failure, Mutation              legacy.Text
	Instance, SiteID, ClassID, ID, Title legacy.Text
	HTTPStart                            legacy.Text `json:"http_start"`
	IsVote                               int64       `json:"is_vote"`
	InitialCount                         int         `json:"initial_count"`
	QueryCount                           int         `json:"query_count"`
	FailureN                             int         `json:"failure_n"`
	BookNull                             bool        `json:"book_null"`
	VoteNull                             bool        `json:"vote_null"`
	QueryAlias                           bool        `json:"query_alias"`
}

type wapBookTailFixture struct {
	WebsiteHash string `json:"website_sha256"`
	ClassHash   string `json:"class_sha256"`
	Shape       struct {
		Entry, Store, Visit int
		OuterCatch          int `json:"outer_catch"`
		States              []int
		Original            struct {
			Token        uint32
			Instructions int
			IL           []string
		}
	}
	Cases []struct {
		Name, Exception string
		Input           wapBookTailInput
		Events          []any
		State           any
		Queries, Visits int
		Catches         int  `json:"original_outer_catch_entries"`
		Completed       bool `json:"full_page_completed"`
		ASPX            bool `json:"aspx_executed"`
		Forbidden       int  `json:"forbidden_entries"`
	}
}

func loadWAPBookTailFixture(t *testing.T) wapBookTailFixture {
	t.Helper()
	path := os.Getenv("KELIN_BBS_VIEW_TAIL_ORIGINAL")
	if path == "" {
		path = "testdata/csharp_wap_bbs_view_tail_v1.json.gz"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasSuffix(path, ".gz") {
		r, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		raw, err = io.ReadAll(r)
		closeErr := r.Close()
		if err != nil || closeErr != nil {
			t.Fatal(err, closeErr)
		}
	}
	hash := sha256.Sum256(raw)
	if strings.ToUpper(hex.EncodeToString(hash[:])) != "F5869D52550A1C082C75A99C31160930114E2E0F764C2076A4FDBCF3E0E9ABE6" {
		t.Fatal("independent original tail receipt changed")
	}
	var f wapBookTailFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.WebsiteHash != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || f.ClassHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(f.Cases) != 46 || f.Shape.Original.Token != 0x06000762 || f.Shape.Original.Instructions != 6715 || len(f.Shape.Original.IL) != 6715 {
		t.Fatal("original tail DLL/IL shape changed")
	}
	if f.Shape.Entry != 0x10da || f.Shape.Store != 0x17fc || f.Shape.Visit != 0x55a3 || f.Shape.OuterCatch != 0x55c3 || !reflect.DeepEqual(f.Shape.States, []int{55, 64, 124, 284}) {
		t.Fatal("original tail entry/exit/dispatch changed")
	}
	return f
}

type wapBookTailControlledError struct{ stage string }

func (e *wapBookTailControlledError) Error() string { return "controlled:" + e.stage }
func (*wapBookTailControlledError) CLRType() string { return "System.InvalidOperationException" }

func wapBookTailNormalize(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestWAPBookViewTailOriginal(t *testing.T) {
	f := loadWAPBookTailFixture(t)
	for _, c := range f.Cases {
		t.Run(c.Name, func(t *testing.T) {
			input := c.Input
			book := NewWAPBBSModel()
			book.IsVote, book.BookTitle = input.IsVote, input.Title
			if input.BookNull {
				book = nil
			}
			makeList := func(count int) *WAPBBSVoteList {
				if count < 0 {
					return nil
				}
				list := &WAPBBSVoteList{Rows: make([]*WAPBBSVoteModel, count)}
				for i := range list.Rows {
					list.Rows[i] = NewWAPBBSVoteModel()
				}
				return list
			}
			initial, query := makeList(input.InitialCount), makeList(input.QueryCount)
			if input.QueryAlias {
				query = initial
			}
			reply, top := &WAPBBSReplyList{}, &WAPBBSReplyList{}
			preNext := legacy.TextFromString("next-witness")
			s := &WAPBookViewState{
				WAPLoadBodyState: &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: input.SiteID}, ClassID: input.ClassID, HTTPStart: input.HTTPStart},
				InstanceName:     input.Instance, ID: input.ID, Book: book, ReplyList: reply, ReplyListTop: top,
				Faces: []legacy.Text{legacy.TextFromString("face-witness")}, FaceImages: []legacy.Text{legacy.TextFromString("image-witness")}, ReplyShowInfo: legacy.TextFromString("show-witness"), PreNextTitle: &preNext, ERROR: legacy.TextFromString("error-witness"),
			}
			if initial != nil {
				s.VoteList = initial
			}
			var vote any = &struct{}{}
			if input.VoteNull {
				vote = nil
			}
			state := func() any {
				var list *WAPBBSVoteList
				if s.VoteList != nil {
					list = s.VoteList.(*WAPBBSVoteList)
				}
				count := -1
				if list != nil {
					count = len(list.Rows)
				}
				return map[string]any{"instance": s.InstanceName, "siteid": s.SiteID, "classid": s.ClassID, "id": s.ID, "http_start": s.HTTPStart, "error": s.ERROR, "vote_count": count, "vote_initial": list == initial, "vote_query": list == query, "book_same": s.Book == book, "replies_untouched": s.ReplyList == reply && s.ReplyListTop == top, "faces_untouched": textEqual(s.Faces[0], "face-witness") && textEqual(s.FaceImages[0], "image-witness"), "reply_show_info": s.ReplyShowInfo, "pre_next": *s.PreNextTitle}
			}
			events := []any{}
			failures, queries, visits := 0, 0, 0
			record := func(stage string, detail any) error {
				events = append(events, map[string]any{"stage": stage, "details": detail, "state": state()})
				if textEqual(input.Failure, stage) {
					failures++
					if failures == input.FailureN {
						return &wapBookTailControlledError{stage}
					}
				}
				return nil
			}
			stages := map[string]string{"tail-book-number": "book-number", "tail-book-text": "book-text", "tail-vote-constructor": "vote-constructor", "tail-vote-list": "vote-list", "tail-visit": "visit", "field-get": "field-get"}
			steps := WAPBookViewTailSteps{
				Observe: func(e *WAPBookViewEvent) error {
					stage := stages[e.Stage]
					var detail any
					switch stage {
					case "field-get":
						detail = map[string]any{"name": e.Name, "original_offset": e.Args[0]}
					case "book-number", "book-text":
						detail = map[string]any{"name": e.Name, "book_null": e.Args[0].(*WAPBBSModel) == nil, "book_same": e.Args[0].(*WAPBBSModel) == book, "original_offset": e.Args[1]}
					case "vote-constructor":
						detail = map[string]any{"instance": e.Args[0], "original_offset": e.Args[1]}
					case "vote-list":
						queries++
						detail = map[string]any{"vote_null": e.Args[0] == nil, "vote_same": e.Args[0] == vote, "size": e.Args[1], "index": e.Args[2], "where": e.Args[3], "fields": e.Args[4], "order": e.Args[5], "total": strconv.FormatInt(e.Args[6].(int64), 10), "order_type": e.Args[7], "original_offset": e.Args[8]}
					case "visit":
						visits++
						detail = map[string]any{"message": e.Args[0], "original_offset": e.Args[1]}
					default:
						t.Fatal("unexpected tail stage", e.Stage)
					}
					return record(stage, detail)
				},
				AfterOperation: func(e *WAPBookViewEvent) error {
					stage := stages[e.Stage]
					var detail any
					switch stage {
					case "field-get":
						detail = map[string]any{"name": e.Name, "text": e.Value, "original_offset": e.Args[0]}
					case "book-number":
						detail = map[string]any{"number": strconv.FormatInt(e.Value.(int64), 10)}
					case "book-text":
						detail = map[string]any{"text": e.Value}
					case "vote-constructor":
						detail = map[string]any{"vote_null": vote == nil, "vote_same": true}
					case "vote-list":
						count := -1
						if query != nil {
							count = len(query.Rows)
						}
						detail = map[string]any{"count": count}
					case "visit":
						detail = map[string]any{}
					}
					return record(stage+"-completed", detail)
				},
				NewVote: func(instance legacy.Text) (any, error) {
					if textEqual(input.Mutation, "constructor-ids") {
						s.SiteID = legacy.TextFromString("after-site")
						s.ID = legacy.TextFromString("after-id")
					}
					return vote, nil
				},
				GetVoteListVo: func(any, int32, int32, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSVoteList, error) {
					if textEqual(input.Mutation, "query-book-null") {
						s.Book = nil
					}
					if textEqual(input.Mutation, "query-ids") {
						s.SiteID = legacy.TextFromString("visit-site")
						s.ClassID = legacy.TextFromString("visit-class")
						s.ID = legacy.TextFromString("visit-id")
						s.HTTPStart = legacy.TextFromString("/visit/")
					}
					return query, nil
				},
				AfterStore: func(_ *WAPBookViewState, name string, _ any, offset int) error {
					count := -1
					if query != nil {
						count = len(query.Rows)
					}
					if err := record("store", map[string]any{"name": name, "original_offset": offset, "count": count}); err != nil {
						return err
					}
					if textEqual(input.Mutation, "store-ids") {
						s.SiteID = legacy.TextFromString("stored-site")
						s.ClassID = legacy.TextFromString("stored-class")
						s.ID = legacy.TextFromString("stored-id")
					}
					return record("store-completed", map[string]any{"name": name, "original_offset": offset})
				},
				Visit: func(legacy.Text) error { return nil },
			}
			err := LoadWAPBookViewTail(s, nil, nil, nil, steps)
			kind := wapBBSExceptionType(err)
			if kind != c.Exception {
				t.Fatalf("exception %v [%s], original %s", err, kind, c.Exception)
			}
			catches := 0
			if err != nil {
				catches = 1
				if recordErr := record("outer-catch", map[string]any{"exception": kind, "original_offset": 0x55c3}); recordErr != nil {
					t.Fatal(recordErr)
				}
			}
			if queries != c.Queries || visits != c.Visits || catches != c.Catches || (err == nil) != c.Completed || c.ASPX || c.Forbidden != 0 {
				t.Fatal("original tail completion/boundary accounting differs", queries, visits, catches)
			}
			if got := wapBookTailNormalize(t, events); !reflect.DeepEqual(got, c.Events) {
				t.Fatalf("tail operation/partial-state trace differs\ngot: %#v\noriginal: %#v", got, c.Events)
			}
			if got := wapBookTailNormalize(t, state()); !reflect.DeepEqual(got, c.State) {
				t.Fatalf("tail final state differs: %#v, original %#v", got, c.State)
			}
		})
	}
}

func TestWAPBookViewTailASPXBoundaryAndLazyVote(t *testing.T) {
	f := loadWAPBookTailFixture(t)
	_ = f
	sentinel := errors.New("ASPX failure outside Page_Load")
	book := NewWAPBBSModel()
	s := &WAPBookViewState{WAPLoadBodyState: &WAPLoadBodyState{SIDReadState: &SIDReadState{}}, Book: book}
	visits, next := 0, 0
	err := LoadWAPBookViewTail(s, nil, nil, nil, WAPBookViewTailSteps{Visit: func(legacy.Text) error { visits++; return nil }, Next: func(*WAPBookViewState, any, any, any) error { next++; return sentinel }})
	if err != sentinel || visits != 1 || next != 1 {
		t.Fatal("ASPX error swallowed or vote dependency read for isVote!=1", err, visits, next)
	}
	book.IsVote = 1
	err = LoadWAPBookViewTail(s, nil, nil, nil, WAPBookViewTailSteps{Visit: func(legacy.Text) error { visits++; return nil }})
	if !errors.Is(err, ErrWAPBookViewPending) || visits != 1 {
		t.Fatal("missing vote adapter became completed visit", err, visits)
	}
}
