package monitoring

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	platformauth "github.com/Satyajeet-Das/ai-scribe/internal/platform/auth"
	httperrs "github.com/Satyajeet-Das/ai-scribe/internal/platform/http/errors"
	"github.com/Satyajeet-Das/ai-scribe/internal/session"
)

// Handler serves the monitoring endpoints.
type Handler struct {
	service *Service
}

// NewHandler builds the monitoring handler.
func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// RegisterRoutes mounts the endpoints. staff is a first gate that admits
// teachers, proctors and administrators; the service decides which exams each
// may see.
func (h *Handler) RegisterRoutes(g *echo.Group, authMiddleware, staff echo.MiddlewareFunc) {
	mw := []echo.MiddlewareFunc{authMiddleware, staff}

	g.GET("/exams/:exam_id/proctors", h.ListProctors, mw...)
	g.POST("/exams/:exam_id/proctors", h.AssignProctor, mw...)
	g.DELETE("/exams/:exam_id/proctors/:proctor_id", h.RemoveProctor, mw...)

	g.GET("/monitoring/exams", h.ListExams, mw...)
	g.GET("/monitoring/exams/:exam_id/sessions", h.ListSessions, mw...)
	g.GET("/monitoring/sessions/:id", h.GetSession, mw...)
	g.POST("/monitoring/sessions/:id/extra-time", h.GrantExtraTime, mw...)
	g.GET("/monitoring/alerts", h.ListAlerts, mw...)
	g.POST("/monitoring/alerts/:id/acknowledge", h.Acknowledge, mw...)
	g.GET("/monitoring/summary", h.Summary, mw...)
}

func caller(c echo.Context) Caller {
	id, err := platformauth.GetCallerUserID(c)
	if err != nil {
		id = uuid.Nil
	}
	return Caller{ID: id, Role: platformauth.GetCallerRole(c)}
}

func meta(c echo.Context) Meta {
	return Meta{RequestID: c.Response().Header().Get(echo.HeaderXRequestID), IP: c.RealIP()}
}

func param(c echo.Context, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		return uuid.Nil, httperrs.NewBadRequestError("Invalid "+name+" format", false, nil, nil, nil)
	}
	return id, nil
}

func queryInt(c echo.Context, name string) int {
	v, _ := strconv.Atoi(c.QueryParam(name))
	return v
}

func bind(c echo.Context, v any) error {
	if err := c.Bind(v); err != nil {
		return httperrs.NewBadRequestError("Invalid request body", false, nil, nil, nil)
	}
	return nil
}

func mapError(err error) error {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, session.ErrSessionNotFound):
		return httperrs.NewNotFoundError("not found", true, nil)
	case errors.Is(err, ErrForbiddenRole):
		return httperrs.NewForbiddenError("Forbidden: insufficient role permissions", false)
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrNotProctor), errors.Is(err, session.ErrUntimedExam):
		return httperrs.NewBadRequestError(err.Error(), true, nil, nil, nil)
	case errors.Is(err, session.ErrSessionNotInProgress), errors.Is(err, session.ErrSessionExpired),
		errors.Is(err, session.ErrExtensionLimit), errors.Is(err, session.ErrExtensionRequestReused),
		errors.Is(err, session.ErrSessionLocked):
		return httperrs.NewConflictError(err.Error(), true)
	}
	return httperrs.NewInternalServerError()
}

// ListProctors handles GET /exams/:exam_id/proctors.
func (h *Handler) ListProctors(c echo.Context) error {
	examID, err := param(c, "exam_id")
	if err != nil {
		return err
	}
	proctors, err := h.service.ListProctors(c.Request().Context(), examID, caller(c))
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{"proctors": proctors})
}

// AssignProctorRequest names the proctor to assign.
type AssignProctorRequest struct {
	Email string `json:"email"`
}

