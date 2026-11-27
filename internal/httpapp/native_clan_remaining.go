package httpapp

import (
	"context"
	"errors"
	"net/http"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativeClanRemainingKind(kind frontend.ClanPageKind) bool {
	switch kind {
	case frontend.ClanArena, frontend.ClanArenaChat, frontend.ClanChat, frontend.ClanPrivateChat, frontend.ClanDeleteChat, frontend.ClanAttack, frontend.ClanBuyMembers, frontend.ClanBuyPower, frontend.ClanBuyAdminPower:
		return true
	default:
		return false
	}
}

func (s *NativeClanService) resolveRemainingClanPage(ctx context.Context, r *http.Request, out frontend.ClanPageResult, view frontend.ClanPageView, page nativeMemberResolvedPage, class auth.ClassInfo, session *ASPNETSession, values legacy.RequestValues, read func(string) (legacy.Text, error), receipts *[]repository.NativeClanReceipt) (result frontend.ClanPageResult, err error) {
	if !nativeClanRemainingKind(view.Kind) {
		return out, repository.ErrNativeClan
	}
	var lease *repository.NativeClanLease
	defer func() {
		if lease != nil {
			err = errors.Join(err, lease.Close())
		}
	}()
	open := func(command bool) (*repository.NativeClanLease, error) {
		if lease != nil {
			return nil, repository.ErrNativeClan
		}
		var e error
		lease, e = s.Store.Open(ctx, command)
		return lease, e
	}
	var step nativeClanAdminStep
	mode := frontend.ClanBodyWhole
	if _, purchase := nativeClanPurchaseKind(view.Kind); purchase {
		step, mode, err = s.purchasePage(ctx, r, view, page, session, values, read, open, receipts)
	} else {
		switch view.Kind {
		case frontend.ClanArena:
			step, err = s.arenaPage(ctx, r, view, page, class, session, values, read, open, receipts)
		case frontend.ClanArenaChat, frontend.ClanChat:
			step, err = s.conversationPage(ctx, r, view, page, class, session, values, read, open, receipts)
		case frontend.ClanPrivateChat:
			step, err = s.privateChatPage(ctx, r, view, page, session, values, read, open, receipts)
		case frontend.ClanDeleteChat:
			mode = frontend.ClanBodyDirect
			step, err = s.deleteChatPage(r, view, page, session, values, read, open, receipts)
		case frontend.ClanAttack:
			mode = frontend.ClanBodyDirect
			step, err = s.attackPage(ctx, r, view, page, session, values, read, open, receipts)
		default:
			return out, repository.ErrNativeClan
		}
	}
	if err != nil {
		return out, err
	}
	switch step.Terminal {
	case nativeClanAdminLogin:
		return nativeClanOriginalLoginResult(out, page, step.BackURL)
	case nativeClanAdminTip:
		terminal, e := s.prepareClanTerminal(ctx, r, page, values, class, view.Kind, step.Message, step.BackURL, nil)
		if e != nil {
			return out, e
		}
		out.Status, out.View, out.Terminal = http.StatusOK, frontend.ClanPageView{}, terminal
		return out, nil
	case "":
		if err = frontend.ValidateClanPageView(step.View); err != nil {
			return out, err
		}
		s.bindFrame(r, page, values, class, step.View, mode)
		out.Status, out.View = http.StatusOK, step.View
		return out, nil
	default:
		return out, repository.ErrNativeClan
	}
}
