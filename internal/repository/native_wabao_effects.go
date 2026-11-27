package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type NativeWaBaoSQLEffects struct{ Repository NativeWaBaoRepository }

var _ auth.NativeWaBaoEffects = NativeWaBaoSQLEffects{}

func nativeWaBaoLeft(value string, count int) string {
	units := legacy.TextFromString(value)
	if len(units) > count {
		units = units[:count]
	}
	return units.String()
}

func (s NativeWaBaoSQLEffects) SaveWaBaoBank(ctx context.Context, entry auth.NativeWaBaoBankEntry) error {
	_, err := s.Repository.exec(ctx, nativeBankLogInsertSQL, entry.SiteID, entry.UserID, nativeWaBaoLeft(entry.Title, 10), entry.Money, entry.OperatorID, entry.OperatorName, nativeWaBaoLeft(entry.Remark, 200), entry.IP, entry.UserID, entry.SiteID)
	return err
}

func (s NativeWaBaoSQLEffects) SaveWaBaoMessage(ctx context.Context, message auth.NativeWaBaoMessage) error {
	query := "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`tonickname`,`isnew`,`issystem`,`addtime`) VALUES (?,?,?,?,?,?,?,1,1," + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + ")"
	_, err := s.Repository.exec(ctx, query, message.SiteID, message.SiteID, message.Sender, message.Title, message.Content, message.UserID, "")
	return err
}

func (s NativeWaBaoSQLEffects) WaBaoUserAction(ctx context.Context, actor auth.NativeWaBaoActor, action int) error {
	if action != 14 {
		return auth.ErrNativeWaBaoDependency
	}
	if actor.UserID == 0 {
		return nil
	}
	if !actor.ActionStateRead {
		return auth.ErrNativeWaBaoDependency
	}
	if actor.ActionTime.Format("2006-01-02") != actor.Now.Format("2006-01-02") {
		return nil
	}
	_, err := s.Repository.exec(ctx, "UPDATE `wap_action` SET state=(CASE WHEN (numFinish+1)>=num THEN 1 ELSE 0 END),numFinish=numFinish+1 WHERE siteid=? AND userid=? AND issystem=0 AND actionID=?", actor.SiteID, actor.UserID, action)
	if err != nil {
		return err
	}
	if actor.ActionState != "0" {
		return nil
	}
	count, err := s.Repository.count(ctx, "SELECT COUNT(*) FROM `wap_action` WHERE siteid=? AND userid=? AND issystem=0 AND state=1", actor.SiteID, actor.UserID)
	if err != nil {
		return err
	}
	slots := strings.Split(actor.SiteVersion, "|")
	values := [3]string{}
	for i := range values {
		if 36+i < len(slots) {
			values[i] = slots[36+i]
		}
		if !auth.WaBaoNumeric(values[i]) {
			values[i] = "0"
		}
	}
	if values[0] == "0" || values[0] != strconv.FormatInt(count, 10) {
		return nil
	}
	// Original IsNumeric rejects a leading minus and requires Int64.Parse.
	// Preserve accepted text in the reached SQL expression, without reformatting.
	_, err = s.Repository.exec(ctx, "UPDATE `user` SET money=money+("+values[1]+"),expR=expR+("+values[2]+"),actionstate=1 WHERE siteid=? AND userid=?", actor.SiteID, actor.UserID)
	if err != nil {
		return err
	}
	date, err := legacy.CLRBusinessDateTime(actor.Now, 0)
	if err != nil {
		return err
	}
	text, err := legacy.FormatCLRVisitGeneralDateZhCN(date)
	if err != nil {
		return err
	}
	err = s.SaveWaBaoBank(ctx, auth.NativeWaBaoBankEntry{SiteID: actor.SiteID, UserID: actor.UserID, OperatorID: actor.UserID, OperatorName: actor.Nickname, Title: "\u5b8c\u6210\u4efb\u52a1", Money: values[1], Remark: "\u5b8c\u6210\u65f6\u95f4[" + text.String() + "]", IP: actor.IP})
	if err != nil {
		return err
	}
	return &auth.NativeWaBaoActionNotice{Message: fmt.Sprintf("\u606d\u559c\u60a8\u4eca\u5929\u5b8c\u6210%s\u4e2a\u4efb\u52a1\uff0c\u9001%s:%s\u4e2a\uff1b\u9001\u7ecf\u9a8c:%s\u4e2a\u3002", values[0], actor.MoneyName, values[1], values[2])}
}
