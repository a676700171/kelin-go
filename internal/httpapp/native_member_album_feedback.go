package httpapp

import "kelin-go/internal/frontend"

func nativeAlbumOriginalFeedback(f nativeAlbumFrame, kind frontend.MemberAlbumKind, operation, info string) string {
	message := nativeAlbumFeedback(info)
	if info == "WAITING" {
		message = "\u8bf7\u518d\u8fc7" + f.wait.String() + "\u79d2\u540e\u64cd\u4f5c\uff01"
	}
	if info == "ERR_FORMAT" {
		message = "\u53d6\u5230\u975e\u6cd5\u503c:\u201c$$(\u201d\u8bf7\u66f4\u6362\u624b\u673a\u6d4f\u89c8\u5668\u6216\u91cd\u65b0\u7f16\u8f91\uff01"
	}
	if info == "REPEAT" {
		message = "\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9\uff01"
	}
	switch kind {
	case frontend.MemberAlbumEdit:
		if info == "OK" {
			message = "\u4fee\u6539\u6210\u529f\uff01"
		} else {
			message = info
		}
	case frontend.MemberAlbumMove:
		if info == "OK" {
			message = "\u8f6c\u79fb\u6210\u529f\uff01"
		} else if info == "NULL" {
			message = "\u8bf7\u9009\u62e9\u5206\u7c7b\uff01"
		}
	case frontend.MemberAlbumDelete, frontend.MemberAlbumCategoryDelete:
		if info == "OK" {
			message = "\u5220\u9664\u6210\u529f\uff01"
		}
	case frontend.MemberAlbumCategories, frontend.MemberAlbumCategoryEdit:
		if info == "NULL" {
			message = "\u4e0d\u80fd\u4e3a\u7a7a\uff01"
		}
	case frontend.MemberAlbumReplies:
		if info == "OK" {
			message = "\u53d1\u8868\u6210\u529f\uff01"
		}
	case frontend.MemberAlbumDetail:
		if info == "OK" {
			message = "\u53d1\u8868\u6210\u529f\uff01"
			if operation == "addhead" {
				message = "\u5c06\u7b2c\u4e00\u5f20\u56fe\u7247\u8bbe\u7f6e\u6210\u6211\u7684\u5934\u50cf\u6210\u529f\uff01"
			}
		}
	case frontend.MemberAlbumUpload:
		site := f.page.envelope.Site
		if site == nil {
			return message
		}
		switch info {
		case "OK":
			message = "\u4e0a\u4f20\u6210\u529f\uff01\u56fe\u7247\u5730\u5740\uff1a"
		case "NULL":
			message = "\u6807\u9898\u4e0d\u80fd\u5c0f\u4e8e2\u4e2a\u5b57\u7b26\uff01"
		case "EXTERR":
			message = "\u4e0a\u4f20\u6587\u4ef6\u683c\u5f0f\u9519\u8bef\uff0c\u53ea\u5141\u8bb8\u4e0a\u4f20\uff1a" + site.UpFileType
		case "MAXFILE":
			message = "\u4f60\u4e0a\u4f20\u7684\u5355\u4e2a\u6587\u4ef6\u603b\u5927\u5c0f\u8d85\u51fa\u4e86\u6700\u5927\u9650\u5236" + nativeAlbumNumber(site.MaxFileSize) + "KB"
		case "NOTSPACE":
			message = "\u7f51\u7ad9\u603b\u7a7a\u95f4\u5df2\u7ecf\u5927\u4e8e\u7cfb\u7edf\u5206\u914d\u7ed9\u6b64\u7f51\u7ad9\u7684\u6700\u5927\u7a7a\u95f4\u4e86\uff0c\u7f51\u7ad9\u7a7a\u95f4\uff1a" + nativeAlbumNumber(site.SiteSpace) + "M\uff1b\u6b64\u7f51\u7ad9\u5df2\u4f7f\u7528\uff1a" + nativeAlbumNumber(site.MySpace) + "KB"
		case "LOCK":
			message = "\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u5e16\u89c4\u5219\uff01"
		}
	}
	return message
}
