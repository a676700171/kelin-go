package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type adminForumBackend interface {
	Classes(context.Context, int64) ([]repository.AdminForumClass, error)
	List(context.Context, int64, repository.AdminForumFilter) (repository.AdminForumList, error)
	Post(context.Context, int64, int64) (*repository.AdminForumPost, error)
	SiteAudit(context.Context, int64) (bool, error)
	SetFlag(context.Context, int64, int64, int64, string, int) (bool, error)
	SetLock(context.Context, repository.AdminForumActor, repository.AdminForumPost, int, string) (bool, error)
	SoftDelete(context.Context, repository.AdminForumActor, repository.AdminForumPost, int, string) (bool, error)
}

func (f LegacyFlow) ServeAdminForum(ctx context.Context, r *http.Request) (Response, error) {
	backend := repository.AdminForumRepository{DB: f.Users.DB, Timeout: f.Users.Timeout}
	return f.serveAdminForumWithBackend(ctx, r, backend, func(kind auth.SIDCacheKind, key string) error {
		if f.WAPCache == nil {
			return errors.New("forum cache is unavailable")
		}
		return f.WAPCache.ClearText(kind, legacy.TextFromString(key))
	})
}

func adminForumManager(userID, level, admin string) bool {
	return (legacy.ManagerContext{UserID: userID, Role: level, ClassAdmin: admin, Path: "/bbs/userlist.aspx"}).ManagerAllowed("04")
}

