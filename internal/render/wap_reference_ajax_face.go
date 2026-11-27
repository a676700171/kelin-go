package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceAjaxFaceIndexError struct{ Index int }

func (*WAPReferenceAjaxFaceIndexError) Error() string {
	return "original AJAX face name index is outside the array"
}
func (*WAPReferenceAjaxFaceIndexError) CLRType() string {
	return "System.IndexOutOfRangeException"
}

// RenderWAPReferenceAjaxFace follows ajax.cs:59-81. Only the final fragment
// reaches Response.Write in the caller; a name-index failure emits nothing.
func RenderWAPReferenceAjaxFace(model *auth.WAPClassModel) (legacy.Text, error) {
	if model == nil || model.BBSFace == nil {
		return nil, legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	if slices.Index(model.BBSFace, uint16('_')) < 0 {
		model.BBSFace = t("_")
	}
	names := splitViewUnits(splitViewUnits(model.BBSFace, '_')[0], '|')
	images := splitViewUnits(splitViewUnits(model.BBSFace, '_')[1], '|')
	out := t("<div id='SmohanFaceBox' onClick='hiddenface(1)'><span class='Corner'></span><div class='Content'><h3><span>\u5e38\u7528\u8868\u60c5</span><a class='close' href='javascript:hiddenface(1);' title='\u5173\u95ed'></a></h3><ul> ")
	count := 0
	for i, image := range images {
		if i >= len(names) {
			return nil, &WAPReferenceAjaxFaceIndexError{Index: i}
		}
		name := names[i]
		if len(name.Trim()) == 0 {
			continue
		}
		// Trim is the source predicate, not an output transform or escaping step.
		out = append(out, t("<li> <a href=\"javascript:addubb('/")...)
		out = append(out, name...)
		out = append(out, t(" ');hiddenface(1);\"><img src='/bbs/face/")...)
		out = append(out, image...)
		out = append(out, t("'alt=\"")...)
		out = append(out, name...)
		out = append(out, t("\"/></a></li>")...)
		count++
	}
	if count == 0 {
		out = append(out, t("<li>\u65e0\u56fe</li>")...)
	}
	out = append(out, t("</ul></div></div>")...)
	return out, nil
}
