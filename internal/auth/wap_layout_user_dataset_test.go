package auth

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func layoutUserDatasetRow() *WAPCounterRow {
	row := &WAPCounterRow{Cells: map[string]any{}}
	for _, name := range strings.Split("username,nickname,password,managerlvl,shenggao,tizhong,xingzuo,aihao,fenfuo,zhiye,city,mobile,email,moneyname,lastloginip,headimg,remark,SidTimeOut,MailServerUserName,idname,isonline,actionState", ",") {
		row.Cells[name] = legacy.TextFromString(name)
	}
	for i, name := range strings.Split("userid,siteid,sex,age,money,logintimes,lockuser,sessiontimeout,mybankmoney,dtimes,expR,MaxPerPage_Content,zoneCount,bbsCount,bbsReCount,TJCount", ",") {
		row.Cells[name] = &WAPCountInt64{Value: int64(i + 1)}
	}
	for _, name := range []string{"regtime", "lastlogintime", "endtime", "mybanktime", "actionTime"} {
		row.Cells[name] = legacy.TextFromString("2026/11/8 19:03:02")
	}
	row.Cells["RMB"] = legacy.TextFromString("123.4500")
	return row
}

func TestWAPLayoutUserCompleteMapping(t *testing.T) {
	text := legacy.TextFromString
	date := time.Date(2026, 11, 8, 19, 3, 2, 0, legacy.Shanghai())
	money, _ := legacy.ParseDecimal("123.4500")
	want := &WAPLayoutUserModel{WAPUserModel: &WAPUserModel{
		UserID: 1, SiteID: 2, Sex: 3, Age: 4, Money: 5, LoginTimes: 6, LockUser: 7,
		SessionTimeout: 8, MyBankMoney: 9, Days: 10, Expr: 11, MaxPerPageContent: 100, ZoneCount: 13,
		Username: text("username"), Nickname: text("nickname"), Password: text("password"), ManagerLevel: text("managerlvl"),
		ShengGao: text("shenggao"), TiZhong: text("tizhong"), XingZuo: text("xingzuo"), AiHao: text("aihao"),
		FenFuo: text("fenfuo"), ZhiYe: text("zhiye"), City: text("city"), Mobile: text("mobile"), Email: text("email"),
		MoneyName: text("moneyname"), LastLoginIP: text("lastloginip"), HeadImg: text("headimg"), Remark: text("remark"),
		SIDTimeOut: text("SidTimeOut"), MailServerUserName: text("MailServerUserName"), IDName: text("idname"), IsOnline: text("isonline"),
		RegTime: date, LastLoginTime: date, EndTime: date, MyBankTime: date, RMB: money,
	}, BBSCount: 14, BBSReCount: 15, TJCount: 16, ActionTime: date, ActionState: text("actionState")}
	row := layoutUserDatasetRow()
	if len(row.Cells) != 44 {
		t.Fatal("source field inventory differs", len(row.Cells))
	}
	var reads []string
	got, err := MapWAPLayoutUserDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPLayoutUserDatasetOptions{
		Formatting: WAPBBSListFormattingZhCN(), Observe: func(e *WAPBBSListDatasetEvent) error {
			if e.Stage == "cell" {
				reads = append(reads, e.Name)
			}
			return nil
		},
	})
	if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Fatalf("complete model differs: %+v, %v", got, err)
	}
	wantReads := strings.Fields("userid siteid username nickname password managerlvl sex sex age age shenggao tizhong xingzuo aihao fenfuo zhiye city mobile email money moneyname regtime regtime lastlogintime lastlogintime lastloginip logintimes lockuser headimg remark endtime endtime sessiontimeout sessiontimeout SidTimeOut mybankmoney mybankmoney mybanktime mybanktime dtimes dtimes expR MaxPerPage_Content MailServerUserName idname isonline RMB zoneCount zoneCount bbsCount bbsCount bbsReCount bbsReCount actionTime actionTime actionState actionState TJCount TJCount")
	if !slices.Equal(reads, wantReads) {
		t.Fatal("original getter order changed", reads)
	}
	// The list does not deduplicate authors; each source row gets its own model.
	got, err = MapWAPLayoutUserList(NewWAPCounterDataset([]*WAPCounterRow{row, row}))
	if err != nil || len(got) != 2 || got[0] == got[1] || !reflect.DeepEqual(got[0], got[1]) {
		t.Fatal("duplicate source rows collapsed", err)
	}
}

