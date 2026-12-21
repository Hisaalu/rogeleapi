package server

import (
	"database/sql"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/Hisaalu/rogele/internal/auth"
	"github.com/Hisaalu/rogele/internal/crud"
	"github.com/Hisaalu/rogele/internal/handler"
	"github.com/Hisaalu/rogele/internal/repository"
	"github.com/Hisaalu/rogele/internal/server/middleware"
	"github.com/Hisaalu/rogele/internal/service"
	"github.com/Hisaalu/rogele/internal/storage"
)

type RouterDeps struct {
	Log                 *slog.Logger
	Version             string
	DB                  *sql.DB
	Repos               *repository.Repositories
	Tokens              *auth.TokenManager
	R2                  *storage.R2Client
	AuthSvc             *service.AuthService
	UserSvc             *service.UserService
	LessonSvc           *service.LessonService
	HomeworkSvc         *service.HomeworkService
	QuizSvc             *service.QuizService
	SubSvc              *service.SubscriptionService
	PaySvc              *service.PaymentService
	OBPayWebhookSecret  string
	CampaignSvc         *service.CampaignService
	NotificationSvc     *service.NotificationService
	ConfigHandler       *handler.ConfigHandler
	AdminHandler        *handler.AdminHandler
	AdminUserHandler    *handler.AdminUserHandler
	NotificationHandler *handler.NotificationHandler
	SettingsHandler     *handler.SettingsHandler
	CRUDConfig          *crud.Config
	CRUDRepo            *crud.Repository
	UploadHandler       *handler.UploadHandler
	AnalyticsHandler    *handler.AnalyticsHandler
	ServiceTokenHandler *handler.ServiceTokenHandler
	ActivitySvc         *service.ActivityService
	ResourceSvc         *service.ResourceService
}

