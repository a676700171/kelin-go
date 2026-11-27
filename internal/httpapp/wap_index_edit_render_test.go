package httpapp

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func readWapIndexEditTemplate(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "reference", "legacy", "Admin", "WapIndexEdit.aspx"))
	if err != nil || len(raw) != 3370 || fmt.Sprintf("%X", sha256.Sum256(raw)) != "BDCEAC8FAD625F7A72195956D8F394AF4AF11CE1D789E464769C3F46973B2C7A" {
		t.Fatal("original WapIndexEdit ASPX bytes missing or changed")
	}
	return raw
}

var wapIndexEditOriginalMarkers = []string{
	"<%=myCss %>", "<%=classid%>", "<%=classVo.classname%>", "<%=base.SiteId%>", "<%=classid%>", "<%=base.http_start%>", "<%=base.SiteId%>", "<%=classid%>", "<%=base.SID%>", "<%=classid%>", "<%=childid%>", "<%=this.classid%>", "<%=this.childid%>", "<%=strShowHtml%>", "<%=classid%>",
}

// This expectation splits independently at exact original raw-byte markers;
// it never calls the production server-block parser or renderer.
func expectedWapIndexEditChunks(t *testing.T, raw []byte, expression func(index, writesBefore int) legacy.Text) []legacy.Text {
	t.Helper()
	directiveEnd := bytes.Index(raw, []byte("%>"))
	if directiveEnd < 0 {
		t.Fatal("original WapIndexEdit Page directive absent")
	}
	raw = raw[directiveEnd+2:]
	chunks := []legacy.Text{}
	for i, marker := range wapIndexEditOriginalMarkers {
		at := bytes.Index(raw, []byte(marker))
		if at < 0 || bytes.Contains(raw[:at], []byte("<%")) {
			t.Fatal("original WapIndexEdit expression order differs", i)
		}
		prefix, err := legacy.DecodeBytes(raw[:at], "cp936")
		if err != nil {
			t.Fatal(err)
		}
		chunks = append(chunks, prefix)
		chunks = append(chunks, expression(i, len(chunks)))
		raw = raw[at+len(marker):]
	}
	if bytes.Contains(raw, []byte("<%")) {
		t.Fatal("original WapIndexEdit expression not covered")
	}
	tail, err := legacy.DecodeBytes(raw, "cp936")
	if err != nil {
		t.Fatal(err)
	}
	return append(chunks, tail)
}

func wapIndexEditJoinChunks(chunks []legacy.Text) legacy.Text {
	text := legacy.Text{}
	for _, chunk := range chunks {
		text = append(text, chunk...)
	}
	return text
}

func wapIndexEditFixedValues(state *auth.WapIndexEditState) []legacy.Text {
	var css legacy.Text
	if state.CSS != nil {
		css = append(legacy.Text{}, state.CSS.Text...)
	}
	var name legacy.Text
	if state.Class != nil {
		name = state.Class.Name
	}
	site1, site2 := legacy.TextFromString("site-first"), legacy.TextFromString("site-second")
	return []legacy.Text{css, state.ClassID, name, site1, state.ClassID, legacy.TextFromString("http://sandbox.test/"), site2, state.ClassID, legacy.TextFromString("sid<&\"'"), state.ClassID, state.ChildID, state.ClassID, state.ChildID, state.ShowHTML, state.ClassID}
}

func wapIndexEditFixtureState() *auth.WapIndexEditState {
	return &auth.WapIndexEditState{
		ClassID: legacy.TextFromString("7\"<&<%=childid%>"), ChildID: legacy.TextFromString("0&\""),
		ShowHTML: append(legacy.TextFromString("<input name=rank value=73>\r\n<script>raw('&amp;');</script><%=base.SID%>"), 0xd800, 0, 0xdc00),
		CSS:      &auth.WAPTextBuffer{Text: legacy.TextFromString("<style>body{color:red;}</style>\r\n")},
		Class:    &auth.WAPClassModel{Name: legacy.TextFromString("\u4e2d\u6587\"<b>&amp;</b>")},
	}
}

