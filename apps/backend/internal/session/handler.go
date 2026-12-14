package session

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/Satyajeet-Das/ai-scribe/internal/exam"
	httperrs "github.com/Satyajeet-Das/ai-scribe/internal/platform/http/errors"
	"github.com/Satyajeet-Das/ai-scribe/internal/platform/http/middleware"
	"github.com/Satyajeet-Das/ai-scribe/internal/platform/validation"
)

type Handler struct {
	service           Service
	heartbeatInterval time.Duration
	heartbeatLimit    echo.MiddlewareFunc
}

func NewHandler(service Service) *Handler {
	return &Handler{
		service:           service,
		heartbeatInterval: 15 * time.Second,
	}
}

// WithHeartbeat sets the interval clients are told to use, and a rate limit for
// the heartbeat route alone.
func (h *Handler) WithHeartbeat(interval time.Duration, limit echo.MiddlewareFunc) *Handler {
	h.heartbeatInterval = interval
	h.heartbeatLimit = limit
	return h
}

func (h *Handler) RegisterRoutes(g *echo.Group, authMiddleware echo.MiddlewareFunc) {
	sessions := g.Group("/sessions")
	if authMiddleware != nil {
		sessions.Use(authMiddleware)
	}

	sessions.POST("", h.StartSession)
	sessions.GET("", h.ListSessions)
	sessions.GET("/:id", h.GetSession)
	sessions.GET("/:id/current-question", h.GetCurrentQuestion)
	sessions.GET("/:id/questions/current", h.GetCurrentQuestion)
	sessions.POST("/:id/submit", h.SubmitSession)
	sessions.POST("/:id/next", h.NextQuestion)
	sessions.POST("/:id/previous", h.PreviousQuestion)
	var limit []echo.MiddlewareFunc
	if h.heartbeatLimit != nil {
		limit = append(limit, h.heartbeatLimit)
	}
	sessions.POST("/:id/heartbeat", h.Heartbeat, limit...)
}

func (h *Handler) StartSession(c echo.Context) error {
	var req StartSessionRequest
	if err := validation.BindAndValidate(c, &req); err != nil {
		return err
	}

	userIDStr := middleware.GetUserID(c)
	callerID, err := uuid.Parse(userIDStr)
	if err != nil {
		return httperrs.NewUnauthorizedError("invalid or missing user ID", false)
	}

	sess, durationMins, err := h.service.StartSession(c.Request().Context(), req, callerID)
	if err != nil {
		return h.mapError(err)
	}

	return c.JSON(http.StatusCreated, ToSessionResponse(sess, durationMins))
}

func (h *Handler) GetSession(c echo.Context) error {
	idParam := c.Param("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return httperrs.NewBadRequestError("Invalid session ID format", false, nil, nil, nil)
	}

	userIDStr := middleware.GetUserID(c)
	callerID, err := uuid.Parse(userIDStr)
	if err != nil {
		return httperrs.NewUnauthorizedError("invalid or missing user ID", false)
	}

	sess, durationMins, err := h.service.GetSession(c.Request().Context(), id, callerID)
	if err != nil {
		return h.mapError(err)
	}

	return c.JSON(http.StatusOK, ToSessionResponse(sess, durationMins))
}

func (h *Handler) SubmitSession(c echo.Context) error {
	idParam := c.Param("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return httperrs.NewBadRequestError("Invalid session ID format", false, nil, nil, nil)
	}

	userIDStr := middleware.GetUserID(c)
	callerID, err := uuid.Parse(userIDStr)
	if err != nil {
		return httperrs.NewUnauthorizedError("invalid or missing user ID", false)
	}

	sess, err := h.service.SubmitSession(c.Request().Context(), id, callerID)
	if err != nil {
		return h.mapError(err)
	}

	return c.JSON(http.StatusOK, SubmitSessionResponse{
		ID:          sess.ID,
		Status:      sess.Status,
		SubmittedAt: *sess.SubmittedAt,
		Message:     "Exam session submitted successfully",
	})
}

func (h *Handler) GetCurrentQuestion(c echo.Context) error {
	idParam := c.Param("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return httperrs.NewBadRequestError("Invalid session ID format", false, nil, nil, nil)
	}

	userIDStr := middleware.GetUserID(c)
	callerID, err := uuid.Parse(userIDStr)
	if err != nil {
		return httperrs.NewUnauthorizedError("invalid or missing user ID", false)
	}

	q, err := h.service.GetCurrentQuestion(c.Request().Context(), id, callerID)
	if err != nil {
		return h.mapError(err)
	}

	return c.JSON(http.StatusOK, q)
}

