package repository

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The caller owns the already-seeded, pinned isolated class/wap_bbs
// fixtures and verifies their rows/DDL after this read-only core replay.
// Ad/Visit are explicit controlled boundaries, not real statistics or HTTP.
func runBBSSearchFalseCoreReplay(t *testing.T, db *sql.DB, trace *bbsSearchFalseSQLTrace) {
	t.Helper()
	if db == nil || trace == nil {
		t.Fatal("search core replay requires the caller's same-session DB and SQL trace")
	}
	const fields = "book_classid,classname,id,book_title,book_date,book_click,book_re,book_author,book_pub,book_top,book_good,topic,islock,ischeck,sendMoney,isvote,isdown,hangbiaoshi,freeMoney"
	const instance = "kelinkWAP_Check"
	const key = "invalid"
	text := legacy.TextFromString
	for _, tc := range []struct {
		name, column, condition string
	}{
		{"root", "0", " ischeck=0 and userid=1000 and 1=2 "},
		{"nonroot", "42", "  ischeck=0 and userid=1000 and   book_classid in (select classid from [class] where childid=42 union select '42')  and 1=2 "},
	} {
		t.Run("search-pub-false-core/"+tc.name, func(t *testing.T) {
			state, err := auth.NewWAPBookListState(func() (legacy.Text, error) { return text(instance), nil })
			if err != nil {
				t.Fatal(err)
			}
			site := auth.NewWAPUserModel()
			site.UserID, site.MaxPerPageDefault = 1000, 10
			column := auth.NewWAPClassModel()
			column.ClassID, column.UserID, column.Name = 42, 1000, text("fixture")
			column.TypePath = text("bbs/index.aspx")
			state.Site, state.Class = site, column
			state.SiteID, state.ClassID, state.SID = text("1000"), text(tc.column), text("controlled-sid")
			state.Ver, state.Lang, state.HTTPStart = text("0"), text("0"), text("http://site.test/")
			initialAd := state.Ad
			state.List = &auth.WAPBBSList{Rows: []*auth.WAPBBSModel{{}}}

			where := text(tc.condition)
			countSource := text("select count(id) FROM wap_bbs  where " + tc.condition)
			countPlan, err := planWAPBBSListCount(countSource)
			if err != nil {
				t.Fatal("original search false Count plan", err)
			}
			pagePlan, err := planWAPBBSListPage(WAPBBSPageQuery{
				Fields: text(fields), OrderField: text("id"), Where: where,
				TotalCount: 0, PageSize: 10, PageIndex: 0, OrderType: 1,
			})
			if err != nil {
				t.Fatal("original search false zero-total/page-zero plan", err)
			}
			wantCommands := []string{countPlan.query, pagePlan.query}
			traceStart := len(trace.Snapshot())
			commands := func() []string { return trace.Snapshot()[traceStart:] }
			provider := &WAPBLLConnection{CommandDB: db}
			resolves := 0
			runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
				resolves++
				if name.String() != instance || len(commands()) != 0 {
					t.Fatal("forum BLL must resolve its original instance before Count/Page SQL", name, commands())
				}
				return provider, nil
			}}
			var stages []string
			var events []*auth.WAPBookListEvent
			common := runtime.BindBookListNew(context.Background(), auth.WAPBookListNewSteps{
				Model:            auth.WAPUserModelAccessors(),
				CheckCurrentPage: auth.WAPCheckCurrentPage,
				LinkTOP:          auth.WAPGetPageLinkShowTOP,
				Link:             auth.WAPGetPageLink,
				RequestValue: func(name legacy.Text) (legacy.Text, error) {
					switch name.String() {
					case "key":
						return text(key), nil
					case "type":
						return text("pub"), nil
					case "getTotal", "page":
						return text(""), nil
					default:
						t.Fatal("Search core requested a non-original field", name)
						return nil, nil
					}
				},
				Query: func() (legacy.Text, error) { t.Fatal("original Search does not read Query"); return nil, nil },
				ExceptionString: func(err error) (legacy.Text, error) {
					t.Errorf("successful native Search unexpectedly reached its CLR exception-text boundary: %v", err)
					return nil, err
				},
				Observe: func(event *auth.WAPBookListEvent) error {
					events = append(events, event)
					if event.Stage == "bbs-top" || event.Stage == "func-check" {
						t.Fatal("Search inherited a class-only operation", event.Stage)
					}
					return nil
				},
			})
			newBBS, count, list := common.NewBBS, common.Count, common.GetList
			var saved *WAPBBSListBLL
			common.NewBBS = func(name legacy.Text) (any, error) {
				owner, err := newBBS(name)
				if err != nil {
					return nil, err
				}
				var ok bool
				saved, ok = owner.(*WAPBBSListBLL)
				if !ok || saved == nil || saved.dal == nil || saved.dal.connection != provider {
					t.Fatal("Search did not retain the actual forum BLL/DAL/provider identity")
				}
				return owner, nil
			}
			common.Count = func(owner any, condition legacy.Text) (int32, error) {
				if owner != saved || condition.String() != tc.condition || len(commands()) != 0 {
					t.Fatal("real Count input/order differs", condition, commands())
				}
				stages = append(stages, "Count")
				value, err := count(owner, condition)
				if err != nil || value != 0 || !slices.Equal(commands(), wantCommands[:1]) {
					t.Fatal("zero Count must follow one actual native SELECT", value, err, commands())
				}
				return value, err
			}
			common.GetList = func(owner any, size, page int64, condition, projection, order legacy.Text, total int64, direction int32) (*auth.WAPBBSList, error) {
				if owner != saved || size != 10 || page != 0 || total != 0 || direction != 1 || condition.String() != tc.condition || projection.String() != fields || order.String() != "id" || !slices.Equal(commands(), wantCommands[:1]) {
					t.Fatal("actual Search Count-to-Page arguments/order differ", size, page, total, condition, projection, order, commands())
				}
				stages = append(stages, "List")
				value, err := list(owner, size, page, condition, projection, order, total, direction)
				if err != nil || value != nil || !slices.Equal(commands(), wantCommands) {
					t.Fatal("empty page mapper must return nil only after the second native SELECT", value, err, commands())
				}
				return value, err
			}

			// BindBookListNew replaces NewAd/AdModel unconditionally, so install
			// these explicit read-only controls after binding the real BBS slots.
			adOwner := &struct{ controlled bool }{true}
			adResult := auth.NewWAPAdShowModel()
			newAds, visits := 0, 0
			common.NewAd = func(name legacy.Text) (any, error) {
				newAds++
				if name.String() != instance || state.List != nil || !slices.Equal(commands(), wantCommands) {
					t.Fatal("nil list suppressed/reordered the original advertisement constructor", name, commands())
				}
				return adOwner, nil
			}
			common.AdModel = func(owner any, condition legacy.Text) (*auth.WAPAdShowModel, error) {
				if owner != adOwner || condition.String() != " and systype='bbs' and siteid=1000" || !slices.Equal(stages, []string{"Count", "List"}) || !slices.Equal(commands(), wantCommands) {
					t.Fatal("controlled AdQuery must follow the actual empty page", condition, stages, commands())
				}
				stages = append(stages, "AdQuery")
				return adResult, nil
			}
			common.Visit = func(action legacy.Text) error {
				visits++
				if action.String() != "\u6b63\u5728\u8bba\u575b\u67e5\u8be2\u5173\u952e\u5b57:"+key || state.List != nil || state.Ad != adResult || !slices.Equal(stages, []string{"Count", "List", "AdQuery"}) || !slices.Equal(commands(), wantCommands) {
					t.Fatal("nil list suppressed/reordered the original controlled Visit", action, stages, commands())
				}
				stages = append(stages, "Visit")
				return nil
			}
			numerics := 0
			err = auth.ShowWAPBookListSearch(state, auth.WAPBookListSearchSteps{
				Common: common,
				Numeric: func(value legacy.Text) (bool, error) {
					numerics++
					if value.String() != key {
						t.Fatal("original nonnumeric pub key changed", value)
					}
					return legacy.CLRIsNumericZhCN(value)
				},
				Config: func(legacy.Text) (legacy.Text, error) { t.Fatal("pub Search read title-only Config"); return nil, nil },
			})
			if err != nil || resolves != 1 || numerics != 1 || newAds != 1 || visits != 1 || state.Site != site || state.Class != column || state.Total != 0 || state.CurrentPage != 0 || state.PageSize != 10 || state.Index != -10 || state.List != nil || state.Ad != adResult || state.Ad == initialAd || state.Condition.String() != tc.condition || state.Key.String() != key || state.Type.String() != "pub" || len(state.ERROR) != 0 {
				t.Fatal("real Search false Count/Page frame/controlled tail differs", err, resolves, numerics, newAds, visits, state.Total, state.CurrentPage, state.PageSize, state.Index, state.ERROR)
			}
			if !slices.Equal(stages, []string{"Count", "List", "AdQuery", "Visit"}) || !slices.Equal(commands(), wantCommands) {
				t.Fatal("native Search must execute Count then Page even for zero/nil, followed by AdQuery and Visit", stages, commands())
			}
			var observed []string
			for _, event := range events {
				if !event.Completed {
					t.Fatal("native successful Search left an incomplete operation", event.Stage, event.Name)
				}
				if slices.Contains([]string{"bbs-count", "bbs-list", "ad-query", "visit"}, event.Stage) {
					observed = append(observed, event.Stage)
				}
			}
			if !slices.Equal(observed, []string{"bbs-count", "bbs-list", "ad-query", "visit"}) {
				t.Fatal("original Search event ordering differs", observed)
			}
			t.Logf("Search core boundary=%s; actual Count/Page SQL=%q; controlled AdQuery/Visit; total=0 page=0 index=-10 mapper=nil; no HTTP/statistics equivalence claimed", tc.name, commands())
		})
	}
}