func wapIndexEditFixedSteps(write func(legacy.Text) error, events *[]string, fail string) WapIndexEditRenderSteps {
	reads := 0
	observe := func(name string) error {
		if events != nil {
			*events = append(*events, name)
		}
		if name == fail {
			return errors.New("wap-index-edit-probe-failure")
		}
		return nil
	}
	return WapIndexEditRenderSteps{
		BuilderText: func(buffer *auth.WAPTextBuffer) (legacy.Text, error) {
			if err := observe("css"); err != nil {
				return nil, err
			}
			return append(legacy.Text{}, buffer.Text...), nil
		},
		ClassName: func(model *auth.WAPClassModel) (legacy.Text, error) {
			if err := observe("classname"); err != nil {
				return nil, err
			}
			return model.Name, nil
		},
		SiteID: func() (legacy.Text, error) {
			reads++
			if err := observe("site:" + strconv.Itoa(reads)); err != nil {
				return nil, err
			}
			if reads == 1 {
				return legacy.TextFromString("site-first"), nil
			}
			return legacy.TextFromString("site-second"), nil
		},
		HTTPStart: func() (legacy.Text, error) {
			if err := observe("http-start"); err != nil {
				return nil, err
			}
			return legacy.TextFromString("http://sandbox.test/"), nil
		},
		SID: func() (legacy.Text, error) {
			if err := observe("sid"); err != nil {
				return nil, err
			}
			return legacy.TextFromString("sid<&\"'"), nil
		},
		Write: write,
	}
}

func TestWapIndexEditTemplateExactStaticBytesAndOriginalUI(t *testing.T) {
	raw := readWapIndexEditTemplate(t)
	embedded, err := originalWapIndexEditBytes()
	if err != nil || !bytes.Equal(raw, embedded) {
		t.Fatal("embedded WapIndexEdit differs from original CP936 bytes")
	}
	page, err := originalWapIndexEditTemplate()
	if err != nil {
		t.Fatal(err)
	}
	state := &auth.WapIndexEditState{Class: &auth.WAPClassModel{}}
	var chunks []legacy.Text
	steps := WapIndexEditRenderSteps{SiteID: func() (legacy.Text, error) { return nil, nil }, HTTPStart: func() (legacy.Text, error) { return nil, nil }, SID: func() (legacy.Text, error) { return nil, nil }, Write: func(text legacy.Text) error { chunks = append(chunks, text); return nil }}
	if err := page.Render(state, steps); err != nil {
		t.Fatal(err)
	}
	want := expectedWapIndexEditChunks(t, raw, func(int, int) legacy.Text { return nil })
	if !reflect.DeepEqual(chunks, want) {
		t.Fatal("original static bytes, line endings or response segments differ")
	}
	encoded, err := legacy.EncodeSQLVarCharCP936(wapIndexEditJoinChunks(chunks))
	static := bytes.Clone(raw[bytes.Index(raw, []byte("%>"))+2:])
	for _, marker := range wapIndexEditOriginalMarkers {
		static = bytes.ReplaceAll(static, []byte(marker), nil)
	}
	if err != nil || !bytes.Equal(encoded, static) {
		t.Fatal("original CP936 static roundtrip differs")
	}
	body := wapIndexEditJoinChunks(chunks).String()
	for _, original := range []string{
		`<meta http-equiv="Content-Type" content="text/html; charset=GB2312">`,
		`FILTER: progid:DXImageTransform.Microsoft.Gradient`,
		`window.parent.preview2.location.href = "modifyClass.aspx?classid="`,
		`window.parent.preview2.location.href = "isclosereg.aspx?classid="`,
		`window.parent.title1.innerHTML = "";`,
		`if(window.parent.isCheck()){`,
		`strtemp=edit.rank;`,
		`action=order&moveid=`,
		`<form name="edit" action="wapindexedit.aspx" method="get">`,
		`<input type="hidden" name="siteposition" value="">`,
		`<input type="hidden" name="css" value="">`,
		`<input type="hidden" name="sitelist" value="">`,
		"}\nfunction down(id){\r\n",
	} {
		if !strings.Contains(body, original) {
			t.Fatal("original CSS/JavaScript/form markup changed", original)
		}
	}
	if strings.Contains(body, "<%") || strings.Contains(body, "accept-charset") || strings.Contains(body, "runat=") {
		t.Fatal("server directive leaked or new form behavior was fabricated")
	}
}