func TestWAPLayoutUserTextAndEmptyBranches(t *testing.T) {
	row := layoutUserDatasetRow()
	row.Cells["nickname"] = append(legacy.TextFromString("&/[a]'<>\u3000"), 0xd800, 0)
	row.Cells["city"] = legacy.TextFromString("[city]")
	row.Cells["remark"] = legacy.TextFromString("[ubb]")
	for _, name := range strings.Fields("sex age regtime lastlogintime endtime sessiontimeout mybankmoney mybanktime dtimes zoneCount bbsCount bbsReCount actionTime actionState TJCount") {
		row.Cells[name] = &WAPCountDBNull{}
	}
	got, err := MapWAPLayoutUserList(NewWAPCounterDataset([]*WAPCounterRow{row}))
	if err != nil || len(got) != 1 {
		t.Fatal(err)
	}
	m := got[0]
	wantNick := append(legacy.TextFromString("\uff06\uff5c\uff3ba\uff3d\u2019\u300a\u300b\u7a7a\u683c"), 0xd800, 0)
	if !slices.Equal(m.Nickname, wantNick) || m.City.String() != "city" || m.Remark.String() != "\uff3bubb\uff3d" || m.ActionState.String() != "0" {
		t.Fatal("original text getter/replacement semantics differ", m.Nickname, m.City, m.Remark, m.ActionState)
	}
	if m.EndTime.Year() != 1 || m.ActionTime.Year() != 1 || m.ZoneCount != 0 || m.BBSCount != 0 || m.TJCount != 0 || m.Sex != 0 {
		t.Fatal("optional defaults differ", m)
	}
}

func TestWAPLayoutUserDateCatchAndPartialFailure(t *testing.T) {
	for _, broken := range []string{"regtime", "lastlogintime", "endtime", "mybanktime", "actionTime", "money", "RMB", "TJCount"} {
		t.Run(broken, func(t *testing.T) {
			row := layoutUserDatasetRow()
			row.Cells[broken] = legacy.TextFromString("bad")
			var partial *WAPLayoutUserModel
			var reads []string
			got, err := MapWAPLayoutUserDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPLayoutUserDatasetOptions{
				Formatting: WAPBBSListFormattingZhCN(), NewModel: func(m *WAPLayoutUserModel) { partial = m },
				Observe: func(e *WAPBBSListDatasetEvent) error {
					if e.Stage == "cell" {
						reads = append(reads, e.Name)
					}
					return nil
				},
			})
			caught := broken == "regtime" || broken == "lastlogintime"
			if caught != (err == nil) || (!caught && got != nil) || partial == nil {
				t.Fatal("catch scope differs", got, err)
			}
			if broken == "regtime" && (slices.Contains(reads, "lastlogintime") || partial.LastLoginTime.Year() != 1) {
				t.Fatal("bad first date must skip second date")
			}
			if broken == "lastlogintime" && (partial.RegTime.Year() != 2026 || partial.LastLoginTime.Year() != 1) {
				t.Fatal("second date failure erased first date")
			}
			if broken == "TJCount" && partial.BBSCount != 14 {
				t.Fatal("late error erased reached model fields")
			}
		})
	}
	row := layoutUserDatasetRow()
	row.Cells["regtime"] = legacy.TextFromString("not-yet-qualified-date")
	if got, err := MapWAPLayoutUserList(NewWAPCounterDataset([]*WAPCounterRow{row})); got != nil || !errors.Is(err, legacy.ErrCLRVisitFormatPending) {
		t.Fatal("unimplemented date domain was swallowed as native exception", err)
	}
	delete(row.Cells, "regtime")
	if got, err := MapWAPLayoutUserList(NewWAPCounterDataset([]*WAPCounterRow{row})); err != nil || len(got) != 1 {
		t.Fatal("source catch must include missing first date column", err)
	}
}

func TestWAPLayoutUserMissingColumnsAndShapes(t *testing.T) {
	for name := range layoutUserDatasetRow().Cells {
		t.Run(name, func(t *testing.T) {
			row := layoutUserDatasetRow()
			delete(row.Cells, name)
			got, err := MapWAPLayoutUserList(NewWAPCounterDataset([]*WAPCounterRow{row}))
			caught := name == "regtime" || name == "lastlogintime"
			if caught != (err == nil) || (!caught && got != nil) {
				t.Fatal("missing-column exception boundary differs", err)
			}
		})
	}
	for _, data := range []*WAPCounterDataset{nil, {Tables: &WAPCounterTables{}}, NewWAPCounterDataset(nil)} {
		if got, err := MapWAPLayoutUserList(data); err != nil || got != nil {
			t.Fatal(got, err)
		}
	}
	for _, data := range []*WAPCounterDataset{{}, {Tables: &WAPCounterTables{Values: []*WAPCounterTable{nil}}}, NewWAPCounterDataset([]*WAPCounterRow{nil})} {
		if got, err := MapWAPLayoutUserList(data); err == nil || got != nil {
			t.Fatal(got, err)
		}
	}
}
