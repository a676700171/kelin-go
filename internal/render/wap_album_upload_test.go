package render

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type albumUploadRenderFixture struct {
	*bookLockRenderFixture
	s *auth.WAPAlbumUploadState
	p WAPAlbumUploadRenderSteps
}

func newAlbumUploadRenderFixture(ver string, reference bool, web string) *albumUploadRenderFixture {
	x := legacy.TextFromString
	b := newBookLockRenderFixture(ver, "", "", web)
	b.output = x("")
	s := auth.NewWAPAlbumUploadState(x("instance"), x("7"))
	s.WAPLoadBodyState = b.s.WAPLoadBodyState
	s.HTTPStart, s.SiteID, s.ClassID, s.SmallTypeID = x("/root/"), x("10"), x("20"), x("3")
	s.SID, s.SID1, s.CS, s.Lang, s.MyUA = x("SID"), x("BASE"), x("utf-8"), x("0"), x("UA")
	s.WAPLoadBodyState.Width = x("240")
	s.Title, s.Content, s.Width, s.Height = x("TITLE"), x("CONTENT"), x("120"), x("80")
	s.ERROR, s.Num = x("ERR"), 2
	s.Site = &auth.WAPUserModel{IsCheck: 1, SiteSpace: 9, MySpace: 13, MaxFileSize: 17, UpFileType: x("jpg|png")}
	s.Subjects = []*auth.WAPMyAlbumSubject{{ID: 31, Name: x("SUB1")}, {ID: 32, Name: x("SUB2")}}
	s.Classes = []*auth.WAPClassModel{{ClassID: 41, Name: x("CLASS1")}, {ClassID: 42, Name: x("CLASS2")}}
	f := &albumUploadRenderFixture{bookLockRenderFixture: b, s: s}
	f.p = WAPAlbumUploadRenderSteps{
		WAPBookLockRenderSteps: b.p, ReferenceTemplate: reference,
		SiteText: func(model any, key string) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{"site-text", []legacy.Text{x(key)}})
			m, ok := model.(*auth.WAPUserModel)
			if !ok || m == nil {
				return nil, &WAPPersonalRenderError{"System.NullReferenceException"}
			}
			if key != "UpFileType" {
				return nil, errors.New("unexpected site text key")
			}
			return slices.Clone(m.UpFileType), nil
		},
		SiteNumber: func(model any, key string) (int64, error) {
			b.events = append(b.events, bookLockRenderEvent{"site-number", []legacy.Text{x(key)}})
			m, ok := model.(*auth.WAPUserModel)
			if !ok || m == nil {
				return 0, &WAPPersonalRenderError{"System.NullReferenceException"}
			}
			switch key {
			case "isCheck":
				return m.IsCheck, nil
			case "sitespace":
				return m.SiteSpace, nil
			case "myspace":
				return m.MySpace, nil
			case "MaxFileSize":
				return m.MaxFileSize, nil
			}
			return 0, errors.New("unexpected site number key")
		},
		GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{Stage: "vs"})
			return x("VS"), nil
		},
	}
	f.p.GetLang = func(v legacy.Text) (legacy.Text, error) {
		b.events = append(b.events, bookLockRenderEvent{"lang", []legacy.Text{slices.Clone(v)}})
		return x(strings.Split(v.String(), "|")[0]), nil
	}
	f.p.Top = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		b.events = append(b.events, bookLockRenderEvent{"top", []legacy.Text{slices.Clone(v)}})
		return x("TOP"), nil
	}
	return f
}

func (f *albumUploadRenderFixture) stages() []string {
	stages := make([]string, len(f.events))
	for i, event := range f.events {
		stages[i] = event.Stage
	}
	return stages
}

// Literal transcriptions of F and S ASPX output, not renderer-shaped generators.
const albumUploadFirstWML = "<p>ERR<a href=\"/root/album/admin_wapadd.aspx?action=class&amp;siteid=10&amp;classid=20&amp;smalltypeid=3&amp;sid=BASE-2-utf-8-0-UA-240\">\u8fdb\u5165WAP2.0\u754c\u9762\u4e0a\u4f20</a><br/>" +
	"<a href=\"/root/album/albumlist.aspx?siteid=10&amp;classid=20&amp;smalltypeid=3&amp;sid=SID\">\u8fd4\u56de\u5217\u8868</a><br/></p>"
const albumUploadSecondWML = "<p>ERR<a href=\"/root/album/admin_wapadd.aspx?action=class&amp;siteid=10&amp;classid=20&amp;smalltypeid=3&amp;sid=BASE-2-utf-8-0-UA-240\">\u8fdb\u5165WAP2.0\u754c\u9762\u4e0a\u4f20</a><br/>" +
	"<a href=\"/root/album/albumlist.aspx?siteid=10&amp;classid=20&amp;smalltypeid=3\">\u8fd4\u56de\u5217\u8868</a><br/></p>"

const albumUploadPostStart = "<form name=\"gt\" action=\"/root/album/admin_WAPadd.aspx\" enctype=\"multipart/form-data\" method=\"post\">"
const albumUploadSizes = "\u56fe\u5bbd:<input type=\"text\" name=\"swidth\" size=\"5\" value=\"120\"/>\u56fe\u9ad8:<input type=\"text\" name=\"sheight\" size=\"5\" value=\"80\"/><br/>" +
	"(\u4e0d\u7f29\u653e,\u8bf7\u7559\u7a7a,\u53ea\u8f93\u5165\u5bbd\u6216\u9ad8,\u4e0d\u53d8\u578b)<br/>"