func (f LegacyFlow) serveAdminForumWithBackend(ctx context.Context, r *http.Request, backend adminForumBackend, clear func(auth.SIDCacheKind, string) error) (Response, error) {
	page, err := f.openAdminPageCharset(r, "utf-8")
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	level, _ := page.session.GetString("Cache:ManagerLvl")
	siteText, _ := page.session.GetString("Cache:SiteId")
	userText, _ := page.session.GetString("Cache:UserID")
	siteID, siteErr := legacy.ParseInt64(siteText)
	userID, userErr := legacy.ParseInt64(userText)
	if level == "" || siteErr != nil || userErr != nil || siteID <= 0 || userID <= 0 {
		return page.redirect("/admin/login.html"), nil
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		response := page.htmlResponse("仅支持 GET 和 POST。")
		response.Status = http.StatusMethodNotAllowed
		return response, nil
	}
	view := render.AdminForumPage{SiteID: strconv.FormatInt(siteID, 10), CanAudit: level == "00" || level == "01"}
	respond := func(status int) Response {
		response := page.htmlResponse(render.AdminForum(view))
		response.Status = status
		return response
	}
	classes, err := backend.Classes(ctx, siteID)
	if err != nil {
		return Response{}, err
	}
	global := adminForumManager(userText, level, "")
	view.Filter.Restricted = true
	for _, c := range classes {
		if global || adminForumManager(userText, level, c.Admin) {
			view.Classes = append(view.Classes, c)
			view.Filter.AllowedClasses = append(view.Filter.AllowedClasses, c.ID)
		}
	}
	if !global && len(view.Classes) == 0 {
		view.Error = "无权管理当前网站的论坛。"
		return respond(http.StatusForbidden), nil
	}
	token, _ := page.session.GetString("AdminForum:CSRF")
	if token == "" {
		var data [32]byte
		if _, err = rand.Read(data[:]); err != nil {
			return Response{}, err
		}
		token = hex.EncodeToString(data[:])
		if !page.session.SetString("AdminForum:CSRF", token) {
			return Response{}, ErrCompatibilityPending
		}
	}
	view.Token = token
	q := r.URL.Query()
	view.Filter.Keyword, view.Filter.Status = q.Get("q"), q.Get("status")
	if view.Filter.Status == "" {
		view.Filter.Status = "active"
	}
	parse := func(name string, defaultValue int64) (int64, error) {
		if q.Get(name) == "" {
			return defaultValue, nil
		}
		return strconv.ParseInt(q.Get(name), 10, 64)
	}
	classID, err := parse("classid", 0)
	if err != nil || classID < 0 {
		view.Error = "栏目 ID 无效。"
		return respond(http.StatusBadRequest), nil
	}
	view.Filter.ClassID = classID
	pageNumber, err := parse("page", 1)
	if err != nil || pageNumber < 1 || pageNumber > 2147483647 {
		view.Error = "页码无效。"
		return respond(http.StatusBadRequest), nil
	}
	view.Filter.Page = int(pageNumber)
	pageSize, err := parse("pagesize", 20)
	if err != nil || pageSize < 1 || pageSize > 100 {
		view.Error = "每页数量应为 1 到 100。"
		return respond(http.StatusBadRequest), nil
	}
	view.Filter.PageSize = int(pageSize)
	if classID > 0 {
		found := false
		for _, c := range view.Classes {
			if c.ID == classID {
				found = true
			}
		}
		if !found {
			view.Error = "无权访问该论坛栏目。"
			return respond(http.StatusForbidden), nil
		}
	}
	if err := repository.ValidateAdminForumFilter(siteID, view.Filter); err != nil {
		view.Error = "搜索条件无效。"
		return respond(http.StatusBadRequest), nil
	}
	if view.Filter.Keyword != "" {
		if f.WAPSettings == nil {
			return Response{}, ErrCompatibilityPending
		}
		filtered, err := auth.BasePageToHtm(legacy.TextFromString(view.Filter.Keyword), auth.BasePageToHtmSteps{Config: f.WAPSettings.GetAppString})
		if err != nil {
			return Response{}, err
		}
		storageKeyword := filtered.String()
		view.Filter.StorageKeyword = &storageKeyword
	}
	status := http.StatusOK
	if r.Method == http.MethodPost {
		if subtle.ConstantTimeCompare([]byte(page.values.Form.Get("csrf").String()), []byte(token)) != 1 {
			view.Error = "表单已失效，请重新读取页面。"
			return respond(http.StatusForbidden), nil
		}
		id, idErr := strconv.ParseInt(page.values.Form.Get("id").String(), 10, 64)
		if idErr != nil || id <= 0 {
			view.Error = "帖子 ID 无效。"
			return respond(http.StatusBadRequest), nil
		}
		action := page.values.Form.Get("action").String()
		switch action {
		case "top", "untop", "good", "ungood", "approve", "pending", "lock", "unlock", "softdelete":
		default:
			view.Error = "此操作尚未接入。"
			return respond(http.StatusBadRequest), nil
		}
		post, readErr := backend.Post(ctx, siteID, id)
		if errors.Is(readErr, repository.ErrAdminForumNotFound) || readErr == nil && post == nil {
			view.Error = "帖子不存在于当前网站。"
			return respond(http.StatusNotFound), nil
		}
		if readErr != nil {
			return Response{}, readErr
		}
		if post.ID != id || post.SiteID != siteID || !adminForumManager(userText, level, post.ClassAdmin) {
			view.Error = "无权管理该帖子。"
			return respond(http.StatusForbidden), nil
		}
		// The class must be a current-site forum, not another module with a post ID.
		knownClass := false
		for _, c := range view.Classes {
			if c.ID == post.ClassID {
				knownClass = true
			}
		}
		if !knownClass {
			view.Error = "帖子栏目不是有权管理的论坛。"
			return respond(http.StatusForbidden), nil
		}
		if post.Check == 2 {
			view.Error = "帖子已经删除，不支持此操作。"
			return respond(http.StatusConflict), nil
		}
		if action == "approve" || action == "pending" {
			if !view.CanAudit {
				view.Error = "审核需要站长或超级管理员权限。"
				return respond(http.StatusForbidden), nil
			}
			forced, err := backend.SiteAudit(ctx, siteID)
			if err != nil {
				return Response{}, err
			}
			if forced && level != "00" {
				view.Error = "超级管理员要求网站内容审核，请联系超级管理员。"
				return respond(http.StatusForbidden), nil
			}
		}
		reason := page.values.Form.Get("reason").String()
		if len(legacy.TextFromString(reason)) > 1000 {
			view.Error = "理由最多 1000 个 UTF-16 字符单位。"
			return respond(http.StatusBadRequest), nil
		}
		if action == "lock" || action == "softdelete" {
			if f.WAPSettings == nil {
				return Response{}, ErrCompatibilityPending
			}
			filtered, err := auth.BasePageToHtm(legacy.TextFromString(reason), auth.BasePageToHtmSteps{Config: f.WAPSettings.GetAppString})
			if err != nil {
				return Response{}, err
			}
			reason = filtered.String()
		}
		nickname, _ := page.session.GetString("Cache:NickName")
		ip, _, splitErr := net.SplitHostPort(r.RemoteAddr)
		if splitErr != nil {
			ip = r.RemoteAddr
		}
		actor := repository.AdminForumActor{SiteID: siteID, UserID: userID, Nickname: nickname, IP: ip, Now: f.clock()}
		cache := func(temp, bestEffort bool) error {
			if clear == nil {
				return errors.New("forum cache is unavailable")
			}
			var failures []error
			for _, prefix := range []string{"bbs", "bbsTop"} {
				if err := clear(auth.SIDCacheBBS, prefix+strconv.FormatInt(siteID, 10)+strconv.FormatInt(post.ClassID, 10)); err != nil {
					if !bestEffort {
						return err
					}
					failures = append(failures, err)
				}
			}
			if temp {
				if err := clear(auth.SIDCacheTemp, "bbsTotal"+strconv.FormatInt(siteID, 10)+strconv.FormatInt(post.ClassID, 10)); err != nil {
					failures = append(failures, err)
				}
			}
			return errors.Join(failures...)
		}
		var changed bool
		var mutationErr error
		switch action {
		case "top", "untop":
			value := 0
			if action == "top" {
				value = 1
			}
			changed, mutationErr = backend.SetFlag(ctx, siteID, id, post.ClassID, "top", value)
		case "good", "ungood":
			value := 0
			if action == "good" {
				value = 1
			}
			changed, mutationErr = backend.SetFlag(ctx, siteID, id, post.ClassID, "good", value)
		case "approve", "pending":
			value := 0
			if action == "pending" {
				value = 1
			}
			changed, mutationErr = backend.SetFlag(ctx, siteID, id, post.ClassID, "check", value)
		case "lock", "unlock":
			if err := cache(false, false); err != nil {
				return Response{}, err
			}
			value := 0
			if action == "lock" {
				value = 1
			}
			changed, mutationErr = backend.SetLock(ctx, actor, *post, value, reason)
		case "softdelete":
			sub, err := strconv.Atoi(page.values.Form.Get("sub").String())
			if err != nil || sub < 0 || sub > 2 {
				view.Error = "删帖扣分选项无效。"
				return respond(http.StatusBadRequest), nil
			}
			changed, mutationErr = backend.SoftDelete(ctx, actor, *post, sub, reason)
		}
		var partial *repository.AdminForumPartialError
		potentialWrite := errors.As(mutationErr, &partial)
		if changed && (action == "softdelete" || potentialWrite && (action == "lock" || action == "unlock")) {
			if err := cache(action == "softdelete", true); err != nil {
				mutationErr = errors.Join(mutationErr, &repository.AdminForumPartialError{Stage: "cache", Err: err})
			}
		}
		if mutationErr != nil {
			status = http.StatusInternalServerError
			view.Error = "操作失败，请重新读取并检查服务器日志。"
			var partial *repository.AdminForumPartialError
			if errors.As(mutationErr, &partial) {
				if partial.Stage == "post row count" {
					view.Error = "写入命令已执行，但影响行数不明，可能已部分写入；不要直接重试，请先重新读取。"
				} else {
					view.Error = "部分操作已写入，后续步骤失败；不要直接重试，请先重新读取。"
				}
			} else if errors.Is(mutationErr, repository.ErrAdminForumState) {
				status = http.StatusConflict
				view.Error = "帖子状态已变化或不允许此操作，请重新读取。"
			} else if errors.Is(mutationErr, repository.ErrAdminForumInput) {
				status = http.StatusBadRequest
				view.Error = "操作参数或原扣分规则无效，未确认成功。"
			}
		} else if changed {
			view.Message = "操作成功，已重新读取当前网站帖子。"
		} else {
			view.Message = "状态未改变，已重新读取。"
		}
	}
	view.List, err = backend.List(ctx, siteID, view.Filter)
	if errors.Is(err, repository.ErrAdminForumInput) {
		view.Error = "搜索条件无效。"
		return respond(http.StatusBadRequest), nil
	}
	if err != nil {
		return Response{}, err
	}
	return respond(status), nil
}
