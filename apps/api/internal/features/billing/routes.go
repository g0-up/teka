package billing

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the billing period endpoints under /billing-periods
// and the invoice void endpoint under /invoices, all behind authentication
// and center-scope resolution.
func RegisterRoutes(rg *gin.RouterGroup, h *Handler, auth ...gin.HandlerFunc) {
	g := rg.Group("/billing-periods", auth...)
	g.POST("", h.ensurePeriod)
	g.GET("", h.list)
	g.GET("/:id", h.get)
	g.GET("/:id/preview", h.preview)
	g.GET("/:id/blocking-sessions", h.blockingSessions)
	g.POST("/:id/draft", h.draft)
	g.POST("/:id/close", h.close)

	invoices := rg.Group("/invoices", auth...)
	invoices.POST("/:id/void", h.voidInvoice)
	invoices.POST("/:id/adjustments", h.addAdjustment)
	invoices.GET("/:id/adjustments", h.listAdjustments)
	invoices.DELETE("/:id/adjustments/:adjustmentId", h.removeAdjustment)
	invoices.GET("/:id", h.getInvoice)
}

// RegisterCycleRoutes mounts the class-cycle endpoints: reads and opening
// under /classes/:id, a cycle under /billing-cycles, and the cycle invoice
// writes under /invoices.
func RegisterCycleRoutes(rg *gin.RouterGroup, h *CycleHandler, auth ...gin.HandlerFunc) {
	cls := rg.Group("/classes", auth...)
	cls.GET("/:id/cycles", h.listClassCycles)
	cls.POST("/:id/cycles", h.openCycle)
	cls.GET("/:id/cycles/draft", h.draftCycle)
	cls.GET("/:id/cycle-sessions", h.classCycleSessions)
	cls.GET("/:id/tuition/switch-preview", h.switchPreview)

	cycles := rg.Group("/billing-cycles", auth...)
	cycles.GET("/:id", h.getCycle)
	cycles.DELETE("/:id", h.deleteCycle)
	cycles.POST("/:id/invoices", h.addCycleInvoice)

	invoices := rg.Group("/invoices", auth...)
	invoices.POST("/:id/issue", h.issueInvoice)
	invoices.PATCH("/:id/due-date", h.setInvoiceDueDate)
	invoices.DELETE("/:id", h.discardInvoice)
}

// RegisterRefundRoutes mounts the refund endpoints: preview and refund
// under /enrollments/:id, re-payout and cancel under /refunds.
func RegisterRefundRoutes(rg *gin.RouterGroup, h *RefundHandler, auth ...gin.HandlerFunc) {
	enr := rg.Group("/enrollments", auth...)
	enr.GET("/:id/refund-preview", h.preview)
	enr.POST("/:id/refund", h.create)

	refunds := rg.Group("/refunds", auth...)
	refunds.POST("/:id/payout", h.recordPayout)
	refunds.POST("/:id/cancel", h.cancel)
}

// RegisterCatalogRoutes mounts the center billing catalog under
// /billing-catalog behind authentication and center-scope resolution.
func RegisterCatalogRoutes(rg *gin.RouterGroup, h *CatalogHandler, auth ...gin.HandlerFunc) {
	g := rg.Group("/billing-catalog", auth...)
	g.GET("", h.list)
	g.POST("", h.create)
	g.PUT("/:id", h.update)
	g.DELETE("/:id", h.delete)
}