const albumUploadSubjectOptions = "<option value=\"3\">3</option><option value=\"0\">0_\u9ed8\u8ba4</option><option value=\"31\">31_SUB1</option><option value=\"32\">32_SUB2</option></select><br/>"
const albumUploadClassOptions = "<option value=\"20\">20</option><option value=\"0\">0_\u9ed8\u8ba4</option><option value=\"41\">41_CLASS1</option><option value=\"42\">42_CLASS2</option></select><br/>"
const albumUploadHiddenOptions = "<option value=\"0\">0_\u662f</option><option value=\"1\">1_\u5426</option>"
const albumUploadFiles = "---\u76f8\u72471---<br/><input type=\"file\" name=\"book_file\" value=\"\"/><br/>---\u76f8\u72472---<br/><input type=\"file\" name=\"book_file\" value=\"\"/><br/>"
const albumUploadPostFields = "<input type=\"hidden\" name=\"action\" value=\"gomod\"/><input type=\"hidden\" name=\"classid\" value=\"20\"/><input type=\"hidden\" name=\"siteid\" value=\"10\"/>" +
	"<input type=\"hidden\" name=\"num\" value=\"2\"/><input type=\"hidden\" name=\"sid\" value=\"SID\"/>"

const albumUploadFirstHTMLForm = "<div class=\"title\"><form name=\"g1\" action=\"/root/album/admin_WAPadd.aspx\" method=\"get\">\u4e0a\u4f20\u6570\u91cf <input type=\"text\" name=\"num\" value=\"2\" size=\"2\"/>" +
	"<input type=\"hidden\" name=\"action\" value=\"go\"/><input type=\"hidden\"  name=\"classid\" value=\"20\"/><input type=\"hidden\"  name=\"siteid\" value=\"10\"/>" +
	"<input type=\"hidden\"  name=\"smalltypeid\" value=\"3\"/><input type=\"hidden\"  name=\"sid\" value=\"SID\"/> <input type=\"submit\"  name=\"bt\" value=\"\u786e\u5b9a\"/></form></div><div class=\"content\">" +
	albumUploadPostStart + "\u6807\u9898*:<input type=\"text\" name=\"book_title\" value=\"TITLE\"/><br/>\u76f8\u7247\u4ecb\u7ecd*:<br/><textarea name=\"book_content\" rows=\"3\" cols=\"20\">CONTENT</textarea><br/>" +
	albumUploadSizes + "\u6211\u7684\u5206\u7c7b*:<select name=\"smalltypeid\">" + albumUploadSubjectOptions + "\u7cfb\u7edf\u5206\u7c7b*:<select name=\"toclassid\">" + albumUploadClassOptions +
	"\u516c\u5f00*:<select name=\"ishidden\" value=\"0\">" + albumUploadHiddenOptions + "</select><br/>" + albumUploadFiles + albumUploadPostFields +
	"<input type=\"submit\"  name=\"bt\" value=\"\u4e0a\u4f20\"/></form></div>"
const albumUploadFirstHTMLFooter = "<div class=\"mylink\"><a href=\"/root/album/albumlist.aspx?siteid=10&amp;classid=20&amp;smalltypeid=3&amp;sid=SID\">\u8fd4\u56de\u5217\u8868</a>VS</div>"
const albumUploadFirstHTMLWEBFooter = "<div class=\"mylink\"><a href=\"/root/album/albumlist.aspx?siteid=10&amp;classid=20&amp;smalltypeid=3&amp;sid=SID\">\u8fd4\u56de\u5217\u8868</a></div>"
const albumUploadFirstHTML = "<div class=\"title\">\u4e0a\u4f20\u76f8\u7247</div><div class=\"tip\">ERR</div>" + albumUploadFirstHTMLForm + albumUploadFirstHTMLFooter

const albumUploadSecondHTMLForm = "<div class=\"subtitle\">\u4e0a\u4f20\u76f8\u7247</div><div class=\"content\"><form name=\"g1\" action=\"/root/album/admin_WAPadd.aspx\" method=\"get\">\u4e0a\u4f20\u6570\u91cf <input type=\"text\" name=\"num\" value=\"2\" size=\"2\"/>" +
	"<input type=\"hidden\" name=\"action\" value=\"go\"/><input type=\"hidden\"  name=\"classid\" value=\"20\"/><input type=\"hidden\"  name=\"siteid\" value=\"10\"/>" +
	"<input type=\"hidden\"  name=\"smalltypeid\" value=\"3\"/><input type=\"hidden\"  name=\"sid\" value=\"SID\"/> <input type=\"submit\"  name=\"bt\" value=\"\u786e\u5b9a\"/></form><br/>" +
	albumUploadPostStart + "\u6807\u9898*:<br/><input type=\"text\" name=\"book_title\" class=\"txt\" value=\"TITLE\"/><br/>\u76f8\u7247\u4ecb\u7ecd*:<br/><textarea name=\"book_content\" rows=\"5\" style=\"width:100%\">CONTENT</textarea><br/>" +
	albumUploadSizes + "\u6211\u7684\u5206\u7c7b*:<select name=\"smalltypeid\" class=\"KL_select\">" + albumUploadSubjectOptions + "\u7cfb\u7edf\u5206\u7c7b*:<select name=\"toclassid\" class=\"KL_select\">" + albumUploadClassOptions +
	"\u516c\u5f00*:<select name=\"ishidden\" class=\"KL_select\">" + albumUploadHiddenOptions + "</select> \u3010\u7528\u4e8e\u8bba\u575b\u6392\u7248\u5185\u5bb9\u53ef\u9009\uff1a\u5426\u3011<br/>" + albumUploadFiles + albumUploadPostFields +
	"<input type=\"submit\"  name=\"bt\" class=\"btn\" value=\"\u4e0a\u4f20\"/></form></div>"
