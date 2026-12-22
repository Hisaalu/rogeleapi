package repository

import (
	"context"
	"time"

	"github.com/Hisaalu/rogele/internal/domain"
)

type UserFilter struct {
	Role    *domain.UserRole
	ClassID *int64
	Search  string
	Limit   int
	Offset  int
}

type StudentStats struct {
	UserID       int64
	QuizzesTaken int
	AvgScore     float64
}

type UserRepository interface {
	Create(ctx context.Context, u *domain.User) (*domain.User, error)
	GetByID(ctx context.Context, id int64) (*domain.User, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	Update(ctx context.Context, u *domain.User) error
	UpdatePassword(ctx context.Context, id int64, hash string) error
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context, f UserFilter) ([]*domain.User, error)
	UpdateLastLogin(ctx context.Context, id int64) error
	GetStudentStats(ctx context.Context) (map[int64]StudentStats, error)
}

type LessonFilter struct {
	TeacherID   *int64
	SubjectID   *int64
	ClassID     *int64
	PublishedAt *bool
	ApprovedAt  *bool
	Search      string
	Limit       int
	Offset      int
}

type LessonListResult struct {
	Lessons []*domain.Lesson
	Total   int
}

type LessonRepository interface {
	Create(ctx context.Context, l *domain.Lesson) (*domain.Lesson, error)
	GetByID(ctx context.Context, id int64) (*domain.Lesson, error)
	Update(ctx context.Context, l *domain.Lesson) error
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context, f LessonFilter) ([]*domain.Lesson, error)
	ListWithTotal(ctx context.Context, f LessonFilter) (LessonListResult, error)
	IncrementViews(ctx context.Context, id int64) error

	ListMaterials(ctx context.Context, lessonID int64) ([]*domain.LessonMaterial, error)
	GetMaterialByID(ctx context.Context, id int64) (*domain.LessonMaterial, error)
	CreateMaterial(ctx context.Context, m *domain.LessonMaterial) (*domain.LessonMaterial, error)
	DeleteMaterial(ctx context.Context, id int64) error

	IsBookmarked(ctx context.Context, userID, lessonID int64) (bool, error)
	AddBookmark(ctx context.Context, b *domain.Bookmark) error
	RemoveBookmark(ctx context.Context, userID, lessonID int64) error
	ListBookmarks(ctx context.Context, userID int64) ([]*domain.Lesson, error)
	ListBookmarksPaged(ctx context.Context, userID int64, limit, offset int) ([]*domain.Lesson, error)
	CountBookmarks(ctx context.Context, userID int64) (int, error)

	Count(ctx context.Context, f LessonFilter) (int, error)
}

type HomeworkFilter struct {
	TeacherID    *int64
	ClassID      *int64
	SubjectID    *int64
	IsActive     *bool
	Search       string
	Limit        int
	Offset       int
	StudentID    *int64
	StatusFilter *string
}

type HomeworkRepository interface {
	Create(ctx context.Context, hw *domain.Homework) (*domain.Homework, error)
	GetByID(ctx context.Context, id int64) (*domain.Homework, error)
	Update(ctx context.Context, hw *domain.Homework) error
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context, f HomeworkFilter) ([]*domain.Homework, int, error)

	ListAttachments(ctx context.Context, homeworkID int64) ([]*domain.HomeworkAttachment, error)
	GetAttachmentByID(ctx context.Context, id int64) (*domain.HomeworkAttachment, error)
	CreateAttachment(ctx context.Context, a *domain.HomeworkAttachment) (*domain.HomeworkAttachment, error)
	DeleteAttachment(ctx context.Context, id int64) error

	CreateSubmission(ctx context.Context, s *domain.HomeworkSubmission) (*domain.HomeworkSubmission, error)
	GetSubmissionByID(ctx context.Context, id int64) (*domain.HomeworkSubmission, error)
	GetSubmission(ctx context.Context, homeworkID, studentID int64) (*domain.HomeworkSubmission, error)
	ListSubmissions(ctx context.Context, homeworkID int64) ([]*domain.HomeworkSubmission, error)
	ListSubmissionsByStudent(ctx context.Context, studentID int64) ([]*domain.HomeworkSubmission, error)
	UpdateSubmission(ctx context.Context, s *domain.HomeworkSubmission) error
	DeleteSubmission(ctx context.Context, id int64) error

	ListSubmissionFiles(ctx context.Context, submissionID int64) ([]*domain.HomeworkSubmissionFile, error)
	GetSubmissionFileByID(ctx context.Context, id int64) (*domain.HomeworkSubmissionFile, error)
	CreateSubmissionFile(ctx context.Context, f *domain.HomeworkSubmissionFile) (*domain.HomeworkSubmissionFile, error)
	DeleteSubmissionFile(ctx context.Context, id int64) error

	IsBookmarked(ctx context.Context, userID, homeworkID int64) (bool, error)
	AddBookmark(ctx context.Context, userID, homeworkID int64) error
	RemoveBookmark(ctx context.Context, userID, homeworkID int64) error
	ListBookmarks(ctx context.Context, userID int64) ([]*domain.Homework, error)
}

