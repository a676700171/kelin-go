package auth

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func userInfoTestRow() *WAPCounterRow {
	row := &WAPCounterRow{Cells: map[string]any{"userid": legacy.TextFromString("23"), "siteid": legacy.TextFromString("1000")}}
	for _, name := range wapUserInfoTextNames {
		row.Cells[name] = legacy.TextFromString(name)
	}
	return row
}

func TestWAPUserInfoOriginal33SlotsAndDALMap(t *testing.T) {
	model := NewWAPUserInfoModel()
	if model.UserID != 0 || model.SiteID != 0 || len(wapUserInfoTextNames) != 31 {
		t.Fatal("original constructor slots changed")
	}
	for _, name := range wapUserInfoTextNames {
		value, err := WAPUserInfoModelText(model, name)
		if err != nil || value != nil {
			t.Fatal("null original string default changed", name, value, err)
		}
	}
	var reads, sets []string
	model, err := MapWAPUserInfoModel(NewWAPCounterDataset([]*WAPCounterRow{userInfoTestRow()}), WAPUserInfoMapOptions{
		Observe: func(stage, name string, _ *WAPUserInfoModel) error {
			if stage == "cell" {
				reads = append(reads, name)
			} else {
				sets = append(sets, name)
			}
			return nil
		},
	})
	if err != nil || model.UserID != 23 || model.SiteID != 1000 {
		t.Fatal(model, err)
	}
	if !reflect.DeepEqual(reads, append([]string{"userid", "userid", "siteid", "siteid"}, wapUserInfoTextNames...)) || !reflect.DeepEqual(sets, append([]string{"userid", "siteid"}, wapUserInfoTextNames...)) {
		t.Fatal("original repeated ID reads/property order changed", reads, sets)
	}
	for _, name := range wapUserInfoTextNames {
		value, err := WAPUserInfoModelText(model, name)
		if err != nil || value.String() != name {
			t.Fatal(name, value, err)
		}
	}
}

func TestWAPUserInfoDBNullEmptyAndReachedFailurePrefix(t *testing.T) {
	row := userInfoTestRow()
	for name := range row.Cells {
		row.Cells[name] = &WAPCountDBNull{}
	}
	model, err := MapWAPUserInfoModel(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPUserInfoMapOptions{})
	if err != nil || model.UserID != 0 || model.SiteID != 0 {
		t.Fatal(model, err)
	}
	for _, name := range wapUserInfoTextNames {
		value, err := WAPUserInfoModelText(model, name)
		if err != nil || value == nil || len(value) != 0 {
			t.Fatal("DBNull must be non-null empty", name, value, err)
		}
	}
	if model, err := MapWAPUserInfoModel(NewWAPCounterDataset(nil), WAPUserInfoMapOptions{}); err != nil || model != nil {
		t.Fatal("empty dataset must return original null model", model, err)
	}
	saved := NewWAPUserInfoModel()
	marker := errors.New("stop at original siteid getter")
	got, err := MapWAPUserInfoModel(NewWAPCounterDataset([]*WAPCounterRow{userInfoTestRow()}), WAPUserInfoMapOptions{
		NewModel: func() *WAPUserInfoModel { return saved },
		Observe: func(stage, name string, _ *WAPUserInfoModel) error {
			if stage == "cell" && name == "siteid" {
				return marker
			}
			return nil
		},
	})
	if err != marker || got != nil || saved.UserID != 23 || saved.SiteID != 0 || saved.texts[0] != nil {
		t.Fatal("completed setter was rolled back or future setter ran", got, err, saved)
	}
}

func TestWAPUserInfoCellReacquisitionAndUTF16(t *testing.T) {
	row := userInfoTestRow()
	row.Cells["name"] = legacy.Text{0xd800, '&', 0}
	delete(row.Cells, "CM")
	row.Cells["cm"] = legacy.TextFromString("170")
	count := 0
	model, err := MapWAPUserInfoModel(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPUserInfoMapOptions{
		Observe: func(stage, name string, _ *WAPUserInfoModel) error {
			if stage == "cell" && name == "userid" {
				count++
				if count == 2 {
					row.Cells["userid"] = legacy.TextFromString("24")
				}
			}
			return nil
		},
	})
	if err != nil || model.UserID != 24 {
		t.Fatal("second original cell read was cached", model, err)
	}
	if value, _ := WAPUserInfoModelText(model, "name"); !slices.Equal(value, legacy.Text{0xd800, '&', 0}) {
		t.Fatal("profile UTF16 was repaired or escaped", value)
	}
	if value, _ := WAPUserInfoModelText(model, "CM"); value.String() != "170" {
		t.Fatal("DataRow case matching changed", value)
	}
}

