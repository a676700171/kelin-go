package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceReUsersFixture() (*WAPReferenceBookListPresentation, WAPReferenceBookListPresentationSteps) {
	r, p := referenceListPresentationFixture()
	r.Begun, r.StylePrepared = true, true
	r.ReplyRanking = &WAPBookListReState{WAPBookListState: r.Page}
	return r, p
}

func TestWAPReferenceBookListReUsersFrameValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*WAPReferenceBookListPresentation) *WAPReferenceBookListPresentation
		want   error
	}{
		{"nil-presentation", func(*WAPReferenceBookListPresentation) *WAPReferenceBookListPresentation { return nil }, legacy.ErrCLRNullString},
		{"nil-page", func(r *WAPReferenceBookListPresentation) *WAPReferenceBookListPresentation { r.Page = nil; return r }, legacy.ErrCLRNullString},
		{"nil-base", func(r *WAPReferenceBookListPresentation) *WAPReferenceBookListPresentation {
			r.Page.WAPLoadBodyState = nil
			return r
		}, legacy.ErrCLRNullString},
		{"nil-sid-frame", func(r *WAPReferenceBookListPresentation) *WAPReferenceBookListPresentation {
			r.Page.SIDReadState = nil
			return r
		}, legacy.ErrCLRNullString},
		{"style-not-prepared", func(r *WAPReferenceBookListPresentation) *WAPReferenceBookListPresentation {
			r.StylePrepared = false
			return r
		}, ErrWAPBookListPending},
		{"nil-ranking", func(r *WAPReferenceBookListPresentation) *WAPReferenceBookListPresentation {
			r.ReplyRanking = nil
			return r
		}, ErrWAPBookListPending},
		{"nil-ranking-page", func(r *WAPReferenceBookListPresentation) *WAPReferenceBookListPresentation {
			r.ReplyRanking.WAPBookListState = nil
			return r
		}, ErrWAPBookListPending},
		{"copied-page", func(r *WAPReferenceBookListPresentation) *WAPReferenceBookListPresentation {
			copied := *r.Page
			r.ReplyRanking.WAPBookListState = &copied
			return r
		}, ErrWAPBookListPending},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, p := referenceReUsersFixture()
			r = tc.change(r)
			called := false
			p.SiteText = func(any, string) (legacy.Text, error) { called = true; return nil, nil }
			p.SiteDefault = func(legacy.Text, int32) (legacy.Text, error) { called = true; return nil, nil }
			p.BBSText = func(*WAPBBSModel, string) (legacy.Text, error) { called = true; return nil, nil }
			p.LoadUsers = func(any, legacy.Text) ([]*WAPUserModel, error) { called = true; return nil, nil }
			if err := r.PrepareReUsers(p); !errors.Is(err, tc.want) || called || r != nil && r.UsersPrepared {
				t.Fatalf("frame err=%v called=%v", err, called)
			}
		})
	}
}