const albumUploadSecondHTMLFooter = "<div class=\"btBox\"><div class=\"bt1\"><a href=\"/root/album/albumlist.aspx?siteid=10&amp;classid=20&amp;smalltypeid=3\">\u8fd4\u56de\u5217\u8868</a></div></div>"
const albumUploadSecondHTML = "<div class=\"tip\">ERR</div>" + albumUploadSecondHTMLForm + albumUploadSecondHTMLFooter
const albumUploadCopyScript = "<input id=\"copy_content\" type=\"text\" value=\"\"  style=\"position: absolute;top: 0;left: 0;opacity: 0;z-index: -10;\"/>" +
	"<script type=\"text/javascript\">function copyContent(ElementObj){var clickContent = ElementObj;  var inputElement =  document.getElementById(\"copy_content\");" +
	"inputElement.value = clickContent;inputElement.select();document.execCommand(\"Copy\");alert('\u5df2\u590d\u5236'); }</script>"

func TestWAPAlbumUploadRenderCompleteTemplates(t *testing.T) {
	for _, tc := range []struct {
		name, ver string
		reference bool
		want      string
	}{
		{"first-wml", "1", false, albumUploadFirstWML},
		{"second-wml", "1", true, albumUploadSecondWML},
		{"first-html", "2", false, albumUploadFirstHTML},
		{"second-html", "2", true, albumUploadSecondHTML},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAlbumUploadRenderFixture(tc.ver, tc.reference, "")
			ended, err := RenderWAPAlbumUpload(f.s, f.p)
			if err != nil || ended || !slices.Equal(*f.s.HTML, legacy.TextFromString(tc.want)) || f.output.String() != "TOP"+tc.want+"DOWN" {
				t.Fatalf("original full template differs: ended=%v err=%v\nbody=%s\nwant=%s", ended, err, f.s.HTML.String(), tc.want)
			}
			stages := f.stages()
			if !slices.Equal(stages[:4], []string{"response", "lang", "top", "write"}) || !slices.Equal(stages[len(stages)-5:], []string{"response", "write", "response", "down", "write"}) || slices.Contains(stages, "convert") {
				t.Fatal("raw Write / chrome receiver order differs", stages)
			}
			if f.events[1].Values[0].String() != "\u4e0a\u4f20\u76f8\u7247|\u4e0a\u4f20\u76f8\u7247|content add" || slices.Contains(stages, "web") != (tc.ver != "1") || slices.Contains(stages, "vs") != (tc.ver != "1" && !tc.reference) {
				t.Fatal("source language or lazy WEB/GetVS branch differs", stages)
			}
		})
	}
}

func TestWAPAlbumUploadRenderInfoBranches(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		info, body string
		keys       []string
	}{
		{"EXTERR", "<b>\u4e0a\u4f20\u6587\u4ef6\u683c\u5f0f\u9519\u8bef\uff0c\u53ea\u5141\u8bb8\u4e0a\u4f20\uff1ajpg|png</b><br/>", []string{"UpFileType"}},
		{"NOTSPACE", "<b>\u7f51\u7ad9\u603b\u7a7a\u95f4\u5df2\u7ecf\u5927\u4e8e\u7cfb\u7edf\u5206\u914d\u7ed9\u6b64\u7f51\u7ad9\u7684\u6700\u5927\u7a7a\u95f4\u4e86\uff0c\u7f51\u7ad9\u7a7a\u95f4\uff1a9M\uff1b\u6b64\u7f51\u7ad9\u5df2\u4f7f\u7528\uff1a13KB</b><br/>", []string{"sitespace", "myspace"}},
		{"MAXFILE", "<b>\u4f60\u4e0a\u4f20\u7684\u5355\u4e2a\u6587\u4ef6\u603b\u5927\u5c0f\u8d85\u51fa\u4e86\u6700\u5927\u9650\u523617KB</b><br/>", []string{"MaxFileSize"}},
		{"NULL", "<b>\u6807\u9898\u4e0d\u80fd\u5c0f\u4e8e2\u4e2a\u5b57\u7b26\uff01</b><br/>", nil},
		{"ERR_FORMAT", "<b>\u53d6\u5230\u975e\u6cd5\u503c:\u201c$$(\u201d\u8bf7\u66f4\u6362\u624b\u673a\u6d4f\u89c8\u5668\u6216\u91cd\u65b0\u7f16\u8f91\uff01</b><br/>", nil},
		{"LOCK", "<b>\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u8d34\u89c4\u5219\uff01</b><br/>", nil},
	} {
		for _, reference := range []bool{false, true} {
			t.Run(tc.info+"/"+strconv.FormatBool(reference), func(t *testing.T) {
				f := newAlbumUploadRenderFixture("2", reference, "")
				f.s.INFO = x(tc.info)
				body := tc.body
				if reference && tc.info == "LOCK" {
					body = strings.Replace(body, "\u8d34", "\u5e16", 1)
				}
				prefix := "<div class=\"title\">\u4e0a\u4f20\u76f8\u7247</div><div class=\"tip\">ERR" + body + "</div>"
				if reference {
					prefix = "<div class=\"tip\">ERR</div><div class=\"tip\">" + body + "</div>"
				}
				if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err != nil || !strings.HasPrefix(f.s.HTML.String(), prefix) {
					t.Fatal("INFO output differs", ended, err, f.s.HTML.String())
				}
				var keys []string
				for _, event := range f.events {
					if event.Stage == "site-text" || event.Stage == "site-number" {
						keys = append(keys, event.Values[0].String())
					}
				}
				if !slices.Equal(keys, tc.keys) {
					t.Fatal("site read order differs", keys, tc.keys)
				}
			})
		}
	}
	for _, reference := range []bool{false, true} {
		for _, info := range []legacy.Text{nil, x(""), x("ok"), x("unknown")} {
			f := newAlbumUploadRenderFixture("2", reference, "")
			f.s.INFO, f.s.Site, f.p.SiteText, f.p.SiteNumber = info, nil, nil, nil
			if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err != nil || slices.Contains(f.stages(), "site-number") || strings.Count(f.s.HTML.String(), "class=\"tip\"") != 1 {
				t.Fatal("unknown/null INFO must not read site", ended, err)
			}
		}
		for _, check := range []int64{0, 1, 2, -1} {
			f := newAlbumUploadRenderFixture("2", reference, "")
			f.s.INFO, f.s.Site.(*auth.WAPUserModel).IsCheck = x("OK"), check
			if _, err := RenderWAPAlbumUpload(f.s, f.p); err != nil || strings.Contains(f.s.HTML.String(), "\u5ba1\u6838\u540e\u663e\u793a") != (check == 1) {
				t.Fatal("isCheck must compare exactly with 1", check, err)
			}
		}
	}
}

