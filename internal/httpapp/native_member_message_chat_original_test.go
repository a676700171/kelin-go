package httpapp

import (
	"testing"

	"kelin-go/internal/auth"
)

func TestNativeMessageSelfConversationUsesOriginalIncomingBranch(t *testing.T) {
	message := &auth.WAPMessageRecord{UserID: 1001, ToUserID: 1001}
	if nativeMessageChatOutgoing(message, 1001) {
		t.Fatal("source compares ToUserID, not UserID, for self conversation")
	}
	message.ToUserID = 1002
	if !nativeMessageChatOutgoing(message, 1001) {
		t.Fatal("outgoing source branch lost")
	}
}

func TestNativeMessageReplyContextKeepsOriginalRawQueryID(t *testing.T) {
	p := nativeMessageTestPage(t)
	p.idText = "+3"
	reply := nativeMessageReplyContext(p, 3)
	if reply.toIDText != "+3" || reply.idText != "" || reply.toID != 3 {
		t.Fatal("source raw toid was canonicalized")
	}
}
