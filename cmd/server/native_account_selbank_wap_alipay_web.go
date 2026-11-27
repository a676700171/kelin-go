package main

import (
	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
)

// ADD only after the sealed real WEB registrar is installed. The same banktype
// does not admit WAP; settlement configuration is deliberately not inspected.
func (r *nativeAccountAlipayWAPRegistrar) nativeSelBankWAPOwns(engine *gin.Engine, path string) bool {
	return r != nil && r.engine == engine && path == frontend.NativeAlipayWAPEntryPath && r.active()
}

var _ nativeAccountSelBankWAPChildOwner = (*nativeAccountAlipayWAPRegistrar)(nil)
