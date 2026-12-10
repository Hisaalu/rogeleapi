package scheduler

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/Hisaalu/rogele/internal/domain"
	"github.com/Hisaalu/rogele/internal/mailer"
)

type Notifier interface {
	NotifyUser(
		ctx context.Context,
		userID int64,
		notifType domain.NotificationType,
		title string,
		message string,
		link *string,
	) error
}

type ExpiryScheduler struct {
	db            *sql.DB
	mailer        *mailer.Service
	notifications Notifier
	log           *slog.Logger
	webURL        string
}

func NewExpiryScheduler(
	db *sql.DB,
	mailerSvc *mailer.Service,
	notifications Notifier,
	log *slog.Logger,
	webURL string,
) *ExpiryScheduler {
	return &ExpiryScheduler{
		db:            db,
		mailer:        mailerSvc,
		notifications: notifications,
		log:           log,
		webURL:        webURL,
	}
}

func (s *ExpiryScheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	s.runOnce(ctx)

	for {
		select {
		case <-ctx.Done():
			s.log.Info("expiry scheduler stopped")
			return
		case <-ticker.C:
			s.runOnce(ctx)
		}
	}
}

func (s *ExpiryScheduler) runOnce(ctx context.Context) {
	s.sendSubscriptionReminders(ctx)
	s.sendTrialReminders(ctx)
}

func computeDaysLeft(endDate time.Time) int {
	hoursLeft := time.Until(endDate).Hours()
	if hoursLeft <= 0 {
		return 0
	}
	return int(math.Ceil(hoursLeft / 24))
}