type QuizFilter struct {
	TeacherID    *int64
	ClassID      *int64
	SubjectID    *int64
	Published    *bool
	Search       string
	Limit        int
	Offset       int
	MinQuestions int
}

type DailyPerformance struct {
	Date         string  `json:"date"`
	AvgScore     float64 `json:"avg_score"`
	AttemptCount int     `json:"attempt_count"`
}

type QuizRepository interface {
	Create(ctx context.Context, q *domain.Quiz) (*domain.Quiz, error)
	GetByID(ctx context.Context, id int64) (*domain.Quiz, error)
	Update(ctx context.Context, q *domain.Quiz) error
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context, f QuizFilter) ([]*domain.Quiz, error)

	ListQuestions(ctx context.Context, quizID int64) ([]*domain.QuizQuestion, error)
	CreateQuestion(ctx context.Context, q *domain.QuizQuestion) (*domain.QuizQuestion, error)
	DeleteQuestion(ctx context.Context, id int64) error
	UpdateQuestion(ctx context.Context, q *domain.QuizQuestion) (*domain.QuizQuestion, error)

	CreateAttempt(ctx context.Context, a *domain.QuizAttempt) (*domain.QuizAttempt, error)
	GetAttempt(ctx context.Context, id int64) (*domain.QuizAttempt, error)
	GetInProgressAttempt(ctx context.Context, quizID, userID int64) (*domain.QuizAttempt, error)
	UpdateAttempt(ctx context.Context, a *domain.QuizAttempt) error
	CountAttempts(ctx context.Context, quizID, userID int64) (int, error)
	ListAttemptsByUser(ctx context.Context, userID int64) ([]*domain.QuizAttempt, error)

	SaveAnswer(ctx context.Context, a *domain.QuizAttemptAnswer) error
	ListAnswers(ctx context.Context, attemptID int64) ([]*domain.QuizAttemptAnswer, error)
	ListAttemptsByQuiz(ctx context.Context, quizID int64) ([]*domain.QuizAttempt, error)
	ListAttemptsWithStudents(ctx context.Context, quizID int64) ([]*domain.QuizAttempt, error)

	DeleteAllAttempts(ctx context.Context, quizID int64) error

	CountQuestions(ctx context.Context, quizID int64) (int, error)
	CountAttemptsForQuiz(ctx context.Context, quizID int64) (int, error)

	GetQuizForUpdate(ctx context.Context, quizID int64) (*domain.Quiz, error)
	GetGlobalAverageScore(ctx context.Context) (int, error)

	GetQuizPerformanceByDay(ctx context.Context, days int) ([]DailyPerformance, error)
	Count(ctx context.Context, f QuizFilter) (int, error)
}

type SubscriptionFilter struct {
	UserID *int64
	Status *domain.SubscriptionStatus
	Limit  int
	Offset int
}

type SubscriptionRepository interface {
	Create(ctx context.Context, s *domain.Subscription) (*domain.Subscription, error)
	GetByID(ctx context.Context, id int64) (*domain.Subscription, error)
	GetActiveByUser(ctx context.Context, userID int64) (*domain.Subscription, error)
	List(ctx context.Context, f SubscriptionFilter) ([]*domain.Subscription, error)
	ListWithUsers(ctx context.Context, f SubscriptionFilter) ([]*domain.Subscription, error)
	CountWithUsers(ctx context.Context, f SubscriptionFilter) (int, error)
	Update(ctx context.Context, s *domain.Subscription) error
	ExpireOverdue(ctx context.Context) (int, error)
}

type FreeTrialRepository interface {
	Create(ctx context.Context, t *domain.FreeTrial) (*domain.FreeTrial, error)
	GetDynamicTrial(ctx context.Context, userID int64, durationDays int, resetDate time.Time) (*domain.FreeTrial, error)
	GetByUser(ctx context.Context, userID int64) (*domain.FreeTrial, error)
	ExistsForEmail(ctx context.Context, email string) (bool, error)
	Update(ctx context.Context, t *domain.FreeTrial) error
}

type PaymentFilter struct {
	UserID *int64
	Status *domain.PaymentStatus
	Limit  int
	Offset int
}

