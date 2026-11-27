package main

import (
	"github.com/gin-gonic/gin"
	"kelin-go/internal/httpapp"
)

// Call once inside the parent-owned native account route assembly, before the
// handler is wrapped/served. No ASPX alias or legacy fallback is registered.
func installNativeMemberMessageRoutes(engine *gin.Engine, service httpapp.NativeMemberMessageService) error {
	frontend, e := httpapp.NewNativeMemberMessageFrontend(service)
	if e != nil {
		return e
	}
	return frontend.RegisterNativeRoutes(engine)
}