// AssignProctor handles POST /exams/:exam_id/proctors.
func (h *Handler) AssignProctor(c echo.Context) error {
	examID, err := param(c, "exam_id")
	if err != nil {
		return err
	}
	var req AssignProctorRequest
	if err := bind(c, &req); err != nil {
		return err
	}
	proctors, err := h.service.AssignProctor(c.Request().Context(), examID, req.Email, caller(c), meta(c))
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{"proctors": proctors})
}

// RemoveProctor handles DELETE /exams/:exam_id/proctors/:proctor_id.
func (h *Handler) RemoveProctor(c echo.Context) error {
	examID, err := param(c, "exam_id")
	if err != nil {
		return err
	}
	proctorID, err := param(c, "proctor_id")
	if err != nil {
		return err
	}
	if err := h.service.RemoveProctor(c.Request().Context(), examID, proctorID, caller(c), meta(c)); err != nil {
		return mapError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

// ListExams handles GET /monitoring/exams.
func (h *Handler) ListExams(c echo.Context) error {
	exams, err := h.service.Exams(c.Request().Context(), caller(c))
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{"exams": exams})
}

// ListSessions handles GET /monitoring/exams/:exam_id/sessions.
func (h *Handler) ListSessions(c echo.Context) error {
	examID, err := param(c, "exam_id")
	if err != nil {
		return err
	}
	page, err := h.service.Sessions(c.Request().Context(), examID, SessionFilter{
		State: c.QueryParam("state"), Search: c.QueryParam("search"),
		Limit: queryInt(c, "limit"), Offset: queryInt(c, "offset"),
	}, caller(c))
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, page)
}

// GetSession handles GET /monitoring/sessions/:id.
func (h *Handler) GetSession(c echo.Context) error {
	id, err := param(c, "id")
	if err != nil {
		return err
	}
	detail, err := h.service.Session(c.Request().Context(), id, caller(c))
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, detail)
}

// ExtraTimeRequest asks for more time for a student.
type ExtraTimeRequest struct {
	Minutes   int       `json:"minutes"`
	Reason    string    `json:"reason"`
	RequestID uuid.UUID `json:"requestId"`
}

// GrantExtraTime handles POST /monitoring/sessions/:id/extra-time.
func (h *Handler) GrantExtraTime(c echo.Context) error {
	id, err := param(c, "id")
	if err != nil {
		return err
	}
	var req ExtraTimeRequest
	if err := bind(c, &req); err != nil {
		return err
	}
	view, err := h.service.GrantExtraTime(c.Request().Context(), id,
		ExtraTime{Minutes: req.Minutes, Reason: req.Reason, RequestID: req.RequestID}, caller(c), meta(c))
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, view)
}

// ListAlerts handles GET /monitoring/alerts.
func (h *Handler) ListAlerts(c echo.Context) error {
	var examID uuid.UUID
	if v := c.QueryParam("examId"); v != "" {
		var err error
		if examID, err = uuid.Parse(v); err != nil {
			return httperrs.NewBadRequestError("Invalid examId format", false, nil, nil, nil)
		}
	}
	page, err := h.service.Alerts(c.Request().Context(), AlertFilter{
		Status: c.QueryParam("status"), ExamID: examID,
		Limit: queryInt(c, "limit"), Offset: queryInt(c, "offset"),
	}, caller(c))
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, page)
}

// AcknowledgeRequest is an optional note on an alert.
type AcknowledgeRequest struct {
	Note string `json:"note"`
}

// Acknowledge handles POST /monitoring/alerts/:id/acknowledge.
func (h *Handler) Acknowledge(c echo.Context) error {
	id, err := param(c, "id")
	if err != nil {
		return err
	}
	var req AcknowledgeRequest
	if c.Request().ContentLength != 0 {
		if err := bind(c, &req); err != nil {
			return err
		}
	}
	alert, err := h.service.Acknowledge(c.Request().Context(), id, req.Note, caller(c), meta(c))
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, alert)
}

// Summary handles GET /monitoring/summary.
func (h *Handler) Summary(c echo.Context) error {
	out, err := h.service.Summary(c.Request().Context(), caller(c))
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, out)
}
