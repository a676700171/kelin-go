package httpapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeHomepageVIPCapturedDisplay struct {
	ReadOnly bool `json:"read_only"`
	Class    struct {
		UserID, ClassID, TypeID      int64
		Introduce, TypePath, SiteImg string
		DownTip                      *string
		SiteList                     int64
	} `json:"class"`
	Children []json.RawMessage `json:"children"`
	WML      []struct {
		ID, UserID, IsCheck int64
		BookContent         string `json:"book_content"`
		BookContent2        string `json:"book_content2"`
		BookContent2Hex     string `json:"book_content2_hex"`
	} `json:"wml"`
	Changed  bool `json:"schema_or_data_changed"`
	Executed bool `json:"page_executed"`
}

func nativeHomepageVIPReadCapturedDisplay(t *testing.T) nativeHomepageVIPCapturedDisplay {
	t.Helper()
	raw, err := os.ReadFile("testdata/native_homepage_vip_current_20261119.json")
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(raw)
	if strings.ToUpper(hex.EncodeToString(hash[:])) != "02A54CC016101B096C2E8563208758C881E3926CF48EA188892798CF99F58233" {
		t.Fatal("actual read-only VIP capture changed")
	}
	var captured nativeHomepageVIPCapturedDisplay
	if err := json.Unmarshal(raw, &captured); err != nil {
		t.Fatal(err)
	}
	if !captured.ReadOnly || captured.Changed || captured.Executed || captured.Class.UserID != 1000 ||
		captured.Class.ClassID != 910 || captured.Class.TypeID != 25 || captured.Class.TypePath != "null/index.aspx" ||
		captured.Class.Introduce != "[getwml=311]" || captured.Class.DownTip != nil || captured.Class.SiteList != 0 ||
		captured.Class.SiteImg != "NetImages/no.gif" || len(captured.Children) != 0 || len(captured.WML) != 1 ||
		captured.WML[0].ID != 311 || captured.WML[0].UserID != 1000 || captured.WML[0].IsCheck != 0 || captured.WML[0].BookContent != "" {
		t.Fatal("actual VIP class/WML scope differs")
	}
	decoded, err := hex.DecodeString(captured.WML[0].BookContent2Hex)
	if err != nil || !bytes.Equal(decoded, []byte(captured.WML[0].BookContent2)) {
		t.Fatal("actual WML311 UTF-8/HEX bytes differ")
	}
	return captured
}

type nativeHomepageVIPCapturedWML struct {
	t       *testing.T
	content string
	calls   int
}

func (r *nativeHomepageVIPCapturedWML) ReadNativeHomepageWML(ctx context.Context, siteID, id int64, ver string) (string, error) {
	if ctx == nil || siteID != 1000 || id != 311 || ver != "3" {
		r.t.Fatal("original HTML WML selection or same-site identity changed")
	}
	r.calls++
	return r.content, nil
}

func TestNativeHomepageVIPCapturedWML311KeepsOriginalFontsAndPendingPurchases(t *testing.T) {
	captured := nativeHomepageVIPReadCapturedDisplay(t)
	page := nativeHomepageTestPage()
	page.context.ClassID = "910"
	page.display.Ver = legacy.TextFromString("3")
	reader := &nativeHomepageVIPCapturedWML{t: t, content: captured.WML[0].BookContent2}
	service := NativeHomepageService{HTTPStart: "/", WML: reader}
	expanded, err := service.expandWML(context.Background(), page, captured.Class.Introduce, map[int64]bool{}, 0)
	if err != nil || expanded != captured.WML[0].BookContent2 || reader.calls != 1 {
		t.Fatal("captured WML311 did not expand exactly once", err)
	}
	class := auth.ClassInfo{UserID: 1000, ClassID: 910, Name: "VIP", TypePath: captured.Class.TypePath,
		Introduce: expanded, SiteImg: captured.Class.SiteImg, SiteList: captured.Class.SiteList}
	content, err := service.contentContext(context.Background(), page, class, nil)
	if err != nil {
		t.Fatal("captured original VIP font body still fails complete display definition", err)
	}
	var out bytes.Buffer
	if err := frontend.RenderHomepage(&out, frontend.HomepageView{PageContext: page.context, Outcome: frontend.HomepageReady, Title: class.Name, Content: content}); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	for _, color := range []string{"#821e78", "#0080ff", "#fb7299", "#ff4500"} {
		if strings.Count(body, `<font color="`+color+`">`) != 2 {
			t.Fatalf("original color/order/tag changed: %s", color)
		}
	}
	for _, price := range []string{"\uffe55", "\uffe58", "\uffe512", "\uffe515"} {
		if !strings.Contains(body, price) {
			t.Fatalf("original VIP price missing: %s", price)
		}
	}
	if strings.Contains(body, ".aspx") || strings.Contains(body, "togroupbuy.html") || strings.Count(body, `class="native-module-pending"`) != 4 {
		t.Fatal("unregistered purchases became active or original pending controls disappeared")
	}
}