type PaymentRepository interface {
	Create(ctx context.Context, p *domain.Payment) (*domain.Payment, error)
	GetByID(ctx context.Context, id int64) (*domain.Payment, error)
	GetByTransactionID(ctx context.Context, txnID string) (*domain.Payment, error)
	List(ctx context.Context, f PaymentFilter) ([]*domain.Payment, error)
	ListWithUsers(ctx context.Context, f PaymentFilter) ([]*domain.Payment, error)
	CountWithUsers(ctx context.Context, f PaymentFilter) (int, error)
	Update(ctx context.Context, p *domain.Payment) error

	CreateHistory(ctx context.Context, h *domain.PaymentHistory) (*domain.PaymentHistory, error)
	ListHistoryByUser(ctx context.Context, userID int64) ([]*domain.PaymentHistory, error)
	ListHistoryBySubscription(ctx context.Context, subscriptionID int64) ([]*domain.PaymentHistory, error)
}

type PasswordResetRepository interface {
	Create(ctx context.Context, pr *domain.PasswordReset) (*domain.PasswordReset, error)
	GetByToken(ctx context.Context, token string) (*domain.PasswordReset, error)
	MarkUsed(ctx context.Context, id int64) error
	CountRecent(ctx context.Context, userID int64, within time.Duration) (int, error)
}

type NotificationRepository interface {
	Create(ctx context.Context, n *domain.Notification) (*domain.Notification, error)
	CreateBulk(ctx context.Context, userIDs []int64, n *domain.Notification) (int, error)
	ListForUser(ctx context.Context, userID int64, limit, offset int) ([]*domain.Notification, error)
	CountUnreadForUser(ctx context.Context, userID int64) (int, error)
	MarkRead(ctx context.Context, id, userID int64) error
	MarkAllRead(ctx context.Context, userID int64) (int, error)
	AdminList(ctx context.Context, f AdminListFilter) ([]*domain.Notification, error)
	CountBroadcasts(ctx context.Context) (int, error)
	ListBroadcasts(ctx context.Context, limit, offset int) ([]*domain.Notification, error)
}

type AdminListFilter struct {
	UserID *int64
	Type   *string
	Limit  int
	Offset int
}

type ResourceFilter struct {
	CategoryID  *int64
	ClassID     *int64
	TermID      *int64
	SubjectID   *int64
	UploadedBy  *int64
	IsPublished *bool
	Search      string
	Limit       int
	Offset      int
}

type SubjectOption struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	ClassID *int64 `json:"class_id,omitempty"`
}

type ResourceRepository interface {
	ListTerms(ctx context.Context, activeOnly bool) ([]*domain.AcademicTerm, error)
	CreateTerm(ctx context.Context, t *domain.AcademicTerm) (*domain.AcademicTerm, error)
	UpdateTerm(ctx context.Context, t *domain.AcademicTerm) error

	ListCategories(ctx context.Context, activeOnly bool) ([]*domain.ResourceCategory, error)
	UpdateCategoryPrice(ctx context.Context, id int64, priceUGX int) (*domain.ResourceCategory, error)
	ListSubjects(ctx context.Context, classID *int64) ([]SubjectOption, error)

	Create(ctx context.Context, res *domain.AcademicResource) (*domain.AcademicResource, error)
	GetByID(ctx context.Context, id int64) (*domain.AcademicResource, error)
	GetViewByID(ctx context.Context, id int64) (*domain.AcademicResourceView, error)
	Update(ctx context.Context, res *domain.AcademicResource) error
	ReplaceFile(ctx context.Context, id int64, fileKey, fileName, fileMIME string, fileSize int64, previewKey *string) error
	SetPublished(ctx context.Context, id int64, published bool) error
	Delete(ctx context.Context, id int64) error
	ListViews(ctx context.Context, f ResourceFilter) ([]*domain.AcademicResourceView, int, error)
	ListPublishedCatalog(ctx context.Context) ([]*domain.AcademicResourceView, error)

	CreateOrder(ctx context.Context, order *domain.ResourceOrder, items []domain.ResourceOrderItem) (*domain.ResourceOrder, error)
	GetOrderByRef(ctx context.Context, orderRef string) (*domain.ResourceOrder, error)
	UpdateOrderStatus(ctx context.Context, id int64, status domain.ResourceOrderStatus, providerRef *string, paidAt *time.Time) error
	ListOrderItems(ctx context.Context, orderID int64) ([]*domain.ResourceOrderItemView, error)
	OrderHasResource(ctx context.Context, orderID, resourceID int64) (bool, error)
	ListOrdersByUser(ctx context.Context, userID int64) ([]*domain.ResourceOrder, error)
	LogDownload(ctx context.Context, log *domain.ResourceDownloadLog) error
}

type Repositories struct {
	User          UserRepository
	Lesson        LessonRepository
	Homework      HomeworkRepository
	Quiz          QuizRepository
	Subscription  SubscriptionRepository
	FreeTrial     FreeTrialRepository
	Payment       PaymentRepository
	PasswordReset PasswordResetRepository
	Notification  NotificationRepository
	Resource      ResourceRepository
}