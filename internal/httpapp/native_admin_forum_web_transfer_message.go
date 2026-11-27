package httpapp

import (
	"strconv"
	"strings"
)

func nativeAdminForumWebTransferCommand(command string) bool {
	return command == "myitem" || command == "mytopic"
}

func nativeAdminForumWebTransferMessage(request NativeAdminForumWebContentScopedCommandRequest, result NativeAdminForumWebContentScopedCommandResult) string {
	if !nativeAdminForumWebTransferCommand(request.Command) || request.Selection == "" || len(result.Entries) == 0 {
		return ""
	}
	matched := int64(0)
	returned := false
	for _, entry := range result.Entries {
		if entry.Attempted && entry.Confirmed {
			matched += entry.Matched
			returned = true
		}
	}
	if !returned {
		return ""
	}
	// Preserve original Split length, including duplicate IDs and a trailing
	// empty item. It is not a count of distinct existing rows.
	total := int64(len(strings.Split(request.Selection, ",")))
	return "\u6210\u529f\u8f6c\u79fb\uff1a" + strconv.FormatInt(matched, 10) + "\u6761\u8bb0\u5f55,\u5df2\u5b58\u5728" + strconv.FormatInt(total-matched, 10) + "\u6761\uff01"
}
