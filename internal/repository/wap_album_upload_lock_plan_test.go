package repository

import (
	"errors"
	"math"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPAlbumUploadLockTypedPlan(t *testing.T) {
	for _, name := range []string{"valid", "extremes", "command", "sql", "count", "nil", "name", "type", "order", "box"} {
		t.Run(name, func(t *testing.T) {
			command, source := int32(1), legacy.TextFromString(auth.WAPReferenceLockUserCommand)
			params := []*auth.WAPReferenceLockUserParameter{{Name: legacy.TextFromString("@siteid"), Type: 0, Value: int64(1000)}, {Name: legacy.TextFromString("@classid"), Type: 0, Value: int64(886)}, {Name: legacy.TextFromString("@userid"), Type: 0, Value: int64(42)}}
			switch name {
			case "extremes":
				params[0].Value, params[1].Value, params[2].Value = int64(math.MinInt64), int64(math.MaxInt64), int64(-1)
			case "command":
				command = 4
			case "sql":
				source = append(source, ' ')
			case "count":
				params = params[:2]
			case "nil":
				params[1] = nil
			case "name":
				params[1].Name = legacy.TextFromString("@CLASSID")
			case "type":
				params[1].Type = 8
			case "order":
				params[0], params[1] = params[1], params[0]
			case "box":
				params[1].Value = int32(886)
			}
			plan, err := planWAPReferenceLockUser(command, source, params)
			if name != "valid" && name != "extremes" {
				if !errors.Is(err, auth.ErrWAPReplyGuardPending) {
					t.Fatal("unqualified shape accepted", plan, err)
				}
				return
			}
			if err != nil || plan.kind != "lock" || plan.site != params[0].Value || plan.class != params[1].Value || plan.user != params[2].Value {
				t.Fatal(plan, err)
			}
			query, args := replyGuardReadSQL(plan, "CURRENT_TIMESTAMP(6)")
			if query != "SELECT `lockdate`,`operdate`,DATE("+visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")+") AS `today` FROM `user_lock` WHERE `siteid`=? AND (`classid`=? OR `classid`=0) AND `lockuserid`=?" || !slices.Equal(args, []any{params[0].Value, params[1].Value, params[2].Value}) {
				t.Fatal(query, args)
			}
		})
	}
}