func (s *ExpiryScheduler) sendSubscriptionReminders(ctx context.Context) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.id, s.user_id, s.end_date, u.email, u.first_name, u.role
		FROM subscriptions s
		INNER JOIN users u ON u.id = s.user_id
		WHERE s.status = 'active'
		  AND s.expiry_reminder_sent = false
		  AND s.end_date BETWEEN CURRENT_TIMESTAMP + INTERVAL '2 days'
		                     AND CURRENT_TIMESTAMP + INTERVAL '3 days'
	`)
	if err != nil {
		s.log.Error("subscription reminder query", "error", err)
		return
	}
	defer rows.Close()

	type item struct {
		subID     int64
		userID    int64
		endDate   time.Time
		email     string
		firstName sql.NullString
		role      sql.NullString
	}

	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.subID, &it.userID, &it.endDate, &it.email, &it.firstName, &it.role); err != nil {
			s.log.Error("subscription reminder scan", "error", err)
			continue
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		s.log.Error("subscription reminder rows", "error", err)
		return
	}

	sentCount := 0
	for _, it := range items {
		daysLeft := computeDaysLeft(it.endDate)

		name := "there"
		if it.firstName.Valid && strings.TrimSpace(it.firstName.String) != "" {
			name = strings.TrimSpace(it.firstName.String)
		}

		subPath := "/learner/subscription"
		if it.role.Valid && !strings.EqualFold(strings.TrimSpace(it.role.String), "learner") {
			subPath = "/subscription"
		}
		subURL := s.webURL + subPath

		vars := map[string]any{
			"FirstName": name,
			"EndDate":   it.endDate.Format("January 2, 2006"),
			"DaysLeft":  daysLeft,
			"RenewLink": subURL,
		}

		var firstNamePtr *string
		if it.firstName.Valid && strings.TrimSpace(it.firstName.String) != "" {
			trimmed := strings.TrimSpace(it.firstName.String)
			firstNamePtr = &trimmed
		}

		if _, err := s.mailer.Enqueue(ctx, "subscription_expiring", it.email, firstNamePtr, vars); err != nil {
			s.log.Warn("subscription reminder enqueue failed", "sub_id", it.subID, "error", err)
			continue
		}

		if s.notifications != nil {
			title := "Subscription expiring soon"
			msg := fmt.Sprintf("Your subscription expires in %d day(s). Renew to keep full access.", daysLeft)
			if err := s.notifications.NotifyUser(ctx, it.userID, domain.NotificationTypeSubscription, title, msg, &subURL); err != nil {
				s.log.Warn("subscription in-app notification failed", "sub_id", it.subID, "user_id", it.userID, "error", err)
			}
		}

		if _, err := s.db.ExecContext(ctx,
			`UPDATE subscriptions SET expiry_reminder_sent = true WHERE id = $1`, it.subID); err != nil {
			s.log.Warn("mark subscription reminder sent", "sub_id", it.subID, "error", err)
			continue
		}
		sentCount++
	}

	if sentCount > 0 {
		s.log.Info("subscription reminders queued", "count", sentCount)
	}
}

func (s *ExpiryScheduler) sendTrialReminders(ctx context.Context) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.user_id, t.end_date, u.email, u.first_name
		FROM free_trials t
		INNER JOIN users u ON u.id = t.user_id
		WHERE t.notification_sent = false
		  AND t.converted_to_subscriber = false
		  AND u.role::text IN ('learner', 'external')
		  AND t.end_date BETWEEN CURRENT_TIMESTAMP + INTERVAL '2 days'
		                     AND CURRENT_TIMESTAMP + INTERVAL '3 days'
	`)
	if err != nil {
		s.log.Error("trial reminder query", "error", err)
		return
	}
	defer rows.Close()

	type item struct {
		trialID   int64
		userID    int64
		endDate   time.Time
		email     string
		firstName sql.NullString
	}

	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.trialID, &it.userID, &it.endDate, &it.email, &it.firstName); err != nil {
			s.log.Error("trial reminder scan", "error", err)
			continue
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		s.log.Error("trial reminder rows", "error", err)
		return
	}

	sentCount := 0
	for _, it := range items {
		daysLeft := computeDaysLeft(it.endDate)

		name := "there"
		if it.firstName.Valid && strings.TrimSpace(it.firstName.String) != "" {
			name = strings.TrimSpace(it.firstName.String)
		}

		subscribeURL := s.webURL + "/learner/subscription"

		vars := map[string]any{
			"FirstName":     name,
			"EndDate":       it.endDate.Format("January 2, 2006"),
			"DaysLeft":      daysLeft,
			"SubscribeLink": subscribeURL,
		}

		var firstNamePtr *string
		if it.firstName.Valid && strings.TrimSpace(it.firstName.String) != "" {
			trimmed := strings.TrimSpace(it.firstName.String)
			firstNamePtr = &trimmed
		}

		if _, err := s.mailer.Enqueue(ctx, "trial_ending", it.email, firstNamePtr, vars); err != nil {
			s.log.Warn("trial reminder enqueue failed", "trial_id", it.trialID, "error", err)
			continue
		}

		if s.notifications != nil {
			title := "Trial ending soon"
			msg := fmt.Sprintf("Your free trial ends in %d day(s). Subscribe to keep using the platform.", daysLeft)
			if err := s.notifications.NotifyUser(ctx, it.userID, domain.NotificationTypeTrial, title, msg, &subscribeURL); err != nil {
				s.log.Warn("trial in-app notification failed", "trial_id", it.trialID, "user_id", it.userID, "error", err)
			}
		}

		if _, err := s.db.ExecContext(ctx,
			`UPDATE free_trials SET notification_sent = true WHERE id = $1`, it.trialID); err != nil {
			s.log.Warn("mark trial reminder sent", "trial_id", it.trialID, "error", err)
			continue
		}
		sentCount++
	}

	if sentCount > 0 {
		s.log.Info("trial reminders queued", "count", sentCount)
	}
}

func (s *ExpiryScheduler) RunQuizExpiry(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Minute)
	defer ticker.Stop()

	s.expireQuizzes(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.expireQuizzes(ctx)
		}
	}
}

