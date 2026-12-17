package handler

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/lib/pq"

	"github.com/Hisaalu/rogele/internal/domain"
	"github.com/Hisaalu/rogele/internal/dto"
	"github.com/Hisaalu/rogele/internal/httputil"
	"github.com/Hisaalu/rogele/internal/repository"
	"github.com/Hisaalu/rogele/internal/server/middleware"
	"github.com/Hisaalu/rogele/internal/service"
)

type HomeworkHandler struct {
	svc *service.HomeworkService
	db  *sql.DB
	log *slog.Logger
}

func closeRows(rows *sql.Rows, log *slog.Logger) {
	if err := rows.Err(); err != nil {
		log.Error("failed to iterate over sql rows", "error", err)
	}
	rows.Close()
}

func NewHomeworkHandler(svc *service.HomeworkService, db *sql.DB, log *slog.Logger) *HomeworkHandler {
	return &HomeworkHandler{
		svc: svc,
		db:  db,
		log: log,
	}
}

func (h *HomeworkHandler) enrichHomeworks(ctx context.Context, hws []*domain.Homework, viewerID int64) []dto.HomeworkResponse {
	if len(hws) == 0 {
		return []dto.HomeworkResponse{}
	}

	classIDs := make([]int64, 0, len(hws))
	subjectIDs := make([]int64, 0, len(hws))
	homeworkIDs := make([]int64, 0, len(hws))
	teacherIDs := make([]int64, 0, len(hws))
	seenClass := map[int64]bool{}
	seenSubject := map[int64]bool{}
	seenTeacher := map[int64]bool{}

	for _, hw := range hws {
		if !seenClass[hw.ClassID] {
			seenClass[hw.ClassID] = true
			classIDs = append(classIDs, hw.ClassID)
		}
		if !seenSubject[hw.SubjectID] {
			seenSubject[hw.SubjectID] = true
			subjectIDs = append(subjectIDs, hw.SubjectID)
		}
		if hw.TeacherID > 0 && !seenTeacher[hw.TeacherID] {
			seenTeacher[hw.TeacherID] = true
			teacherIDs = append(teacherIDs, hw.TeacherID)
		}
		homeworkIDs = append(homeworkIDs, hw.ID)
	}

	classNames := map[int64]string{}
	subjectNames := map[int64]string{}
	submissionCounts := map[int64]int{}
	teacherNames := map[int64]string{}
	teacherPhotos := map[int64]string{}
	bookmarkedSet := map[int64]bool{}

	if h.db != nil {
		if rows, err := h.db.QueryContext(ctx,
			`SELECT id, name FROM classes WHERE id = ANY($1)`,
			pq.Array(classIDs),
		); err == nil {
			for rows.Next() {
				var id int64
				var name string
				if rows.Scan(&id, &name) == nil {
					classNames[id] = name
				}
			}
			closeRows(rows, h.log)
		}

		if rows, err := h.db.QueryContext(ctx,
			`SELECT id, name FROM subjects WHERE id = ANY($1)`,
			pq.Array(subjectIDs),
		); err == nil {
			for rows.Next() {
				var id int64
				var name string
				if rows.Scan(&id, &name) == nil {
					subjectNames[id] = name
				}
			}
			closeRows(rows, h.log)
		}

		if len(teacherIDs) > 0 {
			if rows, err := h.db.QueryContext(ctx,
				`SELECT id, COALESCE(first_name,''), COALESCE(last_name,''), profile_photo 
				 FROM users WHERE id = ANY($1)`,
				pq.Array(teacherIDs),
			); err == nil {
				for rows.Next() {
					var id int64
					var first, last string
					var photo sql.NullString
					if rows.Scan(&id, &first, &last, &photo) == nil {
						name := strings.TrimSpace(first + " " + last)
						if name != "" {
							teacherNames[id] = name
						}
						if photo.Valid {
							teacherPhotos[id] = photo.String
						}
					}
				}
				closeRows(rows, h.log)
			}
		}

		if rows, err := h.db.QueryContext(ctx,
			`SELECT homework_id, COUNT(*)::int FROM homework_submissions WHERE homework_id = ANY($1) GROUP BY homework_id`,
			pq.Array(homeworkIDs),
		); err == nil {
			for rows.Next() {
				var id int64
				var n int
				if rows.Scan(&id, &n) == nil {
					submissionCounts[id] = n
				}
			}
			closeRows(rows, h.log)
		}

		if viewerID > 0 && len(homeworkIDs) > 0 {
			if rows, err := h.db.QueryContext(ctx,
				`SELECT homework_id FROM bookmarks WHERE user_id = $1 AND homework_id = ANY($2)`,
				viewerID, pq.Array(homeworkIDs),
			); err == nil {
				for rows.Next() {
					var hwID int64
					if rows.Scan(&hwID) == nil {
						bookmarkedSet[hwID] = true
					}
				}
				closeRows(rows, h.log)
			}
		}
	}

	out := make([]dto.HomeworkResponse, 0, len(hws))
	for _, hw := range hws {
		res := dto.HomeworkFromDomain(hw)
		if name, ok := classNames[hw.ClassID]; ok {
			res.ClassName = &name
		}
		if name, ok := subjectNames[hw.SubjectID]; ok {
			res.SubjectName = &name
		}
		if name, ok := teacherNames[hw.TeacherID]; ok {
			res.TeacherName = &name
		}
		if photo, ok := teacherPhotos[hw.TeacherID]; ok {
			res.TeacherProfilePhoto = &photo
		}
		res.SubmissionsCount = submissionCounts[hw.ID]
		res.IsBookmarked = bookmarkedSet[hw.ID]
		out = append(out, res)
	}
	return out
}