func TestWAPAlbumUploadRenderOriginalOptionalValues(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		for _, value := range []legacy.Text{nil, x("")} {
			f := newAlbumUploadRenderFixture("2", reference, "")
			f.s.ERROR = value
			if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err != nil {
				t.Fatal(ended, err)
			}
			wantTips := 1
			if reference && value != nil {
				wantTips = 0
			}
			if strings.Count(f.s.HTML.String(), "<div class=\"tip\"></div>") != wantTips {
				t.Fatal("null and empty ERROR compare differently in S", reference, value)
			}
		}
		f := newAlbumUploadRenderFixture("2", reference, "")
		f.p.GetLang = nil
		want := albumUploadSecondHTML
		if !reference {
			want = albumUploadFirstHTML
		}
		if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err != nil || f.output.String() != "TOP"+want+"DOWN" {
			t.Fatal("original GetLang fallback differs", ended, err)
		}
	}
	f := newAlbumUploadRenderFixture("2", false, "")
	f.s.INFO, f.s.FileImages = x("OK"), nil
	f.p.Trim = func(legacy.Text) (legacy.Text, error) {
		t.Fatal("F must not Split or Trim image URLs")
		return nil, nil
	}
	want := "<div class=\"title\">\u4e0a\u4f20\u76f8\u7247</div><div class=\"tip\">ERR<b>\u4e0a\u4f20\u6210\u529f\uff01</b> <b>\u5ba1\u6838\u540e\u663e\u793a\uff01</b> " +
		"<br/><a href=\"/root/album/albumlist.aspx?siteid=10&amp;classid=20&amp;smalltypeid=3&amp;sid=SID\">\u8fd4\u56de</a></div>" + albumUploadFirstHTMLForm + albumUploadFirstHTMLFooter
	if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err != nil || f.output.String() != "TOP"+want+"DOWN" {
		t.Fatal("F success transcript differs", ended, err)
	}
	f = newAlbumUploadRenderFixture("1", false, "")
	f.p.Response = nil
	f.p.Write = func(v legacy.Text) error { f.output = append(f.output, v...); return nil }
	if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err != nil || f.output.String() != "TOP"+albumUploadFirstWML+"DOWN" {
		t.Fatal("direct Write fallback differs", ended, err)
	}
}

func TestWAPAlbumUploadRenderCopyImages(t *testing.T) {
	x := legacy.TextFromString
	f := newAlbumUploadRenderFixture("2", true, "")
	f.s.INFO, f.s.FileImages = x("OK"), append(x("| \t\r\n| one.jpg ||\u00a0|"), 0xd800, '|')
	var trimmed []legacy.Text
	f.p.Trim = func(v legacy.Text) (legacy.Text, error) {
		trimmed = append(trimmed, slices.Clone(v))
		return auth.TrimWAPVersionAuto(v)
	}
	if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err != nil {
		t.Fatal(ended, err)
	}
	want := bookReplyRenderConcat(x("<div class=\"tip\">ERR</div><div class=\"tip\"><b>\u4e0a\u4f20\u6210\u529f\uff01\u56fe\u7247\u5730\u5740\uff1a</b><br/><br/> "),
		x("<input type='text' value='/album/ one.jpg ' style='width:180px'>&nbsp;&nbsp;<span onclick=\"copyContent('/album/ one.jpg ');\" >\u70b9\u51fb\u590d\u5236</span><br/><br/>"),
		x("<input type='text' value='/album/"), legacy.Text{0xd800}, x("' style='width:180px'>&nbsp;&nbsp;<span onclick=\"copyContent('/album/"), legacy.Text{0xd800}, x("');\" >\u70b9\u51fb\u590d\u5236</span><br/><br/>"),
		x(albumUploadCopyScript+"<b>\u5ba1\u6838\u540e\u663e\u793a\uff01</b>  <a class=\"urlbtn\" href=\"/root/album/albumlist.aspx?siteid=10&amp;classid=20&amp;smalltypeid=3\">\u8fd4\u56de</a></div>"+albumUploadSecondHTMLForm+albumUploadSecondHTMLFooter))
	if !slices.Equal(*f.s.HTML, want) || !slices.Equal(f.output, bookReplyRenderConcat(x("TOP"), want, x("DOWN"))) {
		t.Fatal("original copy URL whitespace/raw UTF16/script differs")
	}
	if len(trimmed) != 7 || trimmed[0] == nil || len(trimmed[0]) != 0 || !slices.Equal(trimmed[2], x(" one.jpg ")) || !slices.Equal(trimmed[5], legacy.Text{0xd800}) || trimmed[6] == nil {
		t.Fatal("Split must retain leading/interior/trailing empty items", trimmed)
	}
	for _, value := range []legacy.Text{x(""), x("|| \t|"), nil} {
		f := newAlbumUploadRenderFixture("2", true, "")
		f.s.INFO, f.s.FileImages = x("OK"), value
		ended, err := RenderWAPAlbumUpload(f.s, f.p)
		if value == nil {
			if ended || err == nil || err.Error() != "System.NullReferenceException" || f.output.String() != "TOP" || slices.Contains(f.stages(), "site-number") {
				t.Fatal("null Split must fail before site read/body Write", ended, err)
			}
		} else if ended || err != nil || !strings.Contains(f.s.HTML.String(), albumUploadCopyScript) || strings.Contains(f.s.HTML.String(), "style='width:180px'") {
			t.Fatal("empty images retain copy script", ended, err)
		}
	}
}

