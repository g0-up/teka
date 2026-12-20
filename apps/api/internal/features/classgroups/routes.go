package classgroups

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the class's Zalo group behind the auth chain (which
// carries the route policy). The service repeats the owner check so the rule
// holds without HTTP. listLimit and bindLimit guard the two routes that call
// Zalo, each with its own budget.
func RegisterRoutes(rg *gin.RouterGroup, h *Handler, listLimit, bindLimit gin.HandlerFunc, auth ...gin.HandlerFunc) {
	g := rg.Group("", auth...)
	g.GET("/classes/:id/zalo-group", h.get)
	g.GET("/classes/:id/zalo-group/candidates", noStore, listLimit, h.candidates)
	g.PUT("/classes/:id/zalo-group", bindLimit, h.bind)
	g.DELETE("/classes/:id/zalo-group", h.unbind)
}

// noStore runs before the limiter so neither the owner's group list nor a
// 429 in its place is kept by any cache.
func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Next()
}
