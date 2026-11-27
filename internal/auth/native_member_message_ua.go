package auth

import "kelin-go/internal/legacy"

type NativeMemberMessageUARecord struct {
	NameCN, NameEN, Mode, Remark legacy.Text
}
