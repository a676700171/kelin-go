package httpapp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type nativeIdentityBusinessUploadFixture struct{ business *nativeEditorRoutesFixture }

func (f nativeIdentityBusinessUploadFixture) UpdateAlbumSpace(_ context.Context, _ auth.NativeAlbumScope, _ int64) (auth.NativeAlbumReceipt, error) {
	f.business.trace = append(f.business.trace, "space")
	return auth.NativeAlbumReceipt{Attempted: true, Committed: true, ReadBackVerified: true}, nil
}
func (f nativeIdentityBusinessUploadFixture) InsertAlbumUploadLog(_ context.Context, _ auth.NativeAlbumScope, _ auth.WAPAlbumUploadLog) (auth.NativeAlbumReceipt, error) {
	f.business.trace = append(f.business.trace, "upload-log")
	return auth.NativeAlbumReceipt{Attempted: true, Committed: true, ReadBackVerified: true}, nil
}
func nativeIdentityBusinessUploadSteps(f *nativeEditorRoutesFixture) *auth.NativeIdentityIconUploadSteps {
	return &auth.NativeIdentityIconUploadSteps{Store: nativeIdentityBusinessUploadFixture{f}, Clock: func() (legacy.CLRDateTimeValue, error) {
		return legacy.CLRBusinessDateTime(time.Date(2026, 11, 19, 13, 2, 3, 0, legacy.Shanghai()), 2)
	},
		DatePath: func() (legacy.Text, error) { return legacy.TextFromString("2026/11/19/"), nil },
		Extension: func(value legacy.Text) (legacy.Text, error) {
			value = legacy.TextFromString(value.String()[strings.LastIndexByte(value.String(), '.'):])
			return value, nil
		},
		IndexOf:         func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
		EnsureDirectory: func(context.Context, legacy.Text) error { f.trace = append(f.trace, "directory"); return nil },
		SaveStream: func(_ context.Context, _ legacy.Text, reader io.Reader, size int64) (auth.NativeAlbumReceipt, error) {
			data, err := io.ReadAll(reader)
			f.trace = append(f.trace, "save-stream")
			if int64(len(data)) != size {
				return auth.NativeAlbumReceipt{Attempted: true}, io.ErrUnexpectedEOF
			}
			return auth.NativeAlbumReceipt{Attempted: true, Committed: true, ReadBackVerified: true}, err
		},
	}
}
func nativeIdentityBusinessExecute(t *testing.T, s NativeAdminUserEditorRoutesBusiness, session *ASPNETSession, operation NativeAdminUserEditorOperation, form, query url.Values, icons []auth.NativeAlbumUploadFile, headers []*multipart.FileHeader) (NativeAdminUserEditorRouteResult, error) {
	t.Helper()
	values, err := legacy.ParseRequestValues(query.Encode(), []byte(form.Encode()), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	r := &http.Request{Method: http.MethodPost, URL: &url.URL{Path: "/bbs/smalltypelist.html", RawQuery: query.Encode()}}
	return s.Execute(context.Background(), r, NativeAdminUserEditorRouteRequest{Operation: operation, Values: values, IconFiles: icons, Files: headers}, session)
}
func nativeIdentityBusinessIcon(name string) auth.NativeAlbumUploadFile {
	return auth.NativeAlbumUploadFile{Name: legacy.TextFromString(name), Length: 3, Reader: func() (io.Reader, error) { return bytes.NewReader([]byte("png")), nil }}
}

func TestNativeIdentityDefinitionsPasswordPromptIssuesUsableCSRF(t *testing.T) {
	s, f, session := nativeEditorRoutesTestBusiness(t, "01")
	out, err := nativeEditorRoutesTestExecute(t, s, session, NativeAdminUserIdentityList, http.MethodGet, nil, nil, nil)
	if err != nil || out.PasswordGate.Outcome != auth.NativeMemberPasswordRequired || len(out.CSRF) != 64 {
		t.Fatal("prompt cannot submit native token", out, err)
	}
	f.trace = nil
	out, err = nativeIdentityBusinessExecute(t, s, session, NativeAdminUserIdentityList, url.Values{"csrf": {out.CSRF}, "needpassword": {"route-pass"}}, nil, nil, nil)
	if err != nil || out.INFO != "" || !reflect.DeepEqual(f.trace, []string{"page", "list", "info"}) {
		t.Fatal("password admission wrote data or rejected own token", out, err, f.trace)
	}
}

func TestNativeIdentityDefinitionsUploadCommitsBeforeDefinitionWithOriginalName(t *testing.T) {
	s, f, session := nativeEditorRoutesTestBusiness(t, "01")
	s.IconUpload = nativeIdentityBusinessUploadSteps(f)
	token := nativeEditorRoutesTestToken(t, s, session, NativeAdminUserIdentityList)
	f.trace = nil
	out, err := nativeIdentityBusinessExecute(t, s, session, NativeAdminUserIdentityList, url.Values{"csrf": {token}, "needpassword": {"route-pass"}, "action": {"goadd"}, "subjectname": {"old#_"}, "color": {"red"}, "ordernum": {"1"}, "addpercent": {"5"}, "addpercent_exp": {"7"}}, nil, []auth.NativeAlbumUploadFile{nativeIdentityBusinessIcon("a.png")}, nil)
	if err != nil || out.INFO != "ADDOK" || !out.WriteStarted || len(out.IconUpload.Receipts) != 3 || f.saved == nil || f.saved.SubclassName.String() != "/UploadFiles/1000/2026/11/19/1000-202611191302030.png#red_5_7" ||
		!reflect.DeepEqual(f.trace, []string{"page", "space", "upload-log", "directory", "save-stream", "add", "list", "info"}) {
		t.Fatal("real upload/definition chain changed", out, err, f.trace, f.saved)
	}
}

func TestNativeIdentityDefinitionsInvalidIconDoesNotReloadOrWrite(t *testing.T) {
	s, f, session := nativeEditorRoutesTestBusiness(t, "01")
	s.IconUpload = nativeIdentityBusinessUploadSteps(f)
	token := nativeEditorRoutesTestToken(t, s, session, NativeAdminUserIdentityList)
	f.trace = nil
	out, err := nativeIdentityBusinessExecute(t, s, session, NativeAdminUserIdentityList, url.Values{"csrf": {token}, "needpassword": {"route-pass"}, "action": {"goadd"}, "subjectname": {"text"}}, nil, []auth.NativeAlbumUploadFile{nativeIdentityBusinessIcon("a.exe")}, nil)
	if err != nil || out.INFO != "NULL" || !out.IconUpload.Aborted || out.WriteStarted || f.saved != nil || !reflect.DeepEqual(f.trace, []string{"page"}) {
		t.Fatal("invalid-icon early return was converted to no-upload add", out, err, f.trace)
	}
}

func TestNativeIdentityDefinitionsDualFileSourcesCannotDiscardHeaders(t *testing.T) {
	s, f, session := nativeEditorRoutesTestBusiness(t, "01")
	s.IconUpload = nativeIdentityBusinessUploadSteps(f)
	token := nativeEditorRoutesTestToken(t, s, session, NativeAdminUserIdentityList)
	f.trace = nil
	out, err := nativeIdentityBusinessExecute(t, s, session, NativeAdminUserIdentityList, url.Values{"csrf": {token}, "needpassword": {"route-pass"}, "action": {"goadd"}}, nil, []auth.NativeAlbumUploadFile{nativeIdentityBusinessIcon("a.png")}, []*multipart.FileHeader{{Filename: "b.png", Size: 1}})
	if !errors.Is(err, ErrNativeAdminUserEditorRoutesDenied) || out.WriteStarted || !reflect.DeepEqual(f.trace, []string{"page"}) {
		t.Fatal("ambiguous file input began original effects", out, err, f.trace)
	}
}

func TestNativeIdentityDefinitionsLateListFailureRetainsUploadAndWritePrefix(t *testing.T) {
	s, f, session := nativeEditorRoutesTestBusiness(t, "01")
	s.IconUpload = nativeIdentityBusinessUploadSteps(f)
	token := nativeEditorRoutesTestToken(t, s, session, NativeAdminUserIdentityList)
	f.trace = nil
	f.fail = "list"
	out, err := nativeIdentityBusinessExecute(t, s, session, NativeAdminUserIdentityList, url.Values{"csrf": {token}, "needpassword": {"route-pass"}, "action": {"goadd"}, "subjectname": {"text"}, "ordernum": {"0"}}, nil, []auth.NativeAlbumUploadFile{nativeIdentityBusinessIcon("a.png")}, nil)
	var failure *NativeAdminUserEditorRouteError
	if err == nil || !out.WriteStarted || len(out.IconUpload.SavedURLs) != 1 || !errors.As(err, &failure) || !failure.RetryForbidden || f.saved == nil {
		t.Fatal("display failure erased committed effects", out, err)
	}
}

func TestNativeIdentityDefinitionsModifyEmitsLoadedModelID(t *testing.T) {
	s, _, session := nativeEditorRoutesTestBusiness(t, "01")
	out, err := nativeEditorRoutesTestExecute(t, s, session, NativeAdminUserIdentityModify, http.MethodGet, nil, url.Values{"id": {"17"}, "needpassword": {"route-pass"}}, nil)
	if err != nil || out.Fields["id"] != "9" {
		t.Fatal("form ID is unverified request ID rather than loaded model", out, err)
	}
}