func (h *HomeworkHandler) ToggleBookmark(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "id must be an integer")
		return
	}

	bookmarked, err := h.svc.ToggleBookmark(r.Context(), actor.UserID, id)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	httputil.JSON(w, http.StatusOK, dto.BookmarkToggleResponse{
		Bookmarked: bookmarked,
	})
}

func (h *HomeworkHandler) ListBookmarks(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}

	homeworks, err := h.svc.ListBookmarks(r.Context(), actor.UserID)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	enriched := h.enrichHomeworks(r.Context(), homeworks, actor.UserID)
	for i := range enriched {
		enriched[i].IsBookmarked = true
	}

	httputil.JSON(w, http.StatusOK, map[string]any{
		"data": enriched,
		"meta": map[string]int{
			"page":      1,
			"per_page":  len(enriched),
			"total":     len(enriched),
			"last_page": 1,
		},
	})
}

func (h *HomeworkHandler) List(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	perPage, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if perPage < 1 {
		perPage = 20
	}
	if perPage > 100 {
		perPage = 100
	}
	if page < 1 {
		page = 1
	}

	f := repository.HomeworkFilter{
		Search: r.URL.Query().Get("q"),
		Limit:  perPage,
		Offset: (page - 1) * perPage,
	}

	if v := r.URL.Query().Get("class_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			f.ClassID = &id
		}
	}
	if v := r.URL.Query().Get("subject_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			f.SubjectID = &id
		}
	}
	if v := r.URL.Query().Get("status"); v != "" && v != "all" {
		f.StatusFilter = &v
	}

	homeworks, total, err := h.svc.List(r.Context(), actor, f)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	lastPage := 1
	if perPage > 0 && total > 0 {
		lastPage = (total + perPage - 1) / perPage
	}

	httputil.JSON(w, http.StatusOK, map[string]any{
		"data": h.enrichHomeworks(r.Context(), homeworks, actor.UserID),
		"meta": map[string]int{
			"page":      page,
			"per_page":  perPage,
			"total":     total,
			"last_page": lastPage,
		},
	})
}

func (h *HomeworkHandler) Get(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "id must be an integer")
		return
	}

	hw, err := h.svc.GetByID(r.Context(), id, actor)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	out := h.enrichHomeworks(r.Context(), []*domain.Homework{hw}, actor.UserID)
	if len(out) == 0 {
		httputil.JSON(w, http.StatusOK, dto.HomeworkFromDomain(hw))
		return
	}
	httputil.JSON(w, http.StatusOK, out[0])
}