func (s *ExpiryScheduler) expireQuizzes(ctx context.Context) {
	query := `
		SELECT a.id, a.quiz_id
		FROM quiz_attempts a
		INNER JOIN quizzes q ON q.id = a.quiz_id
		WHERE a.status = 'in_progress'
		  AND q.time_limit IS NOT NULL
		  AND q.time_limit > 0
		  AND (a.started_at + (q.time_limit * INTERVAL '1 minute')) < NOW()
	`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		s.log.Error("quiz expiry query failed", "error", err)
		return
	}
	defer rows.Close()

	type expiredAttempt struct {
		AttemptID int64
		QuizID    int64
	}
	var expired []expiredAttempt
	for rows.Next() {
		var e expiredAttempt
		if err := rows.Scan(&e.AttemptID, &e.QuizID); err == nil {
			expired = append(expired, e)
		}
	}
	if err := rows.Err(); err != nil {
		s.log.Error("quiz expiry rows failed", "error", err)
		return
	}

	for _, e := range expired {
		s.autoSubmitAttempt(ctx, e.AttemptID, e.QuizID)
	}
}

func (s *ExpiryScheduler) loadQuizQuestions(ctx context.Context, quizID int64) ([]struct {
	ID      int64
	Correct sql.NullString
}, error) {
	qRows, err := s.db.QueryContext(ctx, `SELECT id, correct_answer FROM quiz_questions WHERE quiz_id = $1`, quizID)
	if err != nil {
		return nil, err
	}
	defer qRows.Close()

	var questions []struct {
		ID      int64
		Correct sql.NullString
	}
	for qRows.Next() {
		var q struct {
			ID      int64
			Correct sql.NullString
		}
		if err := qRows.Scan(&q.ID, &q.Correct); err == nil {
			questions = append(questions, q)
		}
	}
	return questions, qRows.Err()
}

func (s *ExpiryScheduler) loadSavedAnswers(ctx context.Context, attemptID int64) (map[int64]int, error) {
	aRows, err := s.db.QueryContext(ctx, `SELECT question_id, selected_answer FROM quiz_attempt_answers WHERE attempt_id = $1`, attemptID)
	if err != nil {
		return nil, err
	}
	defer aRows.Close()

	saved := make(map[int64]int)
	for aRows.Next() {
		var qID int64
		var sel sql.NullInt64
		if err := aRows.Scan(&qID, &sel); err == nil && sel.Valid {
			saved[qID] = int(sel.Int64)
		}
	}
	return saved, aRows.Err()
}

func (s *ExpiryScheduler) autoSubmitAttempt(ctx context.Context, attemptID, quizID int64) {
	questions, err := s.loadQuizQuestions(ctx, quizID)
	if err != nil {
		s.log.Error("quiz questions query failed", "quiz_id", quizID, "error", err)
		return
	}

	saved, err := s.loadSavedAnswers(ctx, attemptID)
	if err != nil {
		s.log.Error("quiz answers query failed", "attempt_id", attemptID, "error", err)
		return
	}

	correctCount := 0
	for _, q := range questions {
		if ans, ok := saved[q.ID]; ok && q.Correct.Valid {
			letter := ""
			switch ans {
			case 0:
				letter = "A"
			case 1:
				letter = "B"
			case 2:
				letter = "C"
			case 3:
				letter = "D"
			}
			if letter != "" && strings.EqualFold(letter, strings.TrimSpace(q.Correct.String)) {
				correctCount++
			}
		}
	}

	total := len(questions)
	score := 0
	if total > 0 {
		score = (correctCount * 100) / total
	}

	_, err = s.db.ExecContext(ctx, `
		UPDATE quiz_attempts 
		SET status = 'expired', score = $1, total_questions = $2, correct_answers = $3, completed_at = NOW() 
		WHERE id = $4
	`, score, total, correctCount, attemptID)

	if err != nil {
		s.log.Error("auto-submit failed", "attempt_id", attemptID, "err", err)
	} else {
		s.log.Info("auto-submitted expired quiz", "attempt_id", attemptID, "score", score)
	}
}