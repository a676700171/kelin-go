package render

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// SOURCE: second ZIP ajax.cs:59-81, UTF-8 original bytes.
// SHA256: EC15769F8F6501CB3A2AC9A1BDDD0F31C637BD5B50A1FA15B6E1D9E4C2A4EAC5.
const referenceAjaxFaceHeader = `<div id='SmohanFaceBox' onClick='hiddenface(1)'><span class='Corner'></span><div class='Content'><h3><span>` + "\u5e38\u7528\u8868\u60c5" + `</span><a class='close' href='javascript:hiddenface(1);' title='` + "\u5173\u95ed" + `'></a></h3><ul> `
const referenceAjaxFaceFooter = `</ul></div></div>`
const referenceAjaxFaceNoImage = referenceAjaxFaceHeader + `<li>` + "\u65e0\u56fe" + `</li>` + referenceAjaxFaceFooter

func TestWAPReferenceAjaxFaceExactLiteralAndUnescapedInputs(t *testing.T) {
	for _, c := range []struct{ name, face, item string }{
		{
			"ordinary", "name_image.gif",
			`<li> <a href="javascript:addubb('/name ');hiddenface(1);"><img src='/bbs/face/image.gif'alt="name"/></a></li>`,
		},
		{
			"quotes-and-filename-are-raw", `n'"<>_../a'".gif`,
			`<li> <a href="javascript:addubb('/n'"<> ');hiddenface(1);"><img src='/bbs/face/../a'".gif'alt="n'"<>"/></a></li>`,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			model := &auth.WAPClassModel{BBSFace: legacy.TextFromString(c.face)}
			before := slices.Clone(model.BBSFace)
			got, err := RenderWAPReferenceAjaxFace(model)
			want := referenceAjaxFaceHeader + c.item + referenceAjaxFaceFooter
			if err != nil || got == nil || got.String() != want {
				t.Fatalf("source literal/escaping changed\ngot:  %q\nwant: %q\nerr: %v", got.String(), want, err)
			}
			if !slices.Equal(model.BBSFace, before) {
				t.Fatal("valid separator mutated the source face setting")
			}
		})
	}
}

func TestWAPReferenceAjaxFaceNilModelAndNullFieldDoNotMutate(t *testing.T) {
	if got, err := RenderWAPReferenceAjaxFace(nil); got != nil || !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatalf("nil model did not preserve CLR null error: got=%#v err=%v", got, err)
	}
	model := &auth.WAPClassModel{ClassID: 42, Name: legacy.TextFromString("unchanged"), BBSFace: nil}
	before := *model
	got, err := RenderWAPReferenceAjaxFace(model)
	if got != nil || !errors.Is(err, legacy.ErrCLRNullString) || !reflect.DeepEqual(*model, before) {
		t.Fatalf("null face was normalized or changed model: got=%#v err=%v model=%#v", got, err, model)
	}
}

func TestWAPReferenceAjaxFaceMissingSeparatorStoresUnderscore(t *testing.T) {
	for _, face := range []string{"", "name", "a|b", "\u4e2d\u6587"} {
		t.Run(face, func(t *testing.T) {
			model := &auth.WAPClassModel{BBSFace: legacy.TextFromString(face), Name: legacy.TextFromString("same-model")}
			got, err := RenderWAPReferenceAjaxFace(model)
			if err != nil || got.String() != referenceAjaxFaceNoImage || !reflect.DeepEqual(model.BBSFace, legacy.TextFromString("_")) || model.Name.String() != "same-model" {
				t.Fatalf("missing underscore must overwrite real field: got=%q err=%v face=%#v", got.String(), err, model.BBSFace)
			}
		})
	}
}

func TestWAPReferenceAjaxFaceOnlyFirstTwoUnderscoreParts(t *testing.T) {
	model := &auth.WAPClassModel{BBSFace: legacy.TextFromString("a|b_a.gif|b.gif_ignored|extra_more")}
	before := slices.Clone(model.BBSFace)
	got, err := RenderWAPReferenceAjaxFace(model)
	want := referenceAjaxFaceHeader +
		`<li> <a href="javascript:addubb('/a ');hiddenface(1);"><img src='/bbs/face/a.gif'alt="a"/></a></li>` +
		`<li> <a href="javascript:addubb('/b ');hiddenface(1);"><img src='/bbs/face/b.gif'alt="b"/></a></li>` + referenceAjaxFaceFooter
	if err != nil || got.String() != want || !slices.Equal(model.BBSFace, before) {
		t.Fatalf("extra underscore parts were consumed or normalized: got=%q err=%v", got.String(), err)
	}
}

