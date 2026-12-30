package http

import (
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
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

	// Public Web Support / Feedback Endpoint
	if feedbackHandler != nil {
		r.Post("/support", feedbackHandler.CreatePublicFeedback)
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
				// Self-service profile & password (available to any active authenticated admin)
				r.Get("/me", adminHandler.GetMe)
				r.Put("/me", adminHandler.UpdateMe)
				r.Patch("/me", adminHandler.UpdateMe)
				r.Put("/me/password", adminHandler.ChangePassword)

				// Dashboard
				r.With(adminHandler.RequirePermission(domain.AdminPermDashboardView)).Get("/dashboard", adminHandler.GetDashboard)

				// Users
				r.With(adminHandler.RequirePermission(domain.AdminPermUsersView)).Get("/users", adminHandler.ListUsers)
				r.With(adminHandler.RequirePermission(domain.AdminPermUsersView)).Get("/users/{id}", adminHandler.GetUserDetail)
				r.With(adminHandler.RequirePermission(domain.AdminPermUsersGrantPro)).Post("/users/{id}/pro", adminHandler.GrantUserPro)
				r.With(adminHandler.RequirePermission(domain.AdminPermUsersBan)).Post("/users/{id}/ban", adminHandler.BanUser)
				r.With(adminHandler.RequirePermission(domain.AdminPermUsersBan)).Post("/users/{id}/unban", adminHandler.UnbanUser)

				// Invoices
				r.With(adminHandler.RequirePermission(domain.AdminPermInvoicesView)).Get("/invoices", adminHandler.ListInvoices)
				r.With(adminHandler.RequirePermission(domain.AdminPermInvoicesConfirm)).Post("/invoices/{id}/confirm", adminHandler.ConfirmInvoice)

				// Plans
				r.With(adminHandler.RequirePermission(domain.AdminPermPlansView)).Get("/plans", adminHandler.ListPlans)
				r.With(adminHandler.RequirePermission(domain.AdminPermPlansCreate)).Post("/plans", adminHandler.CreatePlan)
				r.With(adminHandler.RequirePermission(domain.AdminPermPlansUpdate)).Put("/plans/{id}", adminHandler.UpdatePlan)
				r.With(adminHandler.RequirePermission(domain.AdminPermPlansUpdate)).Patch("/plans/{id}/status", adminHandler.UpdatePlanStatus)
				r.With(adminHandler.RequirePermission(domain.AdminPermPlansCreate)).Post("/plans/{id}/pricings", adminHandler.CreatePlanPricing)
				r.With(adminHandler.RequirePermission(domain.AdminPermPlansUpdate)).Put("/plans/{id}/pricings/{pricingId}", adminHandler.UpdatePlanPricing)
				r.With(adminHandler.RequirePermission(domain.AdminPermPlansUpdate)).Patch("/plans/{id}/pricings/{pricingId}/status", adminHandler.UpdatePlanPricingStatus)
				r.With(adminHandler.RequirePermission(domain.AdminPermPlansDelete)).Delete("/plans/{id}/pricings/{pricingId}", adminHandler.DeletePlanPricing)

				// Utils / Docker Logs
				r.With(adminHandler.RequirePermission(domain.AdminPermUtilsView)).Get("/docker/containers", adminHandler.ListDockerContainers)
				r.With(adminHandler.RequirePermission(domain.AdminPermUtilsView)).Get("/docker/containers/{id}/logs", adminHandler.GetDockerContainerLogs)

				// Administrators & Roles (RBAC management)
				r.With(adminHandler.RequirePermission(domain.AdminPermAdministratorsView)).Get("/admin-permissions", adminHandler.ListAvailablePermissions)
				r.With(adminHandler.RequirePermission(domain.AdminPermAdministratorsView)).Get("/admin-roles", adminHandler.ListAdminRoles)
				r.With(adminHandler.RequirePermission(domain.AdminPermAdministratorsRoles)).Post("/admin-roles", adminHandler.CreateAdminRole)
				r.With(adminHandler.RequirePermission(domain.AdminPermAdministratorsRoles)).Put("/admin-roles/{id}", adminHandler.UpdateAdminRole)
				r.With(adminHandler.RequirePermission(domain.AdminPermAdministratorsRoles)).Delete("/admin-roles/{id}", adminHandler.DeleteAdminRole)
				r.With(adminHandler.RequirePermission(domain.AdminPermAdministratorsView)).Get("/administrators", adminHandler.ListAdmins)
				r.With(adminHandler.RequirePermission(domain.AdminPermAdministratorsCreate)).Post("/administrators", adminHandler.CreateAdmin)
				r.With(adminHandler.RequirePermission(domain.AdminPermAdministratorsUpdate)).Put("/administrators/{id}", adminHandler.UpdateAdmin)
				r.With(adminHandler.RequirePermission(domain.AdminPermAdministratorsDelete)).Delete("/administrators/{id}", adminHandler.DeleteAdmin)
			}

			if paymentHandler != nil {
				requirePerm := func(p string) func(chi.Router) {
					return func(r chi.Router) {
						if adminHandler != nil {
							r.Use(adminHandler.RequirePermission(p))
						}
					}
				}
				r.Group(func(r chi.Router) {
					requirePerm(domain.AdminPermPaymentsView)(r)
					r.Get("/payments", paymentHandler.ListAdminPayments)
					r.Get("/payment-groups", paymentHandler.ListPaymentGroups)
				})
				r.Group(func(r chi.Router) {
					requirePerm(domain.AdminPermPaymentsUpdate)(r)
					r.Put("/payments/active", paymentHandler.SetActivePayments)
					r.Put("/payments/configs", paymentHandler.SaveAdminPaymentConfigs)
					r.Post("/payment-groups", paymentHandler.CreatePaymentGroup)
					r.Put("/payment-groups/reorder", paymentHandler.ReorderPaymentGroups)
					r.Put("/payment-groups/{id}", paymentHandler.UpdatePaymentGroup)
					r.Delete("/payment-groups/{id}", paymentHandler.DeletePaymentGroup)
					r.Put("/payment-groups/{id}/min-amount", paymentHandler.SetGroupMinAmount)
				})
			}

			if releaseHandler != nil {
				require := func(p string, fn func(chi.Router)) {
					r.Group(func(r chi.Router) {
						if adminHandler != nil {
							r.Use(adminHandler.RequirePermission(p))
						}
						fn(r)
					})
				}
				require(domain.AdminPermReleasesView, func(r chi.Router) {
					r.Get("/releases", releaseHandler.AdminListReleases)
					r.Get("/releases/{id}", releaseHandler.AdminGetReleaseDetail)
				})
				require(domain.AdminPermReleasesUpdate, func(r chi.Router) {
					r.Patch("/releases/{id}/changelog", releaseHandler.AdminUpdateReleaseChangelog)
				})
				require(domain.AdminPermReleasesApprove, func(r chi.Router) {
					r.Post("/releases/{id}/approve", releaseHandler.AdminApproveRelease)
				})
				require(domain.AdminPermReleasesReject, func(r chi.Router) {
					r.Post("/releases/{id}/reject", releaseHandler.AdminRejectRelease)
				})
				require(domain.AdminPermReleasesDelete, func(r chi.Router) {
					r.Delete("/releases/{id}", releaseHandler.AdminDeleteRelease)
				})
			}

			if feedbackHandler != nil {
				require := func(p string, fn func(chi.Router)) {
					r.Group(func(r chi.Router) {
						if adminHandler != nil {
							r.Use(adminHandler.RequirePermission(p))
						}
						fn(r)
					})
				}
				require(domain.AdminPermFeedbacksView, func(r chi.Router) {
					r.Get("/feedbacks", feedbackHandler.AdminListFeedbacks)
					r.Get("/feedbacks/{id}", feedbackHandler.AdminGetFeedbackDetail)
				})
				require(domain.AdminPermFeedbacksReply, func(r chi.Router) {
					r.Post("/feedbacks/{id}/reply", feedbackHandler.AdminReplyFeedback)
				})
				require(domain.AdminPermFeedbacksStatus, func(r chi.Router) {
					r.Patch("/feedbacks/{id}/status", feedbackHandler.AdminUpdateFeedbackStatus)
				})
			}

			if voucherHandler != nil {
				require := func(p string, fn func(chi.Router)) {
					r.Group(func(r chi.Router) {
						if adminHandler != nil {
							r.Use(adminHandler.RequirePermission(p))
						}
						fn(r)
					})
				}
				require(domain.AdminPermVouchersView, func(r chi.Router) {
					r.Get("/vouchers", voucherHandler.AdminListVouchers)
					r.Get("/vouchers/{id}", voucherHandler.AdminGetVoucher)
				})
				require(domain.AdminPermVouchersCreate, func(r chi.Router) {
					r.Post("/vouchers", voucherHandler.AdminCreateVoucher)
				})
				require(domain.AdminPermVouchersUpdate, func(r chi.Router) {
					r.Put("/vouchers/{id}", voucherHandler.AdminUpdateVoucher)
				})
				require(domain.AdminPermVouchersDelete, func(r chi.Router) {
					r.Delete("/vouchers/{id}", voucherHandler.AdminDeleteVoucher)
				})
			}

			if blogHandler != nil {
				require := func(p string, fn func(chi.Router)) {
					r.Group(func(r chi.Router) {
						if adminHandler != nil {
							r.Use(adminHandler.RequirePermission(p))
						}
						fn(r)
					})
				}
				require(domain.AdminPermBlogView, func(r chi.Router) {
					r.Get("/blog", blogHandler.AdminListPosts)
					r.Get("/blog/{id}", blogHandler.AdminGetPost)
				})
				require(domain.AdminPermBlogCreate, func(r chi.Router) {
					r.Post("/blog", blogHandler.AdminCreatePost)
					r.Post("/blog/media", blogHandler.AdminUploadMedia)
				})
				require(domain.AdminPermBlogUpdate, func(r chi.Router) {
					r.Put("/blog/{id}", blogHandler.AdminUpdatePost)
				})
				require(domain.AdminPermBlogDelete, func(r chi.Router) {
					r.Delete("/blog/{id}", blogHandler.AdminDeletePost)
				})
			}

			if productHandler != nil {
				require := func(p string, fn func(chi.Router)) {
					r.Group(func(r chi.Router) {
						if adminHandler != nil {
							r.Use(adminHandler.RequirePermission(p))
						}
						fn(r)
					})
				}
				require(domain.AdminPermProductsView, func(r chi.Router) {
					r.Get("/products", productHandler.AdminListProducts)
					r.Get("/products/{code}", productHandler.AdminGetProduct)
				})
				require(domain.AdminPermProductsCreate, func(r chi.Router) {
					r.Post("/products", productHandler.AdminCreateProduct)
				})
				require(domain.AdminPermProductsUpdate, func(r chi.Router) {
					r.Put("/products/{code}", productHandler.AdminUpdateProduct)
					r.Patch("/products/{code}/status", productHandler.AdminUpdateProductStatus)
				})
				require(domain.AdminPermProductsDelete, func(r chi.Router) {
					r.Delete("/products/{code}", productHandler.AdminDeleteProduct)
				})
			}
		})
	})
}