func TestWAPAlbumUploadRenderWEBReplacement(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		f := newAlbumUploadRenderFixture("2", reference, "PREFIX[view]/[view]SUFFIX")
		wantBody := albumUploadSecondHTML
		if !reference {
			wantBody = "<div class=\"title\">\u4e0a\u4f20\u76f8\u7247</div><div class=\"tip\">ERR</div>" + albumUploadFirstHTMLForm + albumUploadFirstHTMLWEBFooter
		}
		want := "C[PREFIX" + wantBody + "/" + wantBody + "SUFFIX]"
		if ended, err := RenderWAPAlbumUpload(f.s, f.p); !ended || err != nil || f.output.String() != want || !slices.Equal(*f.s.HTML, x(wantBody)) {
			t.Fatal("WEB must replace complete body including footer then Convert", ended, err, f.output.String())
		}
		stages := f.stages()
		wantTail := []string{"web", "lang", "response", "clear", "response", "convert", "write", "response", "end"}
		if !slices.Equal(stages[len(stages)-9:], wantTail) {
			t.Fatal("WEB/footer/Clear/Convert/End order differs", stages)
		}
		if slices.Contains(stages, "vs") || slices.Contains(stages, "down") || strings.Contains(f.output.String(), "TOP") {
			t.Fatal("WEB branch must omit GetVS/Down and clear Top")
		}
		f = newAlbumUploadRenderFixture("2", reference, "NO-SLOT")
		if ended, err := RenderWAPAlbumUpload(f.s, f.p); !ended || err != nil || f.output.String() != "C[NO-SLOT]" {
			t.Fatal("missing slot is not an error", ended, err)
		}
		f = newAlbumUploadRenderFixture("2", reference, "")
		f.web = nil
		if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err == nil || err.Error() != "System.NullReferenceException" || !slices.Contains(f.stages(), "clear") || f.output == nil || len(f.output) != 0 || slices.Contains(f.stages(), "convert") {
			t.Fatal("null WEB Replace fails after Clear", ended, err, f.stages())
		}
	}
}

func TestWAPAlbumUploadRenderNumbersAndLists(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		for _, n := range []int32{-7, 0, 1, 2, 11} {
			f := newAlbumUploadRenderFixture("2", reference, "")
			f.s.Num = n
			if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err != nil {
				t.Fatal(ended, err)
			}
			count := int(n)
			if count < 0 {
				count = 0
			}
			body := f.s.HTML.String()
			if strings.Count(body, "type=\"file\" name=\"book_file\"") != count || strings.Count(body, "name=\"num\" value=\""+strconv.FormatInt(int64(n), 10)+"\"") != 2 {
				t.Fatal("Num must not be clamped to the write-chain limit", n, body)
			}
		}
		for _, nilLists := range []bool{false, true} {
			f := newAlbumUploadRenderFixture("2", reference, "")
			if nilLists {
				f.s.Subjects, f.s.Classes = nil, nil
			} else {
				f.s.Subjects, f.s.Classes = []*auth.WAPMyAlbumSubject{}, []*auth.WAPClassModel{}
			}
			if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err != nil || strings.Contains(f.s.HTML.String(), "SUB1") || strings.Count(f.s.HTML.String(), "<option value=\"0\">0_\u9ed8\u8ba4</option>") != 2 {
				t.Fatal("nil/empty lists omit only rows", ended, err)
			}
		}
		for _, subject := range []bool{false, true} {
			f := newAlbumUploadRenderFixture("2", reference, "")
			if subject {
				f.s.Subjects = []*auth.WAPMyAlbumSubject{nil}
			} else {
				f.s.Classes = []*auth.WAPClassModel{nil}
			}
			if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err == nil || err.Error() != "System.NullReferenceException" || f.output.String() != "TOP" || slices.Contains(f.stages(), "web") {
				t.Fatal("null row fails before body Write", ended, err)
			}
		}
		f := newAlbumUploadRenderFixture("2", reference, "")
		f.s.Subjects[0].ID, f.s.Classes[0].ClassID = math.MinInt64, math.MaxInt64
		if _, err := RenderWAPAlbumUpload(f.s, f.p); err != nil || !strings.Contains(f.s.HTML.String(), "<option value=\"-9223372036854775808\">-9223372036854775808_SUB1</option>") || !strings.Contains(f.s.HTML.String(), "<option value=\"9223372036854775807\">9223372036854775807_CLASS1</option>") {
			t.Fatal("original Int64 decimal formatting differs", err)
		}
		f = newAlbumUploadRenderFixture("1", reference, "")
		f.s.INFO, f.s.Site, f.s.Classes, f.s.Subjects, f.s.FileImages = x("OK"), nil, []*auth.WAPClassModel{nil}, []*auth.WAPMyAlbumSubject{nil}, nil
		f.p.WEB, f.p.GetVS, f.p.Convert, f.p.SiteNumber, f.p.SiteText = nil, nil, nil, nil, nil
		if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err != nil {
			t.Fatal("WML must not reach HTML dependencies", ended, err)
		}
	}
}