func (h *HomeworkHandler) Create(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	if actor.Role != domain.RoleAdmin && actor.Role != domain.RoleTeacher {
		httputil.Error(w, http.StatusForbidden, "FORBIDDEN", "only teachers and admins can create homework")
		return
	}

	var req dto.CreateHomeworkRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	hw, err := h.svc.Create(r.Context(), actor.UserID, service.CreateHomeworkInput{
		Title:       req.Title,
		Description: req.Description,
		ClassID:     req.ClassID,
		SubjectID:   req.SubjectID,
		DueDate:     req.DueDate,
	})
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	out := h.enrichHomeworks(r.Context(), []*domain.Homework{hw}, actor.UserID)
	if len(out) == 0 {
		httputil.JSON(w, http.StatusCreated, dto.HomeworkFromDomain(hw))
		return
	}
	httputil.JSON(w, http.StatusCreated, out[0])
}

func (h *HomeworkHandler) Update(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "id must be an integer")
		return
	}

	var req dto.UpdateHomeworkRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	hw, err := h.svc.Update(r.Context(), id, actor, service.UpdateHomeworkInput{
		Title:       req.Title,
		Description: req.Description,
		ClassID:     req.ClassID,
		SubjectID:   req.SubjectID,
		DueDate:     req.DueDate,
		IsActive:    req.IsActive,
	})
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	out := h.enrichHomeworks(r.Context(), []*domain.Homework{hw}, actor.UserID)
	if len(out) == 0 {
		httputil.JSON(w, http.StatusOK, dto.HomeworkFromDomain(hw))
		return
	}
	httputil.JSON(w, http.StatusOK, out[0])
}

func (h *HomeworkHandler) Delete(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "id must be an integer")
		return
	}
	if err := h.svc.Delete(r.Context(), id, actor); err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.NoContent(w)
}

func (h *HomeworkHandler) ListAttachments(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "id must be an integer")
		return
	}
	attachments, err := h.svc.ListAttachments(r.Context(), id, actor)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.JSON(w, http.StatusOK, dto.AttachmentsFromDomain(attachments))
}

func (h *HomeworkHandler) AddAttachment(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "id must be an integer")
		return
	}
	var req dto.CreateAttachmentRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	fileName := ""
	if req.FileName != nil {
		fileName = *req.FileName
	}
	filePath := ""
	if req.FilePath != nil {
		filePath = *req.FilePath
	}

	a, err := h.svc.AddAttachment(r.Context(), id, actor, &domain.HomeworkAttachment{
		FileName: fileName,
		FilePath: filePath,
		FileSize: req.FileSize,
	})
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.JSON(w, http.StatusCreated, dto.AttachmentFromDomain(a))
}

func (h *HomeworkHandler) DeleteAttachment(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	hwID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "homework id must be an integer")
		return
	}
	attachID, err := strconv.ParseInt(chi.URLParam(r, "attachmentId"), 10, 64)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "attachment id must be an integer")
		return
	}
	if err := h.svc.DeleteAttachment(r.Context(), hwID, attachID, actor); err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.NoContent(w)
}

func (h *HomeworkHandler) batchSubmissionFiles(ctx context.Context, subIDs []int64) map[int64][]*domain.HomeworkSubmissionFile {
	if len(subIDs) == 0 {
		return nil
	}

	rows, err := h.db.QueryContext(ctx, `
		SELECT id, submission_id, file_name, file_path, file_size 
		FROM homework_submission_files 
		WHERE submission_id = ANY($1)
	`, pq.Array(subIDs))
	if err != nil {
		return nil
	}
	defer rows.Close()

	res := make(map[int64][]*domain.HomeworkSubmissionFile)
	for rows.Next() {
		var f domain.HomeworkSubmissionFile
		if rows.Scan(&f.ID, &f.SubmissionID, &f.FileName, &f.FilePath, &f.FileSize) == nil {
			res[f.SubmissionID] = append(res[f.SubmissionID], &f)
		}
	}

	if err := rows.Err(); err != nil {
		h.log.Warn("failed to iterate submission files", "error", err)
	}

	return res
}