func TestWAPReferenceAjaxFaceUnicodeTrimIsOnlyPredicate(t *testing.T) {
	face := " \t|\u3000x\u00a0|\u2003_unused| \timage\u3000 |unused"
	model := &auth.WAPClassModel{BBSFace: legacy.TextFromString(face)}
	got, err := RenderWAPReferenceAjaxFace(model)
	want := referenceAjaxFaceHeader +
		`<li> <a href="javascript:addubb('/` + "\u3000x\u00a0" + ` ');hiddenface(1);"><img src='/bbs/face/` + " \timage\u3000 " + `'alt="` + "\u3000x\u00a0" + `"/></a></li>` + referenceAjaxFaceFooter
	if err != nil || got.String() != want || model.BBSFace.String() != face {
		t.Fatalf("Unicode whitespace was not a predicate-only operation\ngot: %q\nwant: %q\nerr: %v", got.String(), want, err)
	}
}

func TestWAPReferenceAjaxFacePreservesUTF16SurrogatesAndNullUnits(t *testing.T) {
	for _, c := range []struct {
		name        string
		label, file legacy.Text
	}{
		{"lone-surrogates", legacy.Text{0xd800}, legacy.Text{0xdc00}},
		{"null-units", legacy.Text{0}, legacy.Text{'x', 0}},
	} {
		t.Run(c.name, func(t *testing.T) {
			face := append(slices.Clone(c.label), '_')
			face = append(face, c.file...)
			model := &auth.WAPClassModel{BBSFace: slices.Clone(face)}
			got, err := RenderWAPReferenceAjaxFace(model)
			want := legacy.TextFromString(referenceAjaxFaceHeader + `<li> <a href="javascript:addubb('/`)
			want = append(want, c.label...)
			want = append(want, legacy.TextFromString(` ');hiddenface(1);"><img src='/bbs/face/`)...)
			want = append(want, c.file...)
			want = append(want, legacy.TextFromString(`'alt="`)...)
			want = append(want, c.label...)
			want = append(want, legacy.TextFromString(`"/></a></li>`+referenceAjaxFaceFooter)...)
			if err != nil || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(model.BBSFace, face) {
				t.Fatalf("UTF-16 units were decoded/replaced/trimmed: got=%#v want=%#v err=%v", got, want, err)
			}
		})
	}
}

func TestWAPReferenceAjaxFaceEmptySlotsAndLongerNames(t *testing.T) {
	for _, c := range []struct{ name, face, item string }{
		{"empty-slots", "_", `<li>` + "\u65e0\u56fe" + `</li>`},
		{"blank-name", " _image", `<li>` + "\u65e0\u56fe" + `</li>`},
		{"empty-image-is-legal", "a_", `<li> <a href="javascript:addubb('/a ');hiddenface(1);"><img src='/bbs/face/'alt="a"/></a></li>`},
		{"skip-empty-name", "|a_unused|a.gif", `<li> <a href="javascript:addubb('/a ');hiddenface(1);"><img src='/bbs/face/a.gif'alt="a"/></a></li>`},
		{"names-longer-ignore-tail", "a|b|c_a.gif", `<li> <a href="javascript:addubb('/a ');hiddenface(1);"><img src='/bbs/face/a.gif'alt="a"/></a></li>`},
	} {
		t.Run(c.name, func(t *testing.T) {
			model := &auth.WAPClassModel{BBSFace: legacy.TextFromString(c.face)}
			got, err := RenderWAPReferenceAjaxFace(model)
			want := referenceAjaxFaceHeader + c.item + referenceAjaxFaceFooter
			if err != nil || got.String() != want || model.BBSFace.String() != c.face {
				t.Fatalf("source slot/loop semantics changed: got=%q err=%v want=%q", got.String(), err, want)
			}
		})
	}
}

func TestWAPReferenceAjaxFaceImagesLongerReturnNoPartialFragment(t *testing.T) {
	for _, c := range []struct {
		face  string
		index int
	}{{"a_x|y", 1}, {"_x|y", 1}, {"a|b_x|y|z", 2}} {
		t.Run(c.face, func(t *testing.T) {
			model := &auth.WAPClassModel{BBSFace: legacy.TextFromString(c.face)}
			before := slices.Clone(model.BBSFace)
			got, err := RenderWAPReferenceAjaxFace(model)
			var indexErr *WAPReferenceAjaxFaceIndexError
			if got != nil || !errors.As(err, &indexErr) || indexErr.Index != c.index || indexErr.CLRType() != "System.IndexOutOfRangeException" || !slices.Equal(model.BBSFace, before) {
				t.Fatalf("array mismatch was padded/truncated or partially returned: got=%#v err=%v", got, err)
			}
		})
	}
}