func TestWAPAlbumUploadRenderRawFieldsAndReceiverTiming(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		f := newAlbumUploadRenderFixture("2", reference, "")
		f.s.Title, f.s.Content, f.s.Subjects[0].Name, f.s.Classes[0].Name = append(x("TITLE<&"), 0xd800), append(x("CONTENT<&"), 0xdc00), legacy.Text{0xd801}, legacy.Text{0xdc01}
		if _, err := RenderWAPAlbumUpload(f.s, f.p); err != nil || !slices.Contains(*f.s.HTML, uint16(0xd800)) || !slices.Contains(*f.s.HTML, uint16(0xdc00)) || !slices.Contains(*f.s.HTML, uint16(0xd801)) || !slices.Contains(*f.s.HTML, uint16(0xdc01)) || strings.Contains(f.s.HTML.String(), "TITLE&lt;") {
			t.Fatal("fields must remain raw UTF16", err)
		}
	}
	t.Run("body-response-first", func(t *testing.T) {
		f := newAlbumUploadRenderFixture("2", false, "")
		response, calls := f.p.Response, 0
		f.p.Response = func() (func(legacy.Text) error, error) {
			calls++
			if calls == 2 {
				replacement := x("REPLACED")
				f.s.HTML = &replacement
			}
			return response()
		}
		if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err != nil || calls != 3 || f.output.String() != "TOPREPLACEDDOWN" {
			t.Fatal("Response must precede body snapshot", ended, err, calls, f.output.String())
		}
	})
	t.Run("append-receiver-first", func(t *testing.T) {
		f := newAlbumUploadRenderFixture("2", false, "")
		f.s.INFO = x("EXTERR")
		old, next := f.s.HTML, x("NEXT:")
		f.p.SiteText = func(any, string) (legacy.Text, error) { f.s.HTML = &next; return x("NEWTYPE"), nil }
		if _, err := RenderWAPAlbumUpload(f.s, f.p); err != nil || !strings.HasSuffix(old.String(), "<b>\u4e0a\u4f20\u6587\u4ef6\u683c\u5f0f\u9519\u8bef\uff0c\u53ea\u5141\u8bb8\u4e0a\u4f20\uff1aNEWTYPE</b><br/>") || !strings.HasPrefix(next.String(), "NEXT:</div>") {
			t.Fatal("Append receiver must be captured before site callback", err, old.String(), next.String())
		}
	})
	t.Run("late-info-link", func(t *testing.T) {
		f := newAlbumUploadRenderFixture("2", false, "")
		f.s.INFO = x("OK")
		f.p.SiteNumber = func(any, string) (int64, error) { f.s.SmallTypeID = x("AFTER"); return 1, nil }
		if _, err := RenderWAPAlbumUpload(f.s, f.p); err != nil || !strings.Contains(f.s.HTML.String(), "&amp;smalltypeid=AFTER&amp;sid=SID") {
			t.Fatal("link fields are read after isCheck", err)
		}
	})
	t.Run("top-changes-version", func(t *testing.T) {
		f := newAlbumUploadRenderFixture("2", false, "")
		f.p.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { f.s.Ver = x("1"); return x("TOP"), nil }
		if _, err := RenderWAPAlbumUpload(f.s, f.p); err != nil || f.output.String() != "TOP"+albumUploadFirstWML+"DOWN" {
			t.Fatal("version branch follows Top", err)
		}
	})
	t.Run("web-snapshot-before-clear", func(t *testing.T) {
		f := newAlbumUploadRenderFixture("2", true, "[view]")
		clear := f.p.Clear
		f.p.Clear = func() error { *f.s.HTML = x("CHANGED-BY-CLEAR"); return clear() }
		if ended, err := RenderWAPAlbumUpload(f.s, f.p); !ended || err != nil || f.output.String() != "C["+albumUploadSecondHTML+"]" || f.s.HTML.String() != "CHANGED-BY-CLEAR" {
			t.Fatal("WEB body snapshot must precede Clear", ended, err)
		}
	})
	t.Run("null-append-receiver-after-argument", func(t *testing.T) {
		f := newAlbumUploadRenderFixture("2", false, "")
		f.s.HTML = nil
		if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err == nil || err.Error() != "System.NullReferenceException" || !slices.Equal(f.stages(), []string{"response", "lang", "top", "write", "lang"}) {
			t.Fatal("Append argument must run before null receiver failure", ended, err, f.stages())
		}
	})
}