// Heartbeat keeps the student's clock running while the exam room is connected.
func (h *Handler) Heartbeat(c echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return httperrs.NewBadRequestError("Invalid session ID format", false, nil, nil, nil)
	}
	callerID, err := uuid.Parse(middleware.GetUserID(c))
	if err != nil {
		return httperrs.NewUnauthorizedError("invalid or missing user ID", false)
	}
	var req HeartbeatRequest
	if err := validation.BindAndValidate(c, &req); err != nil {
		return err
	}

	sess, durationMins, err := h.service.Heartbeat(c.Request().Context(), id, callerID, HeartbeatInput{
		ClientID: req.ClientID, IP: c.RealIP(), Signals: req.Signals,
	})
	if err != nil {
		return h.mapError(err)
	}
	return c.JSON(http.StatusOK, HeartbeatResponse{
		SessionResponse: ToSessionResponse(sess, durationMins),
		DisconnectCount: sess.DisconnectCount,
		OfflineSeconds:  sess.OfflineSeconds,
		IntervalSeconds: int(h.heartbeatInterval.Seconds()),
	})
}

func (h *Handler) mapError(err error) error {
	if errors.Is(err, ErrSessionNotFound) || errors.Is(err, ErrInvalidAssignment) || errors.Is(err, exam.ErrExamNotFound) {
		return httperrs.NewNotFoundError(err.Error(), true, nil)
	}
	if errors.Is(err, ErrUnauthorizedStudent) {
		return httperrs.NewForbiddenError("Forbidden: only the assigned student can access this session", false)
	}
	if errors.Is(err, ErrSessionAlreadySubmitted) {
		return httperrs.NewConflictError("session has already been submitted", true)
	}
	if errors.Is(err, ErrSessionExpired) {
		return httperrs.NewConflictError("session time has expired", true)
	}
	if errors.Is(err, ErrSessionNotInProgress) ||
		errors.Is(err, ErrAssignmentRevoked) ||
		errors.Is(err, ErrExamArchived) ||
		errors.Is(err, ErrExamNotPublished) ||
		errors.Is(err, ErrActiveSessionAlreadyExists) ||
		errors.Is(err, ErrNoNextQuestion) ||
		errors.Is(err, ErrNoPreviousQuestion) ||
		errors.Is(err, ErrNoQuestionsInExam) ||
		errors.Is(err, ErrInvalidTransition) {
		return httperrs.NewBadRequestError(err.Error(), false, nil, nil, nil)
	}
	return httperrs.NewInternalServerError()
}

func (h *Handler) NextQuestion(c echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return httperrs.NewBadRequestError("invalid session id", false, nil, nil, nil)
	}

	userID := middleware.GetUserID(c)
	callerID, err := uuid.Parse(userID)
	if err != nil {
		return httperrs.NewUnauthorizedError("invalid or missing user ID", false)
	}

	sess, err := h.service.NextQuestion(c.Request().Context(), id, callerID)
	if err != nil {
		return h.mapError(err)
	}

	return c.JSON(http.StatusOK, ToSessionResponse(sess, 0))
}

func (h *Handler) PreviousQuestion(c echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return httperrs.NewBadRequestError("invalid session id", false, nil, nil, nil)
	}

	userID := middleware.GetUserID(c)
	callerID, err := uuid.Parse(userID)
	if err != nil {
		return httperrs.NewUnauthorizedError("invalid or missing user ID", false)
	}

	sess, err := h.service.PreviousQuestion(c.Request().Context(), id, callerID)
	if err != nil {
		return h.mapError(err)
	}

	return c.JSON(http.StatusOK, ToSessionResponse(sess, 0))
}

func (h *Handler) ListSessions(c echo.Context) error {
	userIDStr := middleware.GetUserID(c)
	callerID, err := uuid.Parse(userIDStr)
	if err != nil {
		return httperrs.NewUnauthorizedError("invalid or missing user ID", false)
	}

	limit := 20
	if l := c.QueryParam("limit"); l != "" {
		if val, parseErr := strconv.Atoi(l); parseErr == nil && val > 0 {
			limit = val
		}
	}

	offset := 0
	if o := c.QueryParam("offset"); o != "" {
		if val, parseErr := strconv.Atoi(o); parseErr == nil && val >= 0 {
			offset = val
		}
	}

	sessions, total, err := h.service.ListSessions(c.Request().Context(), callerID, limit, offset)
	if err != nil {
		return h.mapError(err)
	}

	sessionResponses := make([]SessionResponse, len(sessions))
	for i, s := range sessions {
		sessionResponses[i] = ToSessionResponse(&s, 0)
	}

	return c.JSON(http.StatusOK, PaginatedSessionsResponse{
		Sessions: sessionResponses,
		Total:    total,
		Limit:    limit,
		Offset:   offset,
	})
}