func TestWAPReferenceBookListReUsersPolicyAndNilEmpty(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name, policy string
		list         []*WAPBBSReModel
		top          *WAPBBSList
		query        bool
	}{
		{"exact-disabled-skips-broken-rows", "1", []*WAPBBSReModel{nil}, &WAPBBSList{Rows: []*WAPBBSModel{nil}}, false},
		{"both-nil", "0", nil, nil, false},
		{"empty-re", "0", []*WAPBBSReModel{}, nil, true},
		{"empty-top", "0", nil, &WAPBBSList{}, true},
		{"both-empty", "0", []*WAPBBSReModel{}, &WAPBBSList{}, true},
		{"noncanonical-one", "01", []*WAPBBSReModel{}, nil, true},
		{"space-after-one", "1 ", []*WAPBBSReModel{}, nil, true},
		{"empty-policy", "", []*WAPBBSReModel{}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, p := referenceReUsersFixture()
			page, site, owner, ranking := r.Page, r.Page.Site, r.Page.BLL, r.ReplyRanking
			oldList := &WAPBBSList{Rows: []*WAPBBSModel{{BookPub: x("999")}}}
			r.Page.List, r.Page.ListTop, ranking.ReList = oldList, tc.top, tc.list
			oldUsers := []*WAPUserModel{{UserID: 7}}
			loaded := []*WAPUserModel{{UserID: 1000}}
			r.Users = oldUsers
			var calls []string
			p.SiteText = func(current any, field string) (legacy.Text, error) {
				if current != site || field != "Version" {
					t.Fatal("replaced site receiver")
				}
				calls = append(calls, "version")
				return x("settings"), nil
			}
			p.SiteDefault = func(value legacy.Text, index int32) (legacy.Text, error) {
				if value.String() != "settings" || index != 33 {
					t.Fatalf("unexpected source policy %q/%d", value.String(), index)
				}
				calls = append(calls, "policy")
				return x(tc.policy), nil
			}
			p.BBSText = func(*WAPBBSModel, string) (legacy.Text, error) {
				t.Fatal("inspected absent or disabled rows")
				return nil, nil
			}
			p.LoadUsers = func(current any, where legacy.Text) ([]*WAPUserModel, error) {
				if !tc.query || current != owner || where.String() != "siteid=1000 and userid in(0)" || r.UsersPrepared {
					t.Fatalf("unexpected query receiver/condition/prepared: %q", where.String())
				}
				calls = append(calls, "load")
				return loaded, nil
			}
			if err := r.PrepareReUsers(p); err != nil {
				t.Fatal(err)
			}
			wantCalls, wantUsers := []string{"version", "policy"}, oldUsers
			if tc.query {
				wantCalls, wantUsers = append(wantCalls, "load"), loaded
			}
			if !reflect.DeepEqual(calls, wantCalls) || !r.UsersPrepared || len(r.Users) != 1 || r.Users[0] != wantUsers[0] ||
				r.Page != page || r.Page.Site != site || r.Page.BLL != owner || r.ReplyRanking != ranking || ranking.WAPBookListState != page ||
				r.Page.List != oldList || r.Page.ListTop != tc.top || !reflect.DeepEqual(ranking.ReList, tc.list) {
				t.Fatalf("source calls=%v prepared=%v or original references changed", calls, r.UsersPrepared)
			}
		})
	}
}

func TestWAPReferenceBookListReUsersPublisherOrderAndIdentity(t *testing.T) {
	x := legacy.TextFromString
	r, p := referenceReUsersFixture()
	ordinary := []*WAPBBSModel{{BookPub: x("1000")}, {BookPub: x("")}, {BookPub: x("1000")}, {BookPub: nil}}
	top := []*WAPBBSModel{{BookPub: x(" 1058 ")}, {BookPub: x("")}, {BookPub: x("1000")}}
	for _, row := range ordinary {
		r.ReplyRanking.ReList = append(r.ReplyRanking.ReList, &WAPBBSReModel{WAPBBSModel: row})
	}
	r.Page.ListTop = &WAPBBSList{Rows: top}
	oldList := &WAPBBSList{Rows: []*WAPBBSModel{{BookPub: x("999")}}}
	r.Page.List = oldList
	page, ranking, owner, site := r.Page, r.ReplyRanking, r.Page.BLL, r.Page.Site
	beforeSite := *site.(*WAPUserModel)
	beforeSite.Version = slices.Clone(beforeSite.Version)
	beforeRows := make([]WAPBBSModel, 0, len(ordinary)+len(top))
	for _, row := range append(append([]*WAPBBSModel{}, ordinary...), top...) {
		before := *row
		before.BookPub = slices.Clone(before.BookPub)
		beforeRows = append(beforeRows, before)
	}
	var readRows []*WAPBBSModel
	p.BBSText = func(row *WAPBBSModel, field string) (legacy.Text, error) {
		if field != "book_pub" {
			t.Fatalf("wrong source field %q", field)
		}
		readRows = append(readRows, row)
		return row.BookPub, nil
	}
	users := []*WAPUserModel{{UserID: 1000, Version: x("unchanged-user")}}
	beforeUser := *users[0]
	beforeUser.Version = slices.Clone(beforeUser.Version)
	loads := 0
	p.LoadUsers = func(current any, where legacy.Text) ([]*WAPUserModel, error) {
		loads++
		if current != owner || where.String() != "siteid=1000 and userid in(1000,1000,, 1058 ,1000,0)" || r.UsersPrepared {
			t.Fatalf("wrong source user condition %q", where.String())
		}
		return users, nil
	}
	if err := r.PrepareReUsers(p); err != nil {
		t.Fatal(err)
	}
	wantReads := []*WAPBBSModel{ordinary[0], ordinary[0], ordinary[1], ordinary[2], ordinary[2], ordinary[3], ordinary[3], top[0], top[0], top[1], top[2], top[2]}
	if !slices.Equal(readRows, wantReads) || loads != 1 || !r.UsersPrepared || len(r.Users) != 1 || r.Users[0] != users[0] || !reflect.DeepEqual(*users[0], beforeUser) ||
		r.Page != page || r.ReplyRanking != ranking || ranking.WAPBookListState != page || r.Page.List != oldList || r.Page.BLL != owner || r.Page.Site != site || !reflect.DeepEqual(*site.(*WAPUserModel), beforeSite) {
		t.Fatalf("source publisher order or model identity changed: reads=%d loads=%d", len(readRows), loads)
	}
	for i, row := range append(append([]*WAPBBSModel{}, ordinary...), top...) {
		if !reflect.DeepEqual(*row, beforeRows[i]) {
			t.Fatalf("publisher model %d changed", i)
		}
	}
}