func TestWAPBookAddFriendsUsesSavedModelsAndOriginalCompleteBody(t *testing.T) {
	culture := testRuntimeWAPCulture(t)
	txt := legacy.TextFromString
	s, err := NewWAPBookAddState(func(legacy.Text) (legacy.Text, error) { return txt("fixture"), nil })
	if err != nil {
		t.Fatal(err)
	}
	user, site := &WAPUserModel{UserID: 23, HeadImg: txt("photo.gif")}, &WAPUserModel{SiteID: 1000}
	s.User, s.Site, s.HTTPStart, s.BookTitle = user, site, txt("/"), txt("old")
	info := NewWAPUserInfoModel()
	for _, name := range wapUserInfoTextNames {
		if err := SetWAPUserInfoModelText(info, name, txt(name)); err != nil {
			t.Fatal(err)
		}
	}
	_ = SetWAPUserInfoModelText(info, "birthday", txt("1990-2-3-extra"))
	var trace []string
	owner := &struct{}{}
	access := WAPUserModelAccessors()
	body, err := GetWAPBookAddFriends(s, 999, -999, WAPBookAddFriendsSteps{
		NewBLL: func(instance legacy.Text) (any, error) {
			trace = append(trace, "ctor:"+instance.String())
			return owner, nil
		},
		UserNumber: func(model any, name string) (int64, error) {
			trace = append(trace, "number:"+name)
			return access.UserNumber(model, name)
		},
		GetModel: func(bll any, u, site int64) (*WAPUserInfoModel, error) {
			if bll != owner || u != 23 || site != 1000 {
				t.Fatal("ignored method arguments replaced page models", bll, u, site)
			}
			trace = append(trace, "query")
			return info, nil
		},
		UserText: access.UserText, IndexOf: culture.IndexOf,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(trace, []string{"ctor:fixture", "number:userid", "number:siteid", "query"}) || s.BookTitle.String() != "purpost\uff3bname/age/sex/marriage\uff3d" {
		t.Fatal(trace, s.BookTitle)
	}
	want := "[img]/bbs/head/photo.gif[/img]\n" +
		"\u3010\u4ea4\u53cb\u76ee\u7684\u3011:purpost\n\u3010\u59d3\u540d\u3011:name\n\u3010\u6027\u522b\u3011:sex\n\u3010\u5e74\u9f84\u3011:age\n" +
		"\u3010\u8eab\u9ad8\u3011:CMCM\n\u3010\u4f53\u91cd\u3011:KGKG\n\u3010\u57ce\u5e02\u3011:city\n\u3010\u751f\u65e5\u3011:1990-2-3\n" +
		"\u3010\u6c11\u65cf\u3011:nation\n\u3010\u661f\u5ea7\u3011:star\n\u3010\u8840\u578b\u3011:blood\u578b\n\u3010\u5b66\u5386\u3011:education\n" +
		"\u3010\u804c\u4e1a\u3011:profession\n\u3010\u6708\u85aa\u3011:monthpay\n\u3010\u5b97\u6559\u3011:religion\n\u3010\u7231\u597d\u3011:love\n" +
		"\u3010\u6027\u683c\u3011:nature\n\u3010\u5916\u8c8c\u3011:looks\n\u3010\u5a5a\u59fb\u3011:marriage\n\u3010QQ\u3011:QQ\n" +
		"\u3010\u90ae\u7bb1\u3011:Email\n\u3010\u7279\u957f\u3011:speciality\n\u3010\u62e9\u53cb\u6761\u4ef6\u3011:condition\n\u3010\u4eba\u751f\u683c\u8a00\u3011:aphorism\n" +
		"\u3010\u559c\u6b22\u670d\u9970\u3011:loveClothes\n\u3010\u559c\u6b22\u660e\u661f\u3011:loveStar\n\u3010\u559c\u6b22\u52a8\u7269\u3011:loveAnimal\n" +
		"\u3010\u559c\u6b22\u98df\u7269\u3011:loveFood\n\u3010\u559c\u6b22\u989c\u8272\u3011:loveColor\n\u3010\u559c\u6b22\u97f3\u4e50\u3011:loveMusic\n\u3010\u5176\u5b83\u3011:other\n"
	if body.String() != want {
		t.Fatal("complete original friends body changed", body.String())
	}
}

func TestWAPBookAddFriendsMissingProfileAndHeadFailureKeepOriginalTitle(t *testing.T) {
	culture := testRuntimeWAPCulture(t)
	txt := legacy.TextFromString
	s, err := NewWAPBookAddState(func(legacy.Text) (legacy.Text, error) { return txt("fixture"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.BookTitle, s.User, s.Site = txt("old"), &WAPUserModel{}, &WAPUserModel{}
	p := WAPBookAddFriendsSteps{
		NewBLL:     func(legacy.Text) (any, error) { return &struct{}{}, nil },
		UserNumber: WAPUserModelAccessors().UserNumber,
		GetModel:   func(any, int64, int64) (*WAPUserInfoModel, error) { return nil, nil },
	}
	body, err := GetWAPBookAddFriends(s, 0, 0, p)
	if err != nil || body.String() != "\u8bf7\u5148\u5b8c\u5584\u4ea4\u53cb\u8d44\u6599\uff01" || s.BookTitle.String() != "old" {
		t.Fatal(body, err, s.BookTitle)
	}
	p.GetModel = func(any, int64, int64) (*WAPUserInfoModel, error) { return NewWAPUserInfoModel(), nil }
	marker := errors.New("head getter failure")
	p.UserText = func(any, string) (legacy.Text, error) { return nil, marker }
	p.IndexOf = culture.IndexOf
	body, err = GetWAPBookAddFriends(s, 0, 0, p)
	if body != nil || err != marker || s.BookTitle.String() != "\uff3b///\uff3d" {
		t.Fatal("title setter must survive the later getter failure", body, err, s.BookTitle)
	}
	p.UserText = func(any, string) (legacy.Text, error) { return txt("/photo"), nil }
	body, err = GetWAPBookAddFriends(s, 0, 0, p)
	if err != nil || !strings.HasPrefix(body.String(), "[img]/photo[/img]\n") || !strings.Contains(body.String(), "\u3010\u751f\u65e5\u3011:--\n") {
		t.Fatal("null birthday concatenation or slash branch changed", body, err)
	}
}
