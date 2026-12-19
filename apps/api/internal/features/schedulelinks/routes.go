package schedulelinks

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the owner's link management under the class.
func RegisterRoutes(rg *gin.RouterGroup, h *Handler, auth ...gin.HandlerFunc) {
	g := rg.Group("", auth...)
	g.GET("/classes/:id/schedule-link", h.get)
	g.POST("/classes/:id/schedule-link", h.issue)
	g.DELETE("/classes/:id/schedule-link", h.revoke)
}

// RegisterPublicRoutes mounts the unauthenticated read. limits run before the
// handler; the caller chooses them because only it knows whether a client
// address can be trusted behind the proxy.
func RegisterPublicRoutes(rg *gin.RouterGroup, h *Handler, limits ...gin.HandlerFunc) {
	chain := append([]gin.HandlerFunc{noStore}, limits...)
	rg.POST("/schedule-links/view", append(chain, h.view)...)
}

// noStore runs first so a limiter's 429 is no more cacheable than the
// calendar itself: the answer changes when a session is cancelled or moved,
// and anyone with the link can reach it.
func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Next()
}
