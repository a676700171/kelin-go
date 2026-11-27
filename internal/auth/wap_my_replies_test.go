package auth

import (
	"kelin-go/internal/legacy"
	"strings"
	"testing"
)

func TestMyRepliesOriginalReadFlowCandidate20261107(t *testing.T) {
	for _, tc := range []struct {
		name, total, ot string
		wantCount       int
		wantDirection   int32
	}{
		{"fresh", "", "", 1, 1}, {"zero-recounts", "0", "0", 1, 1}, {"cached-total", "41", "1", 0, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			x := legacy.TextFromString
			s := NewWAPMyRepliesState(x("captured-instance"))
			s.SiteID = x("1000")
			s.ClassID = x("0")
			s.UserID = x("17")
			s.SID = x("-4-0-0-0-320")
			s.HTTPStart = x("http://owned/")
			values := map[string]string{"action": "not-class-still-shows", "touserid": "99", "lpage": "8", "ot": tc.ot, "getTotal": tc.total, "page": "2"}
			counts := 0
			listCalls := 0
			owner := new(int)
			err := LoadWAPMyRepliesPage(s, WAPMyRepliesPageSteps{
				RequestValue: func(k legacy.Text) (legacy.Text, error) { return x(values[k.String()]), nil },
				SiteNumber:   func(any, string) (int64, error) { return 2, nil },
				NewReply: func(v legacy.Text) (any, error) {
					if v.String() != "captured-instance" {
						t.Fatal(v.String())
					}
					return owner, nil
				},
				Count: func(o any, w legacy.Text) (int32, error) {
					counts++
					if o != owner || w.String() != " devid='1000' and userid=99" {
						t.Fatal(w.String())
					}
					return 7, nil
				},
				PageTOP:  func(_, _ legacy.Text, _, _, _ int64, u legacy.Text) (legacy.Text, error) { return u, nil },
				PageLink: func(_, _ legacy.Text, _, _, _ int64, u legacy.Text) (legacy.Text, error) { return u, nil },
				GetListVo: func(o any, size, page int64, w, f, order legacy.Text, total int64, direction int32) (*WAPBBSReplyList, error) {
					listCalls++
					if o != owner || size != 2 || page != 2 || direction != tc.wantDirection || f.String() != "*" || order.String() != "id" {
						t.Fatal(size, page, direction)
					}
					if strings.Contains(w.String(), "classid") || strings.Contains(w.String(), "ischeck") || strings.Contains(w.String(), "book_top") {
						t.Fatal(w.String())
					}
					return &WAPBBSReplyList{}, nil
				},
			})
			if err != nil || counts != tc.wantCount || listCalls != 1 || s.Index != 2 || s.ToUserID.String() != "99" {
				t.Fatal(err, counts, listCalls, s.Index)
			}
			if !strings.Contains(s.LinkURL.String(), "bbs/book_re_my.aspx?action=class&amp;siteid=1000&amp;classid=0&amp;touserid=99&amp;lpage=8&amp;getTotal=") {
				t.Fatal(s.LinkURL.String())
			}
		})
	}
}

func TestMyRepliesOriginalTotalOverflowCatchCandidate20261107(t *testing.T) {
	x := legacy.TextFromString
	s := NewWAPMyRepliesState(x("a"))
	s.ClassID = x("0")
	s.SiteID = x("1000")
	count, top := 0, 0
	err := LoadWAPMyRepliesPage(s, WAPMyRepliesPageSteps{
		RequestValue: func(k legacy.Text) (legacy.Text, error) {
			if k.String() == "getTotal" {
				return x("2147483648"), nil
			}
			if k.String() == "touserid" {
				return x("17"), nil
			}
			return x(""), nil
		},
		SiteNumber: func(any, string) (int64, error) { return 10, nil }, NewReply: func(legacy.Text) (any, error) { return new(int), nil },
		Count:   func(any, legacy.Text) (int32, error) { count++; return 0, nil },
		PageTOP: func(_, _ legacy.Text, _, _, _ int64, u legacy.Text) (legacy.Text, error) { top++; return u, nil },
		ExceptionString: func(err error) (legacy.Text, error) {
			if err != legacy.ErrCLROverflow {
				t.Fatal(err)
			}
			return x("mock-native-exception"), nil
		},
		ErrorToString: func(v legacy.Text) (legacy.Text, error) { return v, nil },
	})
	if err != nil || count != 0 || top != 0 || s.ERROR.String() != "mock-native-exception" {
		t.Fatal(err, count, top, s.ERROR.String())
	}
}

