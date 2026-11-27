package httpapp

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWAPBookReplyNormalAdmissionStillRequiresSavedProfiles(t *testing.T) {
	ctx := context.Background()
	reply, main, owner := bookReplyAdmissionOwners(t, ctx)
	proof := bookReplyAddCapabilities{NormalFlowProven: true}
	for _, failAt := range []string{"", "reply", "main"} {
		t.Run(failAt, func(t *testing.T) {
			failure := errors.New("profile incomplete")
			var order []string
			var captured []*auth.WAPBBSReplyParameter
			checks := bookReplyAddProfileChecks{
				Reply: func(got context.Context, saved *repository.WAPBLLConnection, command int32, sql legacy.Text, args []*auth.WAPBBSReplyParameter) error {
					order = append(order, "reply")
					if got != ctx || saved != owner || command != 1 || sql.String() != auth.WAPBBSReplyAddCommand || len(args) != 13 {
						t.Fatal("normal rollout lost the original captured command or saved owner")
					}
					captured = args
					if failAt == "reply" {
						return failure
					}
					return nil
				},
				Main: func(got context.Context, saved *repository.WAPUserBLL, message bool) error {
					order = append(order, "main")
					if got != ctx || saved != main || !message {
						t.Fatal("normal rollout dropped the saved Main or message profile")
					}
					if failAt == "main" {
						return failure
					}
					return nil
				},
			}
			id, err := reply.AddAdmittedControlled(auth.NewWAPBBSReplyModel(), newBookReplyAddAdmission(main, proof, checks), auth.WAPBBSReplyAddSteps{
				ExecuteScalar: func(saved any, _ int32, _ legacy.Text, args []*auth.WAPBBSReplyParameter) (any, error) {
					order = append(order, "execute")
					if saved != owner || &args[0] != &captured[0] {
						t.Fatal("normal rollout recaptured parameters or replaced the connection")
					}
					return int64(7), nil
				},
			})
			want := []string{"reply", "main", "execute"}
			if failAt == "reply" {
				want = want[:1]
			} else if failAt == "main" {
				want = want[:2]
			}
			if !reflect.DeepEqual(order, want) || failAt == "" && (err != nil || id != 7) || failAt != "" && (err != failure || id != 0) {
				t.Fatal("normal admission bypassed a profile or changed its error", id, err, order)
			}
		})
	}
	for _, checks := range []bookReplyAddProfileChecks{{}, {Reply: func(context.Context, *repository.WAPBLLConnection, int32, legacy.Text, []*auth.WAPBBSReplyParameter) error {
		t.Fatal("missing Main profile evaluated Reply")
		return nil
	}}} {
		admit := newBookReplyAddAdmission(main, proof, checks)
		if err := admit(ctx, owner, 1, nil, nil); !errors.Is(err, auth.ErrWAPBookReplyPending) {
			t.Fatal("normal flow treated missing saved profiles as readiness", err)
		}
	}
}
