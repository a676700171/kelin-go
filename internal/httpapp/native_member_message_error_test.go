package httpapp

import (
	"errors"
	"fmt"
	"testing"

	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeMessageErrorToStringFiltersBeforeEncoding(t *testing.T) {
	cause := &mysql.MySQLError{Number: 1064, Message: "A&B <tag>\r\nsecond"}
	got, e := nativeMessageSourceErrorHTML(cause, "0", false)
	if e != nil || got != "Error 1064: A&amp;B &lt;tag&gt;\r<br/>" {
		t.Fatalf("%q %v", got, e)
	}
	got, e = nativeMessageSourceErrorHTML(cause, "1", false)
	if e != nil || got != "Error 1064: A&amp;B &lt;tag&gt;<br/>second" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageListErrorDoesNotApplyComposeErrorFilter(t *testing.T) {
	cause := &mysql.MySQLError{Number: 1064, Message: "A&B\r\nsecond <br/>"}
	got, e := nativeMessageSourceErrorHTML(cause, "0", true)
	if e != nil || got != "Error 1064: A&amp;B\r\nsecond &lt;br/&gt;" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageDiagnosticRefusesIncompleteCapabilityAndJoinedProofFailure(t *testing.T) {
	sqlError := &mysql.MySQLError{Number: 1064, Message: "actual query error"}
	for _, cause := range []error{auth.ErrNativeMemberMessage, ErrNativeMemberMessageContentCapability, ErrNativeMemberVisitUnavailable, errors.Join(sqlError, auth.ErrNativeMemberMessage), fmt.Errorf("%w: %w", ErrNativeMemberVisitUnconfirmed, sqlError), errors.New("unclassified dependency")} {
		if nativeMessageSourceCaught(cause) {
			t.Fatalf("capability admitted: %v", cause)
		}
		if html, e := nativeMessageSourceErrorHTML(cause, "0", false); html != "" || e == nil {
			t.Fatalf("%q %v", html, e)
		}
	}
	if !nativeMessageSourceCaught(errors.Join(sqlError, legacy.ErrCLRFormat)) {
		t.Fatal("actual joined SQL/parse error rejected")
	}
}

func TestNativeMessageErrorMarkerRequiresValidatedDiagnostic(t *testing.T) {
	if (&NativeMemberMessageError{}).MemberMessageDiagnosticRendered() {
		t.Fatal("unrendered error marked renderable")
	}
	var absent *NativeMemberMessageError
	if absent.MemberMessageDiagnosticRendered() {
		t.Fatal("nil error marked renderable")
	}
}
