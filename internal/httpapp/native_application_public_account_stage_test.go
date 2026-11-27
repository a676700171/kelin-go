package httpapp

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/repository"
)

// Declared only: no Go/HTTP/SQL runtime or registration business was run.
func TestNativeApplicationPublicAccountFailureStagesWhitelist(t *testing.T) {
	for _, stage := range []string{
		"request", "common native admission and Visit",
		"selected latest registration policy", "native activation",
		"original-order admission", "selected native creation sequence",
		"successful captcha and CSRF consumption", "original native auto-login",
		"registration OK mail boundary",
	} {
		t.Run("registration/"+stage, func(t *testing.T) {
			if got := nativeRequestFailureStage(&NativeRegistrationError{Stage: stage, Cause: errors.New(failureDiagnosticPrivate)}); got != stage {
				t.Fatal("registration stage not preserved", got)
			}
		})
	}
	for _, stage := range []string{
		"dependencies", "request", "shared native page admission",
		"native POST/CSRF binding", "site-local match and original SID write",
		"recovery mail after SID mutation",
		"site-local rank/email match and original password write",
		"password mail after reset",
	} {
		t.Run("recovery/"+stage, func(t *testing.T) {
			if got := nativeRequestFailureStage(&NativePasswordRecoveryError{Stage: stage, Cause: errors.New(failureDiagnosticPrivate)}); got != stage {
				t.Fatal("recovery stage not preserved", got)
			}
		})
	}
}

func TestNativeApplicationPublicAccountFailureLogsPreservePrivacyAndResponse(t *testing.T) {
	privateDriver := &mysql.MySQLError{Number: 1146, Message: failureDiagnosticPrivate}
	for _, test := range []struct {
		name, stage string
		failure     error
	}{
		{"registration", "selected latest registration policy", &NativeRegistrationError{
			Stage: "selected latest registration policy", Cause: privateDriver,
			Writes:     repository.NativeRegistrationWriteResult{UserID: 777, Mutations: []repository.NativeRegistrationMutation{{Stage: failureDiagnosticPrivate}}},
			Activation: repository.NativeRegistrationActivation{Nickname: failureDiagnosticPrivate},
		}},
		{"recovery", "password mail after reset", &NativePasswordRecoveryError{
			Stage: "password mail after reset", Cause: privateDriver,
			Mutation: repository.NativePasswordRecoveryMutation{Token: failureDiagnosticPrivate},
		}},
		{"unknown-registration", "native-page", &NativeRegistrationError{Stage: failureDiagnosticPrivate, Cause: privateDriver}},
		{"unknown-recovery", "native-page", &NativePasswordRecoveryError{Stage: failureDiagnosticPrivate, Cause: privateDriver}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer
			original := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
			t.Cleanup(func() { slog.SetDefault(original) })
			router, err := NativeApplication(nativeApplicationRegistrar(func(r *gin.Engine) error {
				r.POST("/test.html", func(c *gin.Context) {
					_ = c.Error(test.failure)
					c.Header("X-Original-Private", failureDiagnosticPrivate)
					c.Data(http.StatusServiceUnavailable, "text/plain; charset=utf-8", []byte("FUNCTION_UNAVAILABLE\n"))
					c.Abort()
				})
				return nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, failureDiagnosticRequest("/test.html"))
			if response.Code != http.StatusServiceUnavailable || response.Body.String() != "FUNCTION_UNAVAILABLE\n" ||
				response.Header().Get("X-Original-Private") != failureDiagnosticPrivate {
				t.Fatal("observability changed the original response")
			}
			entry := failureDiagnosticReadLog(t, logs.Bytes())
			if entry["route"] != "/test.html" || entry["stage"] != test.stage || entry["mysql_number"] != float64(1146) {
				t.Fatal("safe stage/driver code not recorded")
			}
		})
	}
}

func TestNativeApplicationPublicAccountJoinedFailureKeepsDeepestTypedStage(t *testing.T) {
	for _, test := range []struct {
		name, stage string
		failure     error
	}{
		{"registration-visit", "Count daily read", &NativeRegistrationError{Stage: "common native admission and Visit", Cause: &NativeMemberVisitError{
			Stage: "daily and detail Count", Cause: errors.Join(ErrNativeMemberVisitUnconfirmed, &NativeMemberVisitError{Stage: "Count daily read", Cause: errors.New(failureDiagnosticPrivate)}),
		}}},
		{"recovery-inner", "shared native page admission", &NativeRegistrationError{Stage: "request", Cause: errors.Join(errors.New(failureDiagnosticPrivate), &NativePasswordRecoveryError{Stage: "shared native page admission", Cause: errors.New(failureDiagnosticPrivate)})}},
		{"unknown-inner", "selected latest registration policy", &NativeRegistrationError{Stage: "selected latest registration policy", Cause: &NativePasswordRecoveryError{Stage: failureDiagnosticPrivate, Cause: errors.New(failureDiagnosticPrivate)}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := nativeRequestFailureStage(test.failure); got != test.stage {
				t.Fatal("joined/private stage changed deepest typed selection", got)
			}
		})
	}
}

func TestNativeApplicationPublicAccountTypedNilFailureIsSafe(t *testing.T) {
	var registration *NativeRegistrationError
	var recovery *NativePasswordRecoveryError
	for _, failure := range []error{registration, recovery, errors.Join(registration, recovery)} {
		if got := nativeRequestFailureStage(failure); got != "native-page" {
			t.Fatal("nil stage invented", got)
		}
	}
	failure := errors.Join(registration, &NativePasswordRecoveryError{Stage: "request"})
	if got := nativeRequestFailureStage(failure); got != "request" {
		t.Fatal("nil child hid a valid sibling", got)
	}
}

type nativePublicAccountPrivateStageError struct{ child error }

func (e *nativePublicAccountPrivateStageError) Error() string {
	panic("diagnostics must not call raw Error")
}
func (e *nativePublicAccountPrivateStageError) Unwrap() error { return e.child }

func TestNativeApplicationPublicAccountFailureTraversalIsBoundedAndDoesNotReadErrorText(t *testing.T) {
	cyclic := &NativeRegistrationError{Stage: "request"}
	cyclic.Cause = cyclic
	if got := nativeRequestFailureStage(cyclic); got != "request" {
		t.Fatal("bounded cycle lost the static stage", got)
	}
	failure := &nativePublicAccountPrivateStageError{child: &NativePasswordRecoveryError{Stage: "shared native page admission"}}
	if got := nativeRequestFailureStage(failure); got != "shared native page admission" {
		t.Fatal("raw Error or wrapper text influenced stage", got)
	}
}