func TestWAPReferenceBookListReUsersSeparateGetterExpressions(t *testing.T) {
	x := legacy.TextFromString
	for _, top := range []bool{false, true} {
		name := "re"
		if top {
			name = "top"
		}
		t.Run(name, func(t *testing.T) {
			r, p := referenceReUsersFixture()
			first, replacement := &WAPBBSModel{BookPub: x("1000")}, &WAPBBSModel{BookPub: x("1058")}
			set := func(row *WAPBBSModel) {
				if top {
					r.Page.ListTop = &WAPBBSList{Rows: []*WAPBBSModel{row}}
				} else {
					r.ReplyRanking.ReList = []*WAPBBSReModel{{WAPBBSModel: row}}
				}
			}
			set(first)
			var reads []*WAPBBSModel
			p.BBSText = func(row *WAPBBSModel, field string) (legacy.Text, error) {
				if field != "book_pub" {
					t.Fatal("wrong field")
				}
				reads = append(reads, row)
				if len(reads) == 1 {
					set(replacement)
				}
				return row.BookPub, nil
			}
			loads := 0
			p.LoadUsers = func(_ any, where legacy.Text) ([]*WAPUserModel, error) {
				loads++
				if where.String() != "siteid=1000 and userid in(1058,0)" {
					t.Fatalf("captured first source expression %q", where.String())
				}
				return nil, nil
			}
			if err := r.PrepareReUsers(p); err != nil || !slices.Equal(reads, []*WAPBBSModel{first, replacement}) || loads != 1 || !r.UsersPrepared || r.Users != nil {
				t.Fatalf("reread err=%v reads=%d loads=%d prepared=%v", err, len(reads), loads, r.UsersPrepared)
			}
		})
	}
}

func TestWAPReferenceBookListReUsersListRemovalEvaluationOrder(t *testing.T) {
	x := legacy.TextFromString
	for _, top := range []bool{false, true} {
		for _, empty := range []bool{false, true} {
			for _, removeAt := range []int{1, 2} {
				name := "re-nil-first"
				if top {
					name = "top-nil-first"
				}
				if empty {
					name += "-empty"
				}
				if removeAt == 2 {
					name += "-second-expression"
				}
				t.Run(name, func(t *testing.T) {
					r, p := referenceReUsersFixture()
					row := &WAPBBSModel{BookPub: x("1000")}
					if top {
						r.Page.ListTop = &WAPBBSList{Rows: []*WAPBBSModel{row}}
					} else {
						r.ReplyRanking.ReList = []*WAPBBSReModel{{WAPBBSModel: row}}
					}
					oldUsers := []*WAPUserModel{{UserID: 7}}
					r.Users = oldUsers
					reads, loads := 0, 0
					p.BBSText = func(current *WAPBBSModel, field string) (legacy.Text, error) {
						if current != row || field != "book_pub" {
							t.Fatal("wrong source getter receiver")
						}
						reads++
						if reads == removeAt {
							if top {
								r.Page.ListTop = nil
								if empty {
									r.Page.ListTop = &WAPBBSList{}
								}
							} else {
								r.ReplyRanking.ReList = nil
								if empty {
									r.ReplyRanking.ReList = []*WAPBBSReModel{}
								}
							}
						}
						return x("1058"), nil
					}
					p.LoadUsers = func(_ any, where legacy.Text) ([]*WAPUserModel, error) {
						loads++
						if where.String() != "siteid=1000 and userid in(1058,0)" {
							t.Fatalf("wrong completed expression %q", where.String())
						}
						return oldUsers, nil
					}
					// A getter removes the list after its receiver has been obtained.
					// Only removal in the first expression invalidates the second read.
					err := r.PrepareReUsers(p)
					if removeAt == 1 {
						want := legacy.ErrCLRNullString
						if empty {
							want = ErrWAPBookListRenderRange
						}
						if !errors.Is(err, want) || reads != 1 || loads != 0 || r.UsersPrepared || len(r.Users) != 1 || r.Users[0] != oldUsers[0] {
							t.Fatalf("invalid second read err=%v reads=%d loads=%d prepared=%v", err, reads, loads, r.UsersPrepared)
						}
					} else if err != nil || reads != 2 || loads != 1 || !r.UsersPrepared || len(r.Users) != 1 || r.Users[0] != oldUsers[0] {
						t.Fatalf("completed second read err=%v reads=%d loads=%d prepared=%v", err, reads, loads, r.UsersPrepared)
					}
				})
			}
		}
	}
}