func (h *HomeworkHandler) ListSubmissions(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)

	submissions, err := h.svc.ListSubmissions(r.Context(), id, actor)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	subIDs := make([]int64, len(submissions))
	for i, s := range submissions {
		subIDs[i] = s.ID
	}
	filesMap := h.batchSubmissionFiles(r.Context(), subIDs)

	httputil.JSON(w, http.StatusOK, dto.SubmissionsFromDomain(submissions, filesMap))
}

func (h *HomeworkHandler) MySubmissions(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}

	submissions, err := h.svc.ListMySubmissions(r.Context(), actor)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	subIDs := make([]int64, len(submissions))
	for i, s := range submissions {
		subIDs[i] = s.ID
	}
	filesMap := h.batchSubmissionFiles(r.Context(), subIDs)

	httputil.JSON(w, http.StatusOK, dto.SubmissionsFromDomain(submissions, filesMap))
}

func (h *HomeworkHandler) Submit(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "id must be an integer")
		return
	}
	var req dto.SubmitHomeworkRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	sub, err := h.svc.Submit(r.Context(), id, actor, req.TextAnswer)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	files, _ := h.svc.ListSubmissionFiles(r.Context(), sub.ID, actor)
	httputil.JSON(w, http.StatusCreated, dto.SubmissionFromDomain(sub, files))
}

func (h *HomeworkHandler) Grade(w http.ResponseWriter, r *http.Request) {
	h.GradeSubmission(w, r)
}

func (h *HomeworkHandler) GradeSubmission(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "submissionId"), 10, 64)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "submission id must be an integer")
		return
	}
	var req dto.GradeSubmissionRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	sub, err := h.svc.GradeSubmission(r.Context(), id, actor, req.Grade, req.Feedback)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	files, _ := h.svc.ListSubmissionFiles(r.Context(), sub.ID, actor)
	httputil.JSON(w, http.StatusOK, dto.SubmissionFromDomain(sub, files))
}

func (h *HomeworkHandler) DeleteSubmission(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}

	id, err := strconv.ParseInt(chi.URLParam(r, "submissionId"), 10, 64)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "submission id must be an integer")
		return
	}

	if err := h.svc.DeleteSubmission(r.Context(), id, actor); err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.NoContent(w)
}

func (h *HomeworkHandler) ListSubmissionFiles(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "submissionId"), 10, 64)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "submission id must be an integer")
		return
	}
	files, err := h.svc.ListSubmissionFiles(r.Context(), id, actor)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	out := make([]dto.SubmissionFileResponse, 0, len(files))
	for _, f := range files {
		out = append(out, dto.SubmissionFileResponse{
			ID:           f.ID,
			SubmissionID: f.SubmissionID,
			FileName:     f.FileName,
			FilePath:     f.FilePath,
			FileSize:     f.FileSize,
		})
	}
	httputil.JSON(w, http.StatusOK, out)
}

func (h *HomeworkHandler) AddSubmissionFile(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "submissionId"), 10, 64)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "submission id must be an integer")
		return
	}
	var req dto.CreateSubmissionFileRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	fileName := ""
	if req.FileName != nil {
		fileName = *req.FileName
	}
	filePath := ""
	if req.FilePath != nil {
		filePath = *req.FilePath
	}

	f, err := h.svc.AddSubmissionFile(r.Context(), id, actor, &domain.HomeworkSubmissionFile{
		FileName: fileName,
		FilePath: filePath,
		FileSize: req.FileSize,
	})
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.JSON(w, http.StatusCreated, dto.SubmissionFileResponse{
		ID:           f.ID,
		SubmissionID: f.SubmissionID,
		FileName:     f.FileName,
		FilePath:     f.FilePath,
		FileSize:     f.FileSize,
	})
}

func (h *HomeworkHandler) DeleteSubmissionFile(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "fileId"), 10, 64)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "file id must be an integer")
		return
	}
	if err := h.svc.DeleteSubmissionFile(r.Context(), id, actor); err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.NoContent(w)
}

func (h *HomeworkHandler) actor(w http.ResponseWriter, r *http.Request) (service.ActorContext, bool) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		httputil.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return service.ActorContext{}, false
	}
	return service.ActorContext{
		UserID: claims.UserID,
		Role:   claims.Role,
	}, true
}

var _ = time.Now
