package httpapp

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type nativeMessageCodeTestStore struct {
	rows  map[string]string
	calls []string
	cause error
}

func (s *nativeMessageCodeTestStore) ReadMessageCode(_ context.Context, _ auth.NativeMemberMessageScope, id legacy.Text) (legacy.Text, error) {
	s.calls = append(s.calls, id.String())
	if s.cause != nil {
		return nil, s.cause
	}
	return legacy.TextFromString(s.rows[id.String()]), nil
}

func TestNativeMessageCodeMalformedNumericDoesNotRequireOrQueryAStore(t *testing.T) {
	got, e := nativeMessageCode(context.Background(), "[code]not-a-number[/code]", nil, auth.NativeMemberMessageScope{})
	if e != nil || got != "{\u683c\u5f0f\u9519\u8bef}" {
		t.Fatalf("%q %v", got, e)
	}
	got, e = nativeMessageCode(context.Background(), "unfinished [code]", nil, auth.NativeMemberMessageScope{})
	if e != nil || got != "unfinished [code]" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageCodeUsesRawIDAndUnescapedOriginalDollarReplacement(t *testing.T) {
	store := &nativeMessageCodeTestStore{rows: map[string]string{"001": "$1|$2|$0"}}
	got, e := nativeMessageCode(context.Background(), "[code]001[/code]", store, auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001})
	if e != nil || got != "[code]|001|[code]001[/code]" || !slices.Equal(store.calls, []string{"001"}) {
		t.Fatalf("%q %v %v", got, e, store.calls)
	}
}

func TestNativeMessageCodeNextMatchNeverReadsInsertedModuleID(t *testing.T) {
	store := &nativeMessageCodeTestStore{rows: map[string]string{"1": "[code]3[/code]", "2": "B"}}
	got, e := nativeMessageCode(context.Background(), "[code]1[/code]|[code]2[/code]", store, auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001})
	if e != nil || got != "B|[code]2[/code]" || !slices.Equal(store.calls, []string{"1", "2"}) {
		t.Fatalf("%q %v %v", got, e, store.calls)
	}
}

func TestNativeMessageCodeActualSQLExceptionUsesOriginalGlobalFormatCatch(t *testing.T) {
	store := &nativeMessageCodeTestStore{cause: &mysql.MySQLError{Number: 1064, Message: "actual module SQL failure"}}
	got, e := nativeMessageCode(context.Background(), "[code]1[/code]|[code]2[/code]", store, auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001})
	if e != nil || got != "{\u683c\u5f0f\u9519\u8bef}|{\u683c\u5f0f\u9519\u8bef}" || !slices.Equal(store.calls, []string{"1"}) {
		t.Fatalf("%q %v %v", got, e, store.calls)
	}
	store.cause = auth.ErrNativeMemberMessage
	got, e = nativeMessageCode(context.Background(), "[code]1[/code]", store, auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001})
	if got != "" || !errors.Is(e, auth.ErrNativeMemberMessage) {
		t.Fatalf("capability made format success: %q %v", got, e)
	}
}

func TestNativeMessageCodeRealNoRowIsEmptyButMissingProviderIsNot(t *testing.T) {
	store := &nativeMessageCodeTestStore{}
	got, e := nativeMessageCode(context.Background(), "[code]1[/code]", store, auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001})
	if e != nil || got != "" || len(store.calls) != 1 {
		t.Fatalf("%q %v %v", got, e, store.calls)
	}
	got, e = nativeMessageCode(context.Background(), "[code]1[/code]", nil, auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001})
	if got != "" || !errors.Is(e, ErrNativeMemberMessageContentCapability) {
		t.Fatalf("%q %v", got, e)
	}
}