func TestMyRepliesOriginalUncheckedPageCandidate20261107(t *testing.T) {
	for _, tc := range []struct {
		page      string
		wantPage  int32
		wantIndex int64
	}{
		{"0", 0, -2}, {"2147483647", 2147483647, -4}} {
		t.Run(tc.page, func(t *testing.T) {
			x := legacy.TextFromString
			s := NewWAPMyRepliesState(x("a"))
			s.ClassID = x("0")
			s.SiteID = x("1000")
			var requests []string
			err := LoadWAPMyRepliesPage(s, WAPMyRepliesPageSteps{
				RequestValue: func(k legacy.Text) (legacy.Text, error) {
					requests = append(requests, k.String())
					switch k.String() {
					case "getTotal":
						return x("5"), nil
					case "page":
						return x(tc.page), nil
					case "touserid":
						return x("17"), nil
					}
					return x(""), nil
				},
				SiteNumber: func(any, string) (int64, error) { return 2, nil }, NewReply: func(legacy.Text) (any, error) { return new(int), nil },
				PageTOP: func(_, _ legacy.Text, _, _, page int64, u legacy.Text) (legacy.Text, error) {
					if page != int64(tc.wantPage) {
						t.Fatal(page)
					}
					return u, nil
				},
				PageLink: func(_, _ legacy.Text, _, _, page int64, u legacy.Text) (legacy.Text, error) {
					if page != int64(tc.wantPage) {
						t.Fatal(page)
					}
					return u, nil
				},
				GetListVo: func(_ any, _, page int64, _, _, _ legacy.Text, _ int64, _ int32) (*WAPBBSReplyList, error) {
					if page != int64(tc.wantPage) {
						t.Fatal(page)
					}
					return &WAPBBSReplyList{}, nil
				},
			})
			if err != nil || s.CurrentPage != tc.wantPage || s.Index != tc.wantIndex {
				t.Fatal(err, s.CurrentPage, s.Index)
			}
			if strings.Join(requests, ",") != "action,touserid,lpage,ot,getTotal,getTotal,getTotal,page,page" {
				t.Fatal(requests)
			}
		})
	}
}

func TestMyRepliesOriginalReturningTipCandidate20261107(t *testing.T) {
	x := legacy.TextFromString
	s := NewWAPMyRepliesState(x("a"))
	s.ClassID = x("42")
	s.Class.TypePath = x("OTHER/INDEX.ASPX")
	s.SiteID = x("1000")
	tips, lists := 0, 0
	err := LoadWAPMyRepliesPage(s, WAPMyRepliesPageSteps{
		LowerText:   func(v legacy.Text) (legacy.Text, error) { return x(strings.ToLower(v.String())), nil },
		ShowTipInfo: func(legacy.Text, legacy.Text) error { tips++; return nil },
		RequestValue: func(k legacy.Text) (legacy.Text, error) {
			if k.String() == "getTotal" {
				return x("5"), nil
			}
			if k.String() == "touserid" {
				return x("99"), nil
			}
			return x(""), nil
		},
		SiteNumber: func(any, string) (int64, error) { return 2, nil }, NewReply: func(legacy.Text) (any, error) { return new(int), nil },
		PageTOP:  func(_, _ legacy.Text, _, _, _ int64, u legacy.Text) (legacy.Text, error) { return u, nil },
		PageLink: func(_, _ legacy.Text, _, _, _ int64, u legacy.Text) (legacy.Text, error) { return u, nil },
		GetListVo: func(_ any, _, _ int64, w, _, _ legacy.Text, _ int64, _ int32) (*WAPBBSReplyList, error) {
			lists++
			if w.String() != " devid='1000' and userid=99" {
				t.Fatal(w.String())
			}
			return &WAPBBSReplyList{}, nil
		},
	})
	if err != nil || tips != 1 || lists != 1 {
		t.Fatal(err, tips, lists)
	}
}