func NewRouter(deps RouterDeps) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Logger(deps.Log))
	r.Use(middleware.Recover(deps.Log))
	r.Use(middleware.CORS)
	r.Use(chimw.Compress(5))

	health := handler.NewHealthHandler(deps.Version)
	r.Get("/health", health.Check)

	r.Route("/api/v1", func(r chi.Router) {
		if deps.ConfigHandler != nil {
			r.Get("/config/public", deps.ConfigHandler.PublicConfig)
			r.Get("/config/classes", deps.ConfigHandler.PublicClasses)
			r.Get("/config/plans", deps.ConfigHandler.PublicPlans)
		}

		if deps.SettingsHandler != nil {
			r.With(middleware.Authenticate(deps.Tokens)).
				Post("/settings/update-trial", deps.SettingsHandler.UpdateTrial)
		}

		authHandler := handler.NewAuthHandler(deps.AuthSvc, deps.Repos.User, deps.Tokens, deps.R2, deps.ActivitySvc, deps.Log)
		r.Route("/auth", func(r chi.Router) {
			r.Post("/register", authHandler.Register)
			r.Post("/login", authHandler.Login)
			r.Post("/refresh", authHandler.Refresh)
			r.Post("/forgot-password", authHandler.ForgotPassword)
			r.Post("/reset-password", authHandler.ResetPassword)
			r.With(middleware.Authenticate(deps.Tokens)).Patch("/me", authHandler.UpdateMe)

			r.Group(func(r chi.Router) {
				r.Use(middleware.Authenticate(deps.Tokens))
				r.Get("/me", authHandler.Me)
				r.Post("/change-password", authHandler.ChangePassword)
				r.Delete("/account", authHandler.DeleteAccount)
			})
		})

		lessonHandler := handler.NewLessonHandler(deps.LessonSvc, deps.DB, deps.Log)
		r.Route("/lessons", func(r chi.Router) {
			r.Use(middleware.Authenticate(deps.Tokens))
			r.Get("/", lessonHandler.List)
			r.Get("/bookmarks", lessonHandler.ListBookmarks)
			r.Get("/bookmarks/count", lessonHandler.CountBookmarks)
			r.Post("/", lessonHandler.Create)
			r.Route("/{id}", func(r chi.Router) {
				r.Get("/", lessonHandler.Get)
				r.Patch("/", lessonHandler.Update)
				r.Delete("/", lessonHandler.Delete)
				r.Post("/publish", lessonHandler.Publish)
				r.Post("/approve", lessonHandler.Approve)
				r.Post("/bookmark", lessonHandler.ToggleBookmark)
				r.Get("/materials", lessonHandler.ListMaterials)
				r.Post("/materials", lessonHandler.AddMaterial)
				r.Delete("/materials/{materialId}", lessonHandler.DeleteMaterial)
			})
		})

		homeworkHandler := handler.NewHomeworkHandler(deps.HomeworkSvc, deps.DB, deps.Log)
		r.Route("/homework", func(r chi.Router) {
			r.Use(middleware.Authenticate(deps.Tokens))
			r.Get("/", homeworkHandler.List)
			r.Get("/bookmarks", homeworkHandler.ListBookmarks)
			r.Get("/my-submissions", homeworkHandler.MySubmissions)
			r.Post("/", homeworkHandler.Create)
			r.Post("/submissions/{submissionId}/grade", homeworkHandler.Grade)
			r.Get("/submissions/{submissionId}/files", homeworkHandler.ListSubmissionFiles)
			r.Post("/submissions/{submissionId}/files", homeworkHandler.AddSubmissionFile)
			r.Delete("/submissions/{submissionId}/files/{fileId}", homeworkHandler.DeleteSubmissionFile)
			r.Delete("/submissions/{submissionId}", homeworkHandler.DeleteSubmission)

			r.Route("/{id}", func(r chi.Router) {
				r.Get("/", homeworkHandler.Get)
				r.Patch("/", homeworkHandler.Update)
				r.Delete("/", homeworkHandler.Delete)
				r.Post("/submit", homeworkHandler.Submit)
				r.Get("/submissions", homeworkHandler.ListSubmissions)
				r.Get("/attachments", homeworkHandler.ListAttachments)
				r.Post("/attachments", homeworkHandler.AddAttachment)
				r.Delete("/attachments/{attachmentId}", homeworkHandler.DeleteAttachment)
				r.Post("/bookmark", homeworkHandler.ToggleBookmark)
			})
		})

		quizHandler := handler.NewQuizHandler(deps.QuizSvc, deps.DB, deps.Log)
		r.Route("/quizzes", func(r chi.Router) {
			r.Use(middleware.Authenticate(deps.Tokens))
			r.Get("/", quizHandler.List)
			r.Get("/global-stats", quizHandler.GetGlobalStats)
			r.Get("/performance-chart", quizHandler.GetPerformanceChart)
			r.Get("/my-attempts", quizHandler.ListMyAttempts)
			r.Post("/", quizHandler.Create)

			r.Route("/attempts/{attemptId}", func(r chi.Router) {
				r.Get("/", quizHandler.GetAttempt)
				r.Post("/submit", quizHandler.SubmitAttempt)
				r.Post("/answers", quizHandler.SaveAttemptAnswer)
			})

			r.Post("/quizzes/{id}/questions/bulk", quizHandler.AddBulkQuestions)

			r.Route("/{id}", func(r chi.Router) {
				r.Get("/", quizHandler.Get)
				r.Patch("/", quizHandler.Update)
				r.Delete("/", quizHandler.Delete)
				r.Post("/approve", quizHandler.Approve)
				r.Get("/questions", quizHandler.ListQuestions)
				r.Post("/questions", quizHandler.AddQuestion)
				r.Delete("/questions/{questionId}", quizHandler.DeleteQuestion)
				r.Patch("/questions/{questionId}", quizHandler.UpdateQuestion)
				r.Post("/attempts", quizHandler.StartAttempt)
				r.Get("/attempts", quizHandler.ListAttempts)
				r.Delete("/attempts", quizHandler.DeleteAllAttempts)
			})
		})

		subHandler := handler.NewSubscriptionHandler(deps.SubSvc, deps.Log)
		r.Route("/subscriptions", func(r chi.Router) {
			r.Use(middleware.Authenticate(deps.Tokens))
			r.Get("/me", subHandler.MyActive)
			r.Get("/", subHandler.MyList)
			r.Get("/all", subHandler.ListAll)
			r.Post("/{id}/cancel", subHandler.Cancel)
		})

		r.Route("/trials", func(r chi.Router) {
			r.Use(middleware.Authenticate(deps.Tokens))
			r.Get("/me", subHandler.MyTrial)
			r.Post("/", subHandler.StartTrial)
		})

		payHandler := handler.NewPaymentHandler(deps.PaySvc, deps.Log)
		r.Route("/payments", func(r chi.Router) {
			r.Use(middleware.Authenticate(deps.Tokens))
			r.Post("/initiate", payHandler.Initiate)
			r.Get("/me", payHandler.MyList)
			r.Get("/history", payHandler.MyHistory)
			r.Get("/all", payHandler.ListAll)
			r.Get("/{id}/status", payHandler.GetStatus)
			r.Post("/preview", payHandler.Preview)
		})

		webhookHandler := handler.NewWebhookHandler(deps.PaySvc, deps.OBPayWebhookSecret, deps.Log)
		r.Post("/obpay/webhook", webhookHandler.OBPay)
		r.Post("/webhooks/obpay", webhookHandler.OBPay)
		r.Post("/webhooks/mtn", webhookHandler.MTN)
		r.Post("/webhooks/airtel", webhookHandler.Airtel)

		resourceHandler := handler.NewResourceHandler(deps.ResourceSvc, deps.R2, deps.Log)
		r.Route("/resources", func(r chi.Router) {
			r.Get("/categories", resourceHandler.ListCategories)
			r.Get("/terms", resourceHandler.ListTerms)
			r.Get("/subjects", resourceHandler.ListSubjects)
			r.Get("/catalog", resourceHandler.Catalog)
			r.Get("/browse", resourceHandler.Browse)
			r.Get("/{id}/preview", resourceHandler.Preview)

			r.Post("/checkout", resourceHandler.Checkout)
			r.Get("/orders/{orderRef}/status", resourceHandler.OrderStatus)
			r.Post("/orders/{orderRef}/retry", resourceHandler.RetryOrder)
			r.Get("/orders/{orderRef}/download/{resourceId}", resourceHandler.DownloadPurchased)
		})

		r.Route("/teacher/resources", func(r chi.Router) {
			r.Use(middleware.Authenticate(deps.Tokens))
			r.Get("/", resourceHandler.ListMine)
			r.Post("/bulk", resourceHandler.BulkUpload)
			r.Patch("/{id}", resourceHandler.Update)
			r.Put("/{id}/file", resourceHandler.ReplaceFile)
			r.Post("/{id}/publish", resourceHandler.SetPublish)
			r.Delete("/{id}", resourceHandler.Delete)
			r.Get("/purchases", resourceHandler.MyPurchases)
		})

		r.Route("/admin/resources", func(r chi.Router) {
			r.Use(middleware.Authenticate(deps.Tokens))
			r.Get("/", resourceHandler.AdminListAll)
			r.Patch("/categories/{id}/price", resourceHandler.UpdateCategoryPrice)
			r.Post("/terms", resourceHandler.CreateTerm)
			r.Patch("/terms/{id}", resourceHandler.UpdateTerm)
		})

		if deps.UploadHandler != nil {
			r.Route("/uploads", func(r chi.Router) {
				r.Use(middleware.Authenticate(deps.Tokens))
				r.Post("/presign", deps.UploadHandler.Presign)
			})
		}

		if deps.CampaignSvc != nil {
			campaignHandler := handler.NewCampaignHandler(deps.CampaignSvc, deps.Log)
			r.Route("/admin/email-campaigns", func(r chi.Router) {
				r.Use(middleware.Authenticate(deps.Tokens))
				r.Get("/", campaignHandler.List)
				r.Post("/", campaignHandler.Create)
				r.Route("/{id}", func(r chi.Router) {
					r.Get("/", campaignHandler.Get)
					r.Patch("/", campaignHandler.Update)
					r.Delete("/", campaignHandler.Delete)
					r.Post("/preview", campaignHandler.Preview)
					r.Post("/send", campaignHandler.Send)
					r.Get("/logs", campaignHandler.Logs)
				})
			})
		}

		if deps.NotificationHandler != nil {
			r.Route("/notifications", func(r chi.Router) {
				r.Use(middleware.Authenticate(deps.Tokens))
				r.Get("/me", deps.NotificationHandler.ListMine)
				r.Get("/me/unread-count", deps.NotificationHandler.UnreadCount)
				r.Post("/{id}/read", deps.NotificationHandler.MarkRead)
				r.Post("/read-all", deps.NotificationHandler.MarkAllRead)
			})
		}

		if deps.AdminHandler != nil || deps.AdminUserHandler != nil || deps.NotificationHandler != nil {
			r.Route("/admin", func(r chi.Router) {
				r.Use(middleware.Authenticate(deps.Tokens))

				r.Get("/stats", deps.AdminHandler.Overview)
				r.Get("/learners-by-class", deps.AdminHandler.LearnersByClass)
				r.Get("/students", deps.AdminUserHandler.ListStudents)

				r.Get("/activity", deps.AdminHandler.RecentActivity)
				r.Get("/recent-signups", deps.AdminHandler.RecentSignups)
				r.Get("/recent-payments", deps.AdminHandler.RecentPayments)

				if deps.ServiceTokenHandler != nil {
					r.Post("/service-tokens", deps.ServiceTokenHandler.Issue)
				}

				if deps.NotificationHandler != nil {
					r.Post("/notifications/broadcast", deps.NotificationHandler.Broadcast)
					r.Get("/notifications", deps.NotificationHandler.ListBroadcasts)
				}

				if deps.AdminUserHandler != nil {
					r.Get("/users/{id}/attempts", deps.AdminUserHandler.QuizAttempts)
					r.Get("/users/{id}/submissions", deps.AdminUserHandler.HomeworkSubmissions)
					r.Post("/users/{id}/force-reset", deps.AdminUserHandler.ForcePasswordReset)
					r.Post("/users/{id}/set-password", deps.AdminUserHandler.SetPassword)
					r.Get("/users/{id}/details", deps.AdminUserHandler.GetStudentDetails)
				}
			})
		}

		if deps.AnalyticsHandler != nil {
			r.Route("/analytics", func(r chi.Router) {
				r.Use(middleware.Authenticate(deps.Tokens))
				r.Get("/enrollment-trend", deps.AnalyticsHandler.EnrollmentTrend)
				r.Get("/revenue-over-time", deps.AnalyticsHandler.RevenueSeries)
				r.Get("/score-distribution", deps.AnalyticsHandler.ScoreDistribution)
				r.Get("/user-events", deps.AnalyticsHandler.UserEvents)
				r.Get("/signup-dates", deps.AnalyticsHandler.SignupDates)
				r.Get("/learner-signals", deps.AnalyticsHandler.LearnerSignals)
				r.Get("/learner/raw/{learner_id}", deps.AnalyticsHandler.LearnerRaw)
			})
		}

		if deps.CRUDConfig != nil && deps.CRUDRepo != nil {
			crud.Mount(r, deps.CRUDConfig, deps.CRUDRepo, deps.Tokens, deps.Log)
		}
	})

	return r
}