func TestWapIndexEditTemplateRawUTF16AndRepeatedGetters(t *testing.T) {
	raw := readWapIndexEditTemplate(t)
	page, err := ParseWapIndexEditTemplate(raw)
	if err != nil {
		t.Fatal(err)
	}
	state := wapIndexEditFixtureState()
	before := wapIndexEditFixedValues(state)
	var chunks []legacy.Text
	events := []string{}
	if err := page.Render(state, wapIndexEditFixedSteps(func(text legacy.Text) error { chunks = append(chunks, text); return nil }, &events, "")); err != nil {
		t.Fatal(err)
	}
	want := expectedWapIndexEditChunks(t, raw, func(i, _ int) legacy.Text { return before[i] })
	if !reflect.DeepEqual(chunks, want) || !reflect.DeepEqual(events, []string{"css", "classname", "site:1", "http-start", "site:2", "sid"}) || !reflect.DeepEqual(wapIndexEditFixedValues(state), before) {
		t.Fatal("raw UTF16 expression, repeated property reads or state immutability differs", events)
	}
	if !bytes.Contains([]byte(wapIndexEditJoinChunks(chunks).String()), []byte("<%=base.SID%>")) {
		t.Fatal("inserted output was reparsed as server code")
	}
}

func TestWapIndexEditTemplateRereadsFieldsAtEachMarker(t *testing.T) {
	raw := readWapIndexEditTemplate(t)
	page, err := ParseWapIndexEditTemplate(raw)
	if err != nil {
		t.Fatal(err)
	}
	state := wapIndexEditFixtureState()
	initial := wapIndexEditFixedValues(state)
	var chunks []legacy.Text
	steps := wapIndexEditFixedSteps(func(text legacy.Text) error {
		copy := legacy.Text(nil)
		if text != nil {
			copy = append(legacy.Text{}, text...)
		}
		chunks = append(chunks, copy)
		state.ClassID = legacy.TextFromString("cid-" + strconv.Itoa(len(chunks)))
		state.ChildID = legacy.TextFromString("child-" + strconv.Itoa(len(chunks)))
		state.ShowHTML = legacy.TextFromString("html-" + strconv.Itoa(len(chunks)))
		return nil
	}, nil, "")
	if err := page.Render(state, steps); err != nil {
		t.Fatal(err)
	}
	want := expectedWapIndexEditChunks(t, raw, func(i, before int) legacy.Text {
		switch i {
		case 1, 4, 7, 9, 11, 14:
			return legacy.TextFromString("cid-" + strconv.Itoa(before))
		case 10, 12:
			return legacy.TextFromString("child-" + strconv.Itoa(before))
		case 13:
			return legacy.TextFromString("html-" + strconv.Itoa(before))
		default:
			return initial[i]
		}
	})
	if !reflect.DeepEqual(chunks, want) {
		t.Fatal("render flattened repeated field reads into a snapshot")
	}
}

func TestWapIndexEditTemplateOutputDoesNotAliasReusableSource(t *testing.T) {
	raw := readWapIndexEditTemplate(t)
	page, err := ParseWapIndexEditTemplate(raw)
	if err != nil {
		t.Fatal(err)
	}
	state := wapIndexEditFixtureState()
	values := wapIndexEditFixedValues(state)
	err = page.Render(state, wapIndexEditFixedSteps(func(text legacy.Text) error {
		if len(text) != 0 {
			text[0] = 'X'
		}
		return nil
	}, nil, ""))
	if err != nil || !reflect.DeepEqual(wapIndexEditFixedValues(state), values) {
		t.Fatal("mutable writer changed original immutable string fields", err)
	}
	var chunks []legacy.Text
	err = page.Render(state, wapIndexEditFixedSteps(func(text legacy.Text) error { chunks = append(chunks, text); return nil }, nil, ""))
	if err != nil || !reflect.DeepEqual(chunks, expectedWapIndexEditChunks(t, raw, func(i, _ int) legacy.Text { return values[i] })) {
		t.Fatal("writer corrupted reusable original template bytes", err)
	}
}

