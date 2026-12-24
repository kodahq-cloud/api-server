package http

import (
	"github.com/kodahq-cloud/api-server/internal/platform/http/handler"
	customMiddleware "github.com/kodahq-cloud/api-server/internal/platform/http/middleware"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	"github.com/go-chi/chi/v5"
)

// Deps are the handlers of the global "platform" module. Everything
// here is product-agnostic and shared by Koda API, Koda DB, and future apps.
type Deps struct {
	UserHandler     *handler.UserHandler
	AuthHandler     *handler.AuthHandler
	InvoiceHandler  *handler.InvoiceHandler
	ReleaseHandler  *handler.ReleaseHandler
	PaymentHandler  *handler.PaymentHandler
	AdminHandler    *handler.AdminHandler
	FeedbackHandler *handler.FeedbackHandler
	VoucherHandler   *handler.VoucherHandler
	BlogHandler      *handler.BlogHandler
	ProductHandler   *handler.ProductHandler
	TokenMaker       ports.TokenMaker
	SessionValidator ports.SessionValidator
}

// RegisterRoutes mounts the platform module routes on r.
func RegisterRoutes(r chi.Router, d Deps) {
	paymentHandler, adminHandler, releaseHandler := d.PaymentHandler, d.AdminHandler, d.ReleaseHandler
	invoiceHandler, feedbackHandler, voucherHandler := d.InvoiceHandler, d.FeedbackHandler, d.VoucherHandler
	blogHandler := d.BlogHandler
	productHandler := d.ProductHandler
	authHandler, userHandler, tokenMaker := d.AuthHandler, d.UserHandler, d.TokenMaker

	// Payment Endpoints
	if paymentHandler != nil {
		r.Get("/payment", paymentHandler.GetPaymentMethods)
		r.Post("/api/billing/duitku/callback", paymentHandler.HandleDuitkuCallback)
		r.Post("/api/billing/duitku/calback", paymentHandler.HandleDuitkuCallback)
		r.Post("/billing/duitku/callback", paymentHandler.HandleDuitkuCallback)
		r.Post("/billing/duitku/calback", paymentHandler.HandleDuitkuCallback)
	}

	// Public Web Analytics Endpoint
	if adminHandler != nil {
		r.Post("/analytics/visit", adminHandler.RecordVisit)
	}

	// Public Release / Download Endpoints
	if releaseHandler != nil {
		r.Route("/releases", func(r chi.Router) {
			r.Get("/latest", releaseHandler.GetLatestRelease)
			r.Get("/version/{version}", releaseHandler.GetReleaseByVersion)
			r.Get("/", releaseHandler.ListReleases)
			r.Post("/download/{id}/track", releaseHandler.TrackDownload)
			r.Post("/publish", releaseHandler.PublishRelease)
		})
	}

	// Public Pricing Plans Endpoint
	if invoiceHandler != nil {
		r.Get("/plans", invoiceHandler.GetPlans)
	}

	// Public Products Catalog Endpoint
	if productHandler != nil {
		r.Get("/products", productHandler.ListPublicProducts)
	}

	// Public Blog Endpoints
	if blogHandler != nil {
		r.Route("/blog", func(r chi.Router) {
			r.Get("/", blogHandler.ListPublishedPosts)
			r.Get("/tags", blogHandler.ListPublishedTags)
			r.Get("/media/{id}", blogHandler.GetMedia)
			r.Get("/{slug}", blogHandler.GetPublishedPostBySlug)
		})
	}

	r.Route("/auth", func(r chi.Router) {
		r.Post("/register", authHandler.Register)
		r.Post("/login", authHandler.Login)
		r.Post("/refresh", authHandler.RefreshToken)
		r.Post("/verify-otp", authHandler.VerifyOTP)
		r.Post("/resend-otp", authHandler.ResendOTP)
		r.Post("/forgot-password", authHandler.ForgotPassword)
		r.Post("/reset-password", authHandler.ResetPassword)
	})

	// Protected platform endpoints requiring PASETO token
	r.Group(func(r chi.Router) {
		r.Use(customMiddleware.AuthMiddleware(tokenMaker, d.SessionValidator))
		r.Get("/me", userHandler.GetMe)

		// Invoice endpoints
		if invoiceHandler != nil {
			r.Post("/workspaces/{id}/invoices", invoiceHandler.CreateInvoice)
			r.Get("/workspaces/{id}/invoices", invoiceHandler.ListWorkspaceInvoices)
			r.Get("/invoices/{id}", invoiceHandler.GetInvoiceByID)
		}

		// Feedback endpoints
		if feedbackHandler != nil {
			r.Post("/feedbacks", feedbackHandler.CreateFeedback)
			r.Get("/feedbacks", feedbackHandler.ListMyFeedbacks)
			r.Get("/feedbacks/{id}", feedbackHandler.GetMyFeedbackDetail)
			r.Post("/feedbacks/{id}/reply", feedbackHandler.ReplyMyFeedback)
		}
	})

	// Admin REST API
	r.Route("/admin", func(r chi.Router) {
		if adminHandler != nil {
			r.Post("/login", adminHandler.Login)
			r.Post("/refresh", adminHandler.RefreshToken)
			r.Post("/logout", adminHandler.Logout)
		}

		r.Group(func(r chi.Router) {
			r.Use(customMiddleware.AdminAuthMiddleware(tokenMaker))

			if adminHandler != nil {
				r.Get("/me", adminHandler.GetMe)
				r.Put("/me", adminHandler.UpdateMe)
				r.Patch("/me", adminHandler.UpdateMe)
				r.Put("/me/password", adminHandler.ChangePassword)
				r.Get("/dashboard", adminHandler.GetDashboard)
				r.Get("/users", adminHandler.ListUsers)
				r.Get("/invoices", adminHandler.ListInvoices)
				r.Post("/invoices/{id}/confirm", adminHandler.ConfirmInvoice)
				r.Get("/users/{id}", adminHandler.GetUserDetail)
				r.Post("/users/{id}/pro", adminHandler.GrantUserPro)
				r.Post("/users/{id}/ban", adminHandler.BanUser)
				r.Post("/users/{id}/unban", adminHandler.UnbanUser)
				r.Get("/plans", adminHandler.ListPlans)
				r.Post("/plans", adminHandler.CreatePlan)
				r.Put("/plans/{id}", adminHandler.UpdatePlan)
				r.Patch("/plans/{id}/status", adminHandler.UpdatePlanStatus)
				r.Post("/plans/{id}/pricings", adminHandler.CreatePlanPricing)
				r.Put("/plans/{id}/pricings/{pricingId}", adminHandler.UpdatePlanPricing)
				r.Patch("/plans/{id}/pricings/{pricingId}/status", adminHandler.UpdatePlanPricingStatus)
				r.Delete("/plans/{id}/pricings/{pricingId}", adminHandler.DeletePlanPricing)
				r.Get("/docker/containers", adminHandler.ListDockerContainers)
				r.Get("/docker/containers/{id}/logs", adminHandler.GetDockerContainerLogs)
			}

			if paymentHandler != nil {
				r.Get("/payments", paymentHandler.ListAdminPayments)
				r.Put("/payments/active", paymentHandler.SetActivePayments)
				r.Put("/payments/configs", paymentHandler.SaveAdminPaymentConfigs)
				r.Get("/payment-groups", paymentHandler.ListPaymentGroups)
				r.Post("/payment-groups", paymentHandler.CreatePaymentGroup)
				r.Put("/payment-groups/reorder", paymentHandler.ReorderPaymentGroups)
				r.Put("/payment-groups/{id}", paymentHandler.UpdatePaymentGroup)
				r.Delete("/payment-groups/{id}", paymentHandler.DeletePaymentGroup)
				r.Put("/payment-groups/{id}/min-amount", paymentHandler.SetGroupMinAmount)
			}

			if releaseHandler != nil {
				r.Get("/releases", releaseHandler.AdminListReleases)
				r.Get("/releases/{id}", releaseHandler.AdminGetReleaseDetail)
				r.Patch("/releases/{id}/changelog", releaseHandler.AdminUpdateReleaseChangelog)
				r.Post("/releases/{id}/approve", releaseHandler.AdminApproveRelease)
				r.Post("/releases/{id}/reject", releaseHandler.AdminRejectRelease)
				r.Delete("/releases/{id}", releaseHandler.AdminDeleteRelease)
			}

			if feedbackHandler != nil {
				r.Get("/feedbacks", feedbackHandler.AdminListFeedbacks)
				r.Get("/feedbacks/{id}", feedbackHandler.AdminGetFeedbackDetail)
				r.Post("/feedbacks/{id}/reply", feedbackHandler.AdminReplyFeedback)
				r.Patch("/feedbacks/{id}/status", feedbackHandler.AdminUpdateFeedbackStatus)
			}

			if voucherHandler != nil {
				r.Get("/vouchers", voucherHandler.AdminListVouchers)
				r.Post("/vouchers", voucherHandler.AdminCreateVoucher)
				r.Get("/vouchers/{id}", voucherHandler.AdminGetVoucher)
				r.Put("/vouchers/{id}", voucherHandler.AdminUpdateVoucher)
				r.Delete("/vouchers/{id}", voucherHandler.AdminDeleteVoucher)
			}

			if blogHandler != nil {
				r.Get("/blog", blogHandler.AdminListPosts)
				r.Post("/blog", blogHandler.AdminCreatePost)
				r.Post("/blog/media", blogHandler.AdminUploadMedia)
				r.Get("/blog/{id}", blogHandler.AdminGetPost)
				r.Put("/blog/{id}", blogHandler.AdminUpdatePost)
				r.Delete("/blog/{id}", blogHandler.AdminDeletePost)
			}

			if productHandler != nil {
				r.Get("/products", productHandler.AdminListProducts)
				r.Post("/products", productHandler.AdminCreateProduct)
				r.Get("/products/{code}", productHandler.AdminGetProduct)
				r.Put("/products/{code}", productHandler.AdminUpdateProduct)
				r.Patch("/products/{code}/status", productHandler.AdminUpdateProductStatus)
				r.Delete("/products/{code}", productHandler.AdminDeleteProduct)
			}
		})
	})
}