func TestWAPAlbumUploadRenderNullAndPending(t *testing.T) {
	for _, target := range []string{"state", "base", "sid-state", "html"} {
		f := newAlbumUploadRenderFixture("2", false, "")
		switch target {
		case "state":
			f.s = nil
		case "base":
			f.s.WAPLoadBodyState = nil
		case "sid-state":
			f.s.SIDReadState = nil
		case "html":
			f.s.HTML = nil
		}
		if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err == nil || err.Error() != "System.NullReferenceException" {
			t.Fatal("null state behavior differs", target, ended, err)
		}
	}
	f := newAlbumUploadRenderFixture("1", false, "")
	f.p.Response = func() (func(legacy.Text) error, error) { return nil, nil }
	if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err == nil || err.Error() != "System.NullReferenceException" || !slices.Equal(f.stages(), []string{"lang", "top"}) {
		t.Fatal("null Write receiver fails after argument evaluation", ended, err, f.stages())
	}
	for _, target := range []string{"top", "down", "write", "web", "vs", "site-number", "site-text", "convert", "clear", "end"} {
		f := newAlbumUploadRenderFixture("2", false, "")
		switch target {
		case "top":
			f.p.Top = nil
		case "down":
			f.p.Down = nil
		case "write":
			f.p.Response, f.p.Write = nil, nil
		case "web":
			f.p.WEB = nil
		case "vs":
			f.p.GetVS = nil
		case "site-number":
			f.s.INFO = legacy.TextFromString("MAXFILE")
			f.p.SiteNumber = nil
		case "site-text":
			f.s.INFO = legacy.TextFromString("EXTERR")
			f.p.SiteText = nil
		case "convert":
			f.web = legacy.TextFromString("[view]")
			f.p.Convert = nil
		case "clear":
			f.web = legacy.TextFromString("[view]")
			f.p.Clear = nil
		case "end":
			f.web = legacy.TextFromString("[view]")
			f.p.End = nil
		}
		ended, err := RenderWAPAlbumUpload(f.s, f.p)
		if !errors.Is(err, auth.ErrWAPAlbumUploadPending) || ended {
			t.Fatal("reached missing callback must be Pending", target, ended, err)
		}
	}
}

func TestWAPAlbumUploadRenderCallbackErrors(t *testing.T) {
	boom := errors.New("upload renderer callback failure")
	x := legacy.TextFromString
	for _, target := range []string{"lang", "top", "response", "write", "site-text", "site-number", "trim", "web", "vs", "clear", "convert", "end", "down"} {
		t.Run(target, func(t *testing.T) {
			f := newAlbumUploadRenderFixture("2", false, "")
			switch target {
			case "lang":
				f.p.GetLang = func(legacy.Text) (legacy.Text, error) { return nil, boom }
			case "top":
				f.p.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, boom }
			case "response":
				f.p.Response = func() (func(legacy.Text) error, error) { return nil, boom }
			case "write":
				f.p.Response = nil
				f.p.Write = func(legacy.Text) error { return boom }
			case "site-text":
				f.s.INFO = x("EXTERR")
				f.p.SiteText = func(any, string) (legacy.Text, error) { return nil, boom }
			case "site-number":
				f.s.INFO = x("NOTSPACE")
				f.p.SiteNumber = func(any, string) (int64, error) { return 0, boom }
			case "trim":
				f.p.ReferenceTemplate = true
				f.s.INFO = x("OK")
				f.p.Trim = func(legacy.Text) (legacy.Text, error) { return nil, boom }
			case "web":
				f.p.WEB = func(legacy.Text) (legacy.Text, error) { return nil, boom }
			case "vs":
				f.p.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) { return nil, boom }
			case "clear":
				f.web = x("[view]")
				f.p.Clear = func() error { return boom }
			case "convert":
				f.web = x("[view]")
				f.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, boom }
			case "end":
				f.web = x("[view]")
				f.p.End = func() error { return boom }
			case "down":
				f.p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { return nil, boom }
			}
			ended, err := RenderWAPAlbumUpload(f.s, f.p)
			if !errors.Is(err, boom) || ended != (target == "end") {
				t.Fatal("original callback error must propagate", ended, err)
			}
			if target == "convert" && (f.output == nil || len(f.output) != 0) {
				t.Fatal("Clear must commit before failed Convert")
			}
			if target == "down" && f.output.String() != "TOP"+albumUploadFirstHTML {
				t.Fatal("body Write must commit before failed Down")
			}
		})
	}
}

func TestWAPAlbumUploadRenderLanguageCallOrder(t *testing.T) {
	x := legacy.TextFromString
	// These calls appear in this order in both HTML ASPX templates. The
	// S subtitle moves after its success tip; F's title stays before it.
	formCalls := []string{
		"\u4e0a\u4f20\u6570\u91cf|\u4e0a\u4f20\u6570\u91cf|Upload Number",
		"\u786e\u5b9a|\u786e\u5b9a|GO",
		"\u6807\u9898|\u6a19\u984c|Title",
		"\u76f8\u7247\u4ecb\u7ecd|\u76f8\u7247\u4ecb\u7ecd|Introduction",
		"\u56fe\u5bbd|\u56fe\u5bbd|Width",
		"\u56fe\u9ad8|\u56fe\u9ad8|Height",
		"\u6211\u7684\u5206\u7c7b|\u6211\u7684\u5206\u7c7b|Class of Album",
		"\u7cfb\u7edf\u5206\u7c7b|\u7cfb\u7edf\u5206\u7c7b|Class",
		"\u516c\u5f00|\u516c\u5f00|\u516c\u5f00",
		"\u76f8\u7247|\u76f8\u7247|Source",
		"\u76f8\u7247|\u76f8\u7247|Source",
		"\u4e0a\u4f20|\u4e0a\u4f20|submit",
		"\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list",
	}
	for _, reference := range []bool{false, true} {
		for _, ver := range []string{"1", "2"} {
			for _, success := range []bool{false, true} {
				t.Run(ver+"/"+strconv.FormatBool(reference)+"/"+strconv.FormatBool(success), func(t *testing.T) {
					f := newAlbumUploadRenderFixture(ver, reference, "")
					if success {
						f.s.INFO = x("OK")
					}
					if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err != nil {
						t.Fatal(ended, err)
					}
					want := []string{"\u4e0a\u4f20\u76f8\u7247|\u4e0a\u4f20\u76f8\u7247|content add"}
					if ver == "1" {
						want = append(want, "\u8fdb\u5165WAP2.0\u754c\u9762\u4e0a\u4f20|\u8fdb\u5165WAP2.0\u754c\u9762\u4e0a\u4f20|wap2.0 add upfile", "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list")
					} else {
						heading := "\u4e0a\u4f20\u76f8\u7247|\u4e0a\u4f20\u76f8\u7247|Add operation"
						back := "\u8fd4\u56de|\u8fd4\u56de|Back to list"
						if success && reference {
							want = append(want, back)
						}
						want = append(want, heading)
						if success && !reference {
							want = append(want, back)
						}
						want = append(want, formCalls...)
					}
					var got []string
					for _, event := range f.events {
						if event.Stage == "lang" {
							got = append(got, event.Values[0].String())
						}
					}
					if !slices.Equal(got, want) {
						t.Fatal("original complete language call sequence differs", got, want)
					}
				})
			}
		}
	}
}