func TestNativeHomepageVIPCapturedNullDownTipAndNoChildrenStayEmpty(t *testing.T) {
	captured := nativeHomepageVIPReadCapturedDisplay(t)
	page := nativeHomepageTestPage()
	page.context.ClassID = "910"
	service := NativeHomepageService{HTTPStart: "/"}
	down, err := service.expandWML(context.Background(), page, "", map[int64]bool{}, 0)
	if err != nil || down != "" {
		t.Fatal("SQL NULL downTip was reclassified as a dependency failure", err)
	}
	content, err := service.contentContext(context.Background(), page, auth.ClassInfo{UserID: 1000, ClassID: 910,
		Name: "VIP", Introduce: captured.WML[0].BookContent2, DownTip: down, SiteList: 0, SiteImg: captured.Class.SiteImg}, nil)
	if err != nil || len(content.Lists["children"]) != 0 || len(content.Lists["member"]) != 0 {
		t.Fatal("captured empty children/member/downtip created synthetic page content", err)
	}
}

func TestNativeHomepageOriginalColorFontRejectsLateUnsafeAttributesAtomically(t *testing.T) {
	for _, invalid := range []string{
		`<font>bad</font>`, `<font color="red">bad</font>`, `<font color="#fff">bad</font>`,
		`<font color="javascript:evil">bad</font>`, `<font color="#821e78" color="#0080ff">bad</font>`,
		`<font color="#821e78" onclick="evil()">bad</font>`, `<font color="#821e78" style="display:none">bad</font>`,
		`<font color="#821e78" face="Arial">bad</font>`, `<font x:color="#821e78">bad</font>`,
		`<font color="#821e78" data-native-slot="footer">bad</font>`,
	} {
		source := `<p>first</p><font color="#821e78">original</font>` + invalid
		content, err := (NativeHomepageService{HTTPStart: "/"}).content(nativeHomepageTestPage(), auth.ClassInfo{UserID: 1000, Name: "Actual", Introduce: source}, nil)
		if !errors.Is(err, ErrNativeHomepagePending) || content != nil {
			t.Fatalf("late unsafe color font emitted a partial definition: %s / %v", invalid, err)
		}
	}
}

func TestNativeHomepageOriginalColorFontPreservesEscapingAndUnrelatedGates(t *testing.T) {
	page := nativeHomepageTestPage()
	content, err := (NativeHomepageService{HTTPStart: "/"}).content(page,
		auth.ClassInfo{UserID: 1000, Name: "Actual", Introduce: `<font color="#Ab12Cd">&lt;member&gt;&amp;</font>`}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := frontend.RenderHomepage(&out, frontend.HomepageView{PageContext: page.context, Outcome: frontend.HomepageReady, Title: "Actual", Content: content}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `<font color="#Ab12Cd">&lt;member&gt;&amp;</font>`) {
		t.Fatal("source color spelling or typed text escaping changed")
	}
	for _, source := range []string{`<script>alert(1)</script>`, `<svg><text>x</text></svg>`, `<div onclick="evil()">x</div>`, `[count]`, `{{.Context}}`, `<% code %>`} {
		content, err := (NativeHomepageService{HTTPStart: "/"}).content(page, auth.ClassInfo{UserID: 1000, Name: "Actual", Introduce: source}, nil)
		if !errors.Is(err, ErrNativeHomepagePending) || content != nil {
			t.Fatal("unrelated executable/dynamic gate changed", source, err)
		}
	}
}