func TestWapIndexEditTemplatePropertyFailuresKeepExactPrefix(t *testing.T) {
	raw := readWapIndexEditTemplate(t)
	page, err := ParseWapIndexEditTemplate(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, failure := range []struct {
		name       string
		expression int
	}{{"css", 0}, {"classname", 2}, {"site:1", 3}, {"http-start", 5}, {"site:2", 6}, {"sid", 8}} {
		t.Run(failure.name, func(t *testing.T) {
			state := wapIndexEditFixtureState()
			values := wapIndexEditFixedValues(state)
			want := expectedWapIndexEditChunks(t, raw, func(i, _ int) legacy.Text { return values[i] })
			var chunks []legacy.Text
			events := []string{}
			err := page.Render(state, wapIndexEditFixedSteps(func(text legacy.Text) error { chunks = append(chunks, text); return nil }, &events, failure.name))
			if err == nil || !reflect.DeepEqual(chunks, want[:2*failure.expression+1]) || len(events) == 0 || events[len(events)-1] != failure.name {
				t.Fatal("failed property erased/extended original response prefix", err, events)
			}
		})
	}
}

func TestWapIndexEditTemplateWriteFailureStopsBeforeNextRead(t *testing.T) {
	raw := readWapIndexEditTemplate(t)
	page, err := ParseWapIndexEditTemplate(raw)
	if err != nil {
		t.Fatal(err)
	}
	for fail := 0; fail < 31; fail++ {
		t.Run(strconv.Itoa(fail), func(t *testing.T) {
			state := wapIndexEditFixtureState()
			values := wapIndexEditFixedValues(state)
			want := expectedWapIndexEditChunks(t, raw, func(i, _ int) legacy.Text { return values[i] })
			var chunks []legacy.Text
			probe := errors.New("write-probe")
			writes := 0
			err := page.Render(state, wapIndexEditFixedSteps(func(text legacy.Text) error {
				writes++
				if writes-1 == fail {
					return probe
				}
				chunks = append(chunks, text)
				return nil
			}, nil, ""))
			if !errors.Is(err, probe) || writes != fail+1 || !reflect.DeepEqual(wapIndexEditJoinChunks(chunks), wapIndexEditJoinChunks(want[:fail])) {
				t.Fatal("write failure was swallowed or subsequent output was reached", err, writes)
			}
		})
	}
}

func TestWapIndexEditTemplateNullModelAndObjectBoundaries(t *testing.T) {
	raw := readWapIndexEditTemplate(t)
	page, err := ParseWapIndexEditTemplate(raw)
	if err != nil {
		t.Fatal(err)
	}
	state := wapIndexEditFixtureState()
	state.CSS, state.Class = nil, nil
	values := wapIndexEditFixedValues(state)
	want := expectedWapIndexEditChunks(t, raw, func(i, _ int) legacy.Text { return values[i] })
	var chunks []legacy.Text
	events := []string{}
	err = page.Render(state, wapIndexEditFixedSteps(func(text legacy.Text) error { chunks = append(chunks, text); return nil }, &events, ""))
	if !errors.Is(err, legacy.ErrCLRNullString) || !reflect.DeepEqual(chunks, want[:5]) || len(events) != 0 {
		t.Fatal("null CSS object/classname receiver order differs", err, events)
	}
	chunks = nil
	err = page.Render(nil, wapIndexEditFixedSteps(func(text legacy.Text) error { chunks = append(chunks, text); return nil }, nil, ""))
	if !errors.Is(err, legacy.ErrCLRNullString) || !reflect.DeepEqual(chunks, want[:1]) {
		t.Fatal("null state erased reached static prefix")
	}
	state.Class = &auth.WAPClassModel{}
	chunks = nil
	err = page.Render(state, wapIndexEditFixedSteps(func(text legacy.Text) error { chunks = append(chunks, text); return nil }, nil, ""))
	if err != nil || !reflect.DeepEqual(chunks, expectedWapIndexEditChunks(t, raw, func(i, _ int) legacy.Text { return values[i] })) {
		t.Fatal("null classname string was dereferenced or escaped", err)
	}
}

func TestWapIndexEditTemplateRejectsUnknownServerCode(t *testing.T) {
	raw := readWapIndexEditTemplate(t)
	for _, mutated := range [][]byte{
		bytes.Replace(raw, []byte("<%=myCss %>"), []byte("<%=unknown %>"), 1),
		bytes.Replace(raw, []byte("<%=myCss %>"), []byte("<%=myCss"), 1),
		bytes.Replace(raw, []byte("<%=base.SID%>"), nil, 1),
		bytes.Replace(raw, []byte(`CodeBehind="WapIndexEdit.aspx.cs"`), []byte(`CodeBehind="Other.aspx.cs"`), 1),
		append(bytes.Clone(raw), []byte("<% Response.Write(1); %>")...),
	} {
		if _, err := ParseWapIndexEditTemplate(mutated); err == nil {
			t.Fatal("unknown/partial original server code was silently accepted")
		}
	}
}
