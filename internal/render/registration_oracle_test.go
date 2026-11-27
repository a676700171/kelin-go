package render

import (
	"encoding/json"
	"os"
	"testing"
)

type registrationOracleCase struct {
	Ver           string `json:"ver"`
	Lang          string `json:"lang"`
	Info          string `json:"info"`
	IsClose       string `json:"isclose"`
	License       bool   `json:"license"`
	HTTPStart     string `json:"http_start"`
	SiteID        string `json:"siteid"`
	ClassID       string `json:"classid"`
	SID           string `json:"sid"`
	Username      string `json:"username"`
	Nickname      string `json:"nickname"`
	Password      string `json:"password"`
	Mobile        string `json:"mobile"`
	Sex           string `json:"sex"`
	Email         string `json:"email"`
	Code          string `json:"code"`
	RegCode       string `json:"regcode"`
	RegCodeUserID int64  `json:"regcode_userid"`
	MinimumLength int64  `json:"minimum_length"`
	Random        string `json:"random"`
	TJ            string `json:"tj"`
	Remark        string `json:"remark"`
	HTML          string `json:"html"`
}

func TestRegistrationRenderAgainstOriginalASPX(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_registration_render.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []registrationOracleCase `json:"cases"`
	}
	if err = json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Cases) != 600 {
		t.Fatalf("registration oracle case count=%d", len(oracle.Cases))
	}
	for i, c := range oracle.Cases {
		got := Registration(RegistrationPage{
			Ver: c.Ver, Lang: c.Lang, Info: c.Info, HTTPStart: c.HTTPStart, SiteID: c.SiteID, ClassID: c.ClassID, SID: c.SID,
			R: c.Random, TJ: c.TJ, Username: c.Username, Nickname: c.Nickname, Password: c.Password, Mobile: c.Mobile,
			Sex: c.Sex, Email: c.Email, Code: c.Code, RegCode: c.RegCode, IsClose: c.IsClose, Remark: c.Remark,
			MinimumLength: "2", SMSOrder: "REG", SMSOrderID: 7, RegCodeUserID: c.RegCodeUserID, UserID: 1001,
			RecentNames: []string{"abcdefgh", "short"}, LicenseVisible: c.License, CheckIPTime: "30", CheckCodeInfo: "2345",
			SiteName: "测试站", EmailInfo: "MAIL-STUB", EmailAttempted: true,
		})
		if got != c.HTML {
			t.Fatalf("case %d ver=%q lang=%q info=%q close=%q license=%t mismatch: got_len=%d want_len=%d", i, c.Ver, c.Lang, c.Info, c.IsClose, c.License, len(got), len(c.HTML))
		}
	}
}
