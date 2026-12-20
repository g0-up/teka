package groupnotice

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the group notice templates and preview behind the
// auth chain (which carries the route policy). The service repeats the owner
// check so the rule holds without HTTP.
func RegisterRoutes(rg *gin.RouterGroup, h *Handler, auth ...gin.HandlerFunc) {
	g := rg.Group("", auth...)
	g.GET("/centers/me/group-notice-templates", h.centerTemplates)
	g.PUT("/centers/me/group-notice-templates/:model", h.saveCenterTemplate)
	g.DELETE("/centers/me/group-notice-templates/:model", h.resetCenterTemplate)
	g.GET("/classes/:id/group-notice-template", h.classTemplate)
	g.PUT("/classes/:id/group-notice-template", h.saveClassTemplate)
	g.DELETE("/classes/:id/group-notice-template", h.resetClassTemplate)
	g.POST("/classes/:id/group-notice/preview", h.preview)
}

// RegisterSendRoutes mounts sending a class's notice, recording a manual
// send, and their history behind the auth chain. sendLimit and manualLimit
// are the per-teacher budgets of the two writes; the service repeats the
// owner check.
func RegisterSendRoutes(rg *gin.RouterGroup, h *SendHandler, sendLimit, manualLimit gin.HandlerFunc, auth ...gin.HandlerFunc) {
	g := rg.Group("", auth...)
	g.GET("/classes/:id/group-notices", h.history)
	g.POST("/classes/:id/group-notices", sendLimit, h.send)
	g.POST("/classes/:id/group-notices/manual", manualLimit, h.recordManual)
}