func TestWAPReferenceBookListReUsersFailuresPreserveState(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("source re-user dependency failed")
	for _, stage := range []string{"site", "site-getter", "policy", "nil-re-row", "nil-re-model", "nil-top-row", "first-getter", "second-getter", "nil-bll", "missing-loader", "loader"} {
		t.Run(stage, func(t *testing.T) {
			r, p := referenceReUsersFixture()
			row := &WAPBBSModel{BookPub: x("1000")}
			r.ReplyRanking.ReList = []*WAPBBSReModel{{WAPBBSModel: row}}
			oldList := &WAPBBSList{}
			r.Page.List = oldList
			oldUsers := []*WAPUserModel{{UserID: 7}}
			r.Users = oldUsers
			reads, loads := 0, 0
			want, wantReads, wantLoads := stop, 0, 0
			p.BBSText = func(current *WAPBBSModel, field string) (legacy.Text, error) {
				if current != row || field != "book_pub" {
					t.Fatal("wrong failure getter receiver")
				}
				reads++
				if stage == "first-getter" || stage == "second-getter" && reads == 2 {
					return nil, stop
				}
				return current.BookPub, nil
			}
			p.LoadUsers = func(any, legacy.Text) ([]*WAPUserModel, error) { loads++; return []*WAPUserModel{{UserID: 1000}}, stop }
			switch stage {
			case "site":
				r.Page.Site, want = nil, legacy.ErrCLRNullString
			case "site-getter":
				p.SiteText = func(any, string) (legacy.Text, error) { return nil, stop }
			case "policy":
				p.SiteDefault = func(legacy.Text, int32) (legacy.Text, error) { return nil, stop }
			case "nil-re-row":
				r.ReplyRanking.ReList[0], want = nil, legacy.ErrCLRNullString
			case "nil-re-model":
				r.ReplyRanking.ReList[0].WAPBBSModel, want = nil, legacy.ErrCLRNullString
			case "nil-top-row":
				r.ReplyRanking.ReList, r.Page.ListTop, want = nil, &WAPBBSList{Rows: []*WAPBBSModel{nil}}, legacy.ErrCLRNullString
			case "first-getter":
				wantReads = 1
			case "second-getter":
				wantReads = 2
			case "nil-bll":
				r.Page.BLL, want, wantReads = nil, legacy.ErrCLRNullString, 2
			case "missing-loader":
				p.LoadUsers, want, wantReads = nil, ErrWAPBookListPending, 2
			case "loader":
				wantReads, wantLoads = 2, 1
			}
			if err := r.PrepareReUsers(p); !errors.Is(err, want) || reads != wantReads || loads != wantLoads || r.UsersPrepared || len(r.Users) != 1 || r.Users[0] != oldUsers[0] || r.Page.List != oldList {
				t.Fatalf("failure err=%v reads=%d/%d loads=%d/%d prepared=%v", err, reads, wantReads, loads, wantLoads, r.UsersPrepared)
			}
		})
	}
}
