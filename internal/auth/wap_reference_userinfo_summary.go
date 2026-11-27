package auth

import (
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

// Render projections, not replacements for the original complete DAL models.
// Nil and empty lists differ in the reference ASPX's placeholder branches.
type WAPReferenceUserInfoItem struct {
	ID, ClassID                    int64
	Title, Image, Content, LogInfo legacy.Text
	OperTime                       legacy.CLRDateTimeValue
}

type WAPReferenceUserInfoSummary struct {
	Logs, Rizhi, Album, Guestbook                []WAPReferenceUserInfoItem
	RizhiCount, AlbumCount, GuessBookCount, Fans int64
	ShowClan                                     legacy.Text
}

type WAPReferenceUserInfoListQuery struct {
	Size, Page, Total    int64
	Where, Fields, Order legacy.Text
	Direction            int32
}

type WAPReferenceUserInfoSummarySteps struct {
	CacheGet    func(legacy.Text) (any, error)
	CacheInsert func(legacy.Text, *WAPReferenceUserInfoSummary, time.Time) error
	UTCNow      func() (time.Time, error)
	NewBLL      func(kind string, instance legacy.Text) (any, error)
	List        func(any, WAPReferenceUserInfoListQuery) ([]WAPReferenceUserInfoItem, error)
	Count       func(any, legacy.Text) (int64, error)
	ClanHTML    func() (legacy.Text, error)
}

func WAPReferenceUserInfoSummaryKey(s *WAPReferenceUserInfoState, site, target int64) (legacy.Text, error) {
	if s == nil || s.WAPLoadBodyState == nil {
		return nil, legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	return concatWAPGateText(t("bbs_userinfo_public_summary:"), t(strconv.FormatInt(site, 10)), t(":"), t(strconv.FormatInt(target, 10)), t(":"), s.ClassID, t(":"), s.HTTPStart), nil
}

// Cache only the public summary for 30 absolute seconds after the final read.
// Target records, sensitive fields, per-viewer remarks and tokens never enter it.
func LoadWAPReferenceUserInfoSummary(s *WAPReferenceUserInfoState, site, target int64, p WAPReferenceUserInfoSummarySteps) (err error) {
	defer wapBookActionRecover(&err)
	key := wapBookActionMust(WAPReferenceUserInfoSummaryKey(s, site, target))
	need := referenceUserInfoRun{}.need
	need(p.CacheGet != nil, "public summary Cache get")
	cached := wapBookActionMust(p.CacheGet(key))
	if entry, ok := cached.(*WAPReferenceUserInfoSummary); ok && entry != nil {
		s.Summary = entry
		return nil
	}
	owners := make(map[string]any, 5)
	for _, kind := range []string{"wap_log", "wap_rizhi", "wap_album", "wap2_userGuessBook", "wap_friends"} {
		need(p.NewBLL != nil, "public summary BLL constructor")
		owners[kind] = wapBookActionMust(p.NewBLL(kind, s.InstanceName))
	}
	t := legacy.TextFromString
	siteText, targetText := strconv.FormatInt(site, 10), strconv.FormatInt(target, 10)
	logCondition := t("  siteid=" + siteText + " and oper_userid=" + targetText + " and oper_type=1")
	rizhiCondition := t("ischeck=0 and ishidden=0 and book_type=0 and userid=" + siteText + " and makerid=" + targetText)
	albumCondition := t(" ischeck=0 and ishidden=0  and userid=" + siteText + " and makerid=" + targetText)
	guessBookCondition := t(" ischeck=0 and siteid=" + siteText + " and userid=" + targetText)
	fansCondition := t("siteid=" + siteText + " and friendtype=0 and frienduserid=" + targetText)
	list := func(kind string, size int64, where legacy.Text, total int64) []WAPReferenceUserInfoItem {
		need(!wapNullModelReference(owners[kind]) && p.List != nil, "public summary GetListVo")
		return wapBookActionMust(p.List(owners[kind], WAPReferenceUserInfoListQuery{Size: size, Page: 1, Where: where, Fields: t("*"), Order: t("id"), Total: total, Direction: 1}))
	}
	count := func(kind string, where legacy.Text) int64 {
		need(!wapNullModelReference(owners[kind]) && p.Count != nil, "public summary GetListCount")
		return wapBookActionMust(p.Count(owners[kind], where))
	}
	entry := &WAPReferenceUserInfoSummary{}
	entry.Logs = list("wap_log", 3, logCondition, 3)
	entry.RizhiCount = count("wap_rizhi", rizhiCondition)
	entry.Rizhi = list("wap_rizhi", 3, rizhiCondition, entry.RizhiCount)
	entry.AlbumCount = count("wap_album", albumCondition)
	entry.Album = list("wap_album", 4, albumCondition, entry.AlbumCount)
	entry.GuessBookCount = count("wap2_userGuessBook", guessBookCondition)
	entry.Guestbook = list("wap2_userGuessBook", 3, guessBookCondition, entry.GuessBookCount)
	entry.Fans = count("wap_friends", fansCondition)
	need(p.ClanHTML != nil, "public summary GetClanDataSet/BuildClanHtml")
	entry.ShowClan = wapBookActionMust(p.ClanHTML())
	need(p.UTCNow != nil, "public summary DateTime.UtcNow")
	now := wapBookActionMust(p.UTCNow())
	need(p.CacheInsert != nil, "public summary Cache.Insert")
	wapBookActionMust(true, p.CacheInsert(key, entry, now.Add(30*time.Second)))
	s.Summary = entry
	return nil
}
