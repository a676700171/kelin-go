package auth

import "strconv"

// The original checks the site-wide joined-family cap before duplication.
// It does not check this family's member capacity during approval.
func NativeClanReviewInfo(user string, total, maximum, same int64) string {
	if total >= maximum {
		return "\u4f1a\u5458ID:" + user + "\u5df2\u7ecf\u52a0\u5165\u4e86" + strconv.FormatInt(total, 10) + "\u4e2a\u5bb6\u65cf\uff0c\u7cfb\u7edf\u9650\u5b9a\u6700\u591a\u4e3a:" + strconv.FormatInt(maximum, 10) + "\u4e2a"
	}
	if same > 0 {
		return "\u4f1a\u5458ID:" + user + "\u5df2\u7ecf\u5728\u672c\u5bb6\u65cf\u6210\u5458\u4e2d\u4e86\u3002"
	}
	return ""
}
