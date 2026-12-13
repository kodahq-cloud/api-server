package http

import (
	"net/http"

	emailassets "github.com/kodahq-cloud/api-server/email"
	"github.com/kodahq-cloud/api-server/internal/adapters/http/handler"
	customMiddleware "github.com/kodahq-cloud/api-server/internal/adapters/http/middleware"
	"github.com/kodahq-cloud/api-server/internal/ports"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func NewRouter(
	userHandler *handler.UserHandler,
	authHandler *handler.AuthHandler,
	workspaceHandler *handler.WorkspaceHandler,
	projectHandler *handler.ProjectHandler,
	invoiceHandler *handler.InvoiceHandler,
	releaseHandler *handler.ReleaseHandler,
	paymentHandler *handler.PaymentHandler,
	adminHandler *handler.AdminHandler,
	feedbackHandler *handler.FeedbackHandler,
	voucherHandler *handler.VoucherHandler,
	tokenMaker ports.TokenMaker,
) *chi.Mux {
	r := chi.NewRouter()

	r.Use(customMiddleware.EnableCORS)
	r.Use(customMiddleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(customMiddleware.ZerologMiddleware)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"OK"}`))
	})

	r.Get("/assets/logo.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(emailassets.LogoPNG)
	})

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

	r.Route("/auth", func(r chi.Router) {
		r.Post("/register", authHandler.Register)
		r.Post("/login", authHandler.Login)
		r.Post("/refresh", authHandler.RefreshToken)
		r.Post("/verify-otp", authHandler.VerifyOTP)
		r.Post("/resend-otp", authHandler.ResendOTP)
		r.Post("/forgot-password", authHandler.ForgotPassword)
		r.Post("/reset-password", authHandler.ResetPassword)
	})

	// Protected endpoints requiring PASETO token
	r.Group(func(r chi.Router) {
		r.Use(customMiddleware.AuthMiddleware(tokenMaker))
		r.Get("/me", userHandler.GetMe)
		r.Get("/workspaces/pull", workspaceHandler.PullWorkspaces)
		r.Post("/workspaces", workspaceHandler.CreateWorkspace)
		r.Put("/workspaces/{id}", workspaceHandler.UpdateWorkspace)
		r.Delete("/workspaces/{id}", workspaceHandler.DeleteWorkspace)
		r.Post("/workspaces/{id}/leave", workspaceHandler.LeaveWorkspace)
		r.Get("/workspaces/{id}/teams", workspaceHandler.GetTeams)
		r.Get("/teams", workspaceHandler.GetTeams)
		r.Get("/projects/pull", projectHandler.PullProjects)
		r.Post("/projects", projectHandler.CreateProject)
		r.Put("/projects/{id}", projectHandler.UpdateProject)

		// Invoice endpoints
		if invoiceHandler != nil {
			r.Post("/workspaces/{id}/invoices", invoiceHandler.CreateInvoice)
			r.Get("/workspaces/{id}/invoices", invoiceHandler.ListWorkspaceInvoices)
			r.Get("/invoices/{id}", invoiceHandler.GetInvoiceByID)
			r.Post("/invoices/{id}/pay", invoiceHandler.PayInvoice)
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
				r.Get("/docker/containers", adminHandler.ListDockerContainers)
				r.Get("/docker/containers/{id}/logs", adminHandler.GetDockerContainerLogs)
			}

			if paymentHandler != nil {
				r.Get("/payments", paymentHandler.ListAdminPayments)
				r.Put("/payments/active", paymentHandler.SetActivePayments)
			}

			if releaseHandler != nil {
				r.Get("/releases", releaseHandler.AdminListReleases)
				r.Get("/releases/{id}", releaseHandler.AdminGetReleaseDetail)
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
		})
	})

	return r
}
