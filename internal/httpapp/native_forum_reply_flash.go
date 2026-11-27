package httpapp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"

	"kelin-go/internal/auth"
)

// One-shot native redirect display state is scoped to the admitted actor and
// exact original list query. It never contains a secret or grants write access.
type nativeReplyFlash struct {
	SiteID, ClassID, PostID                         int64
	UserIDText, BackURL, Code, Message, ContinueURL string
	Content, Face                                   string
	Floor, ReplyID, ToUserID                        int64
	SendMessage, SendMessage2                       bool
	TaskCompleted                                   bool
	RefreshSeconds                                  int
}

func nativeReplyFlashKey(p nativeReplyPage) string {
	hash := sha256.Sum256([]byte(p.backURL))
	return "NativeForumReply:Flash:" + p.page.context.SiteID + ":" + p.page.context.ClassID + ":" + strconv.FormatInt(p.query.PostID, 10) + ":" + nativeForumDetailUserText(p.page) + ":" + hex.EncodeToString(hash[:])
}
func nativeReplyFlashSave(p nativeReplyPage, out NativeForumReplyWriteResult) error {
	flash := nativeReplyFlash{SiteID: p.query.SiteID, ClassID: p.query.ClassID, PostID: p.query.PostID, UserIDText: nativeForumDetailUserText(p.page), BackURL: p.backURL, Code: out.Code, Message: out.Message, ContinueURL: out.ContinueURL, RefreshSeconds: out.RefreshSeconds, TaskCompleted: out.TaskCompleted}
	if out.Code != "OK" {
		content, err := p.read("content")
		if err != nil {
			return err
		}
		face, err := p.read("face")
		if err != nil {
			return err
		}
		send, err := p.read("sendmsg")
		if err != nil {
			return err
		}
		send2, err := p.read("sendmsg2")
		if err != nil {
			return err
		}
		flash.Content, flash.Face, flash.SendMessage, flash.SendMessage2 = content.String(), face.String(), send.String() == "1", send2.String() == "1"
		flash.Floor, flash.ReplyID, flash.ToUserID = p.floor, p.replyID, p.toUser
	}
	bytes, err := json.Marshal(flash)
	if err != nil {
		return err
	}
	if !p.session.SetString(nativeReplyFlashKey(p), string(bytes)) {
		return auth.ErrNativeForumReply
	}
	return nil
}
func nativeReplyFlashLoad(p nativeReplyPage) (*nativeReplyFlash, error) {
	value, ok := p.session.GetString(nativeReplyFlashKey(p))
	if !ok || value == "" {
		return nil, nil
	}
	var flash nativeReplyFlash
	if len(value) > 4<<20 || json.Unmarshal([]byte(value), &flash) != nil || flash.SiteID != p.query.SiteID || flash.ClassID != p.query.ClassID || flash.PostID != p.query.PostID || flash.UserIDText != nativeForumDetailUserText(p.page) || flash.BackURL != p.backURL {
		return nil, auth.ErrNativeForumReply
	}
	if flash.ReplyID < 0 || flash.ToUserID < 0 || (flash.Floor == 0 || flash.ReplyID == 0) && (flash.ReplyID != 0 || flash.ToUserID != 0) {
		return nil, auth.ErrNativeForumReply
	}
	return &flash, nil
}
func nativeReplyFlashConsume(p nativeReplyPage) error {
	if !p.session.SetString(nativeReplyFlashKey(p), "") {
		return auth.ErrNativeForumReply
	}
	return nil
}