func TestWAPAlbumUploadRenderCopyDefaultFrameworkWhitespace(t *testing.T) {
	x := legacy.TextFromString
	f := newAlbumUploadRenderFixture("2", true, "")
	f.s.INFO = x("OK")
	// Framework Trim excludes U+180E, U+200B and U+FEFF. None of them
	// may become an empty URL through a different Unicode whitespace table.
	f.s.FileImages = x("\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000|\u180e|\u200b|\ufeff|quote'<&.jpg|")
	if ended, err := RenderWAPAlbumUpload(f.s, f.p); ended || err != nil {
		t.Fatal(ended, err)
	}
	body := f.s.HTML.String()
	for _, want := range []string{
		"<input type='text' value='/album/\u180e' style='width:180px'>&nbsp;&nbsp;<span onclick=\"copyContent('/album/\u180e');\" >\u70b9\u51fb\u590d\u5236</span><br/><br/>",
		"<input type='text' value='/album/\u200b' style='width:180px'>&nbsp;&nbsp;<span onclick=\"copyContent('/album/\u200b');\" >\u70b9\u51fb\u590d\u5236</span><br/><br/>",
		"<input type='text' value='/album/\ufeff' style='width:180px'>&nbsp;&nbsp;<span onclick=\"copyContent('/album/\ufeff');\" >\u70b9\u51fb\u590d\u5236</span><br/><br/>",
		"<input type='text' value='/album/quote'<&.jpg' style='width:180px'>&nbsp;&nbsp;<span onclick=\"copyContent('/album/quote'<&.jpg');\" >\u70b9\u51fb\u590d\u5236</span><br/><br/>",
	} {
		if !strings.Contains(body, want) {
			t.Fatal("Framework trim or raw copy URL changed", want)
		}
	}
	if strings.Count(body, "style='width:180px'") != 4 || !strings.Contains(body, albumUploadCopyScript) {
		t.Fatal("whitespace-only and empty Split items must be skipped", body)
	}
}

func TestWAPAlbumUploadRenderWEBReplaceIsSinglePassUTF16(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		f := newAlbumUploadRenderFixture("2", reference, "")
		f.s.Title = x("TITLE[view]")
		f.web = bookReplyRenderConcat(legacy.Text{0xd800}, x("[view]|[view]"), legacy.Text{0xdc00})
		wantBody := strings.Replace(albumUploadSecondHTML, "TITLE", "TITLE[view]", 1)
		if !reference {
			wantBody = "<div class=\"title\">\u4e0a\u4f20\u76f8\u7247</div><div class=\"tip\">ERR</div>" + strings.Replace(albumUploadFirstHTMLForm, "TITLE", "TITLE[view]", 1) + albumUploadFirstHTMLWEBFooter
		}
		wantArgument := bookReplyRenderConcat(legacy.Text{0xd800}, x(wantBody), x("|"), x(wantBody), legacy.Text{0xdc00})
		var converted legacy.Text
		f.p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
			converted = slices.Clone(v)
			return bookReplyRenderConcat(x("CONVERT:"), v, x("[view]")), nil
		}
		ended, err := RenderWAPAlbumUpload(f.s, f.p)
		wantOutput := bookReplyRenderConcat(x("CONVERT:"), wantArgument, x("[view]"))
		if !ended || err != nil || !slices.Equal(converted, wantArgument) || !slices.Equal(f.output, wantOutput) || !slices.Equal(*f.s.HTML, x(wantBody)) {
			t.Fatal("Replace must preserve raw units and never expand inserted or converted slots", ended, err)
		}
		if strings.Count(f.output.String(), "[view]") != 3 {
			t.Fatal("body and converter slot literals must remain unchanged")
		}
	}
}

func TestWAPAlbumUploadRenderSecondSiteReadFailureIsNotAppended(t *testing.T) {
	x := legacy.TextFromString
	boom := errors.New("second site property failed")
	for _, reference := range []bool{false, true} {
		f := newAlbumUploadRenderFixture("2", reference, "")
		f.s.INFO = x("NOTSPACE")
		var keys []string
		f.p.SiteNumber = func(_ any, key string) (int64, error) {
			keys = append(keys, key)
			if key == "sitespace" {
				return 9, nil
			}
			return 0, boom
		}
		ended, err := RenderWAPAlbumUpload(f.s, f.p)
		want := "<div class=\"title\">\u4e0a\u4f20\u76f8\u7247</div><div class=\"tip\">ERR"
		if reference {
			want = "<div class=\"tip\">ERR</div><div class=\"tip\">"
		}
		if ended || !errors.Is(err, boom) || !slices.Equal(keys, []string{"sitespace", "myspace"}) || f.s.HTML.String() != want || f.output.String() != "TOP" {
			t.Fatal("failed Append expression must not commit its successful first operand", ended, err, keys, f.s.HTML.String(), f.output.String())
		}
		if f.s.INFO.String() != "NOTSPACE" || f.s.ERROR.String() != "ERR" {
			t.Fatal("render failure must not rewrite controller state")
		}
	}
}
