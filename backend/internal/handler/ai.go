package handler

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"
	applicationai "github.com/xmtrxi/edms/internal/ai"
	"github.com/xmtrxi/edms/internal/dto"
	"github.com/xmtrxi/edms/internal/middleware"
	"github.com/xmtrxi/edms/internal/service"
)

type AIHandler struct {
	auth   *service.AuthService
	ai     *service.AIService
	docs   *service.DocumentService
	labels *service.LabelService
}

func NewAIHandler(deps Deps) *AIHandler {
	search := service.NewSearchService(deps.Client(), deps.Storage, deps.Search, deps.Logger)
	return &AIHandler{
		auth:   service.NewAuthService(deps.Cfg, deps.Client(), deps.Logger),
		ai:     service.NewAIService(deps.Client(), deps.Cfg).WithSearch(search).WithStorage(deps.Storage),
		docs:   service.NewDocumentService(deps.Cfg, deps.Client(), deps.Storage, deps.Queue, deps.Search, deps.Logger),
		labels: service.NewLabelService(deps.Client(), deps.Storage, service.NewOrgAIProvider(deps.Client(), deps.Cfg), deps.Logger),
	}
}
func (h *AIHandler) RegisterRoutes(api *echo.Group) {
	g := api.Group("/ai", middleware.RequireAuth(h.auth))
	g.POST("/classify", h.run("classify"))
	g.POST("/ask", h.run("ask"))
	g.POST("/summarize", h.run("summarize"))
	g.POST("/extract", h.run("extract"))
	g.GET("/jobs/:id", h.job)
	g.POST("/answer", h.answer)
	g.POST("/documents/:id/label", h.label)
	g.GET("/status", h.status)
	g.GET("/documents/:id/summary", h.summary)
	g.POST("/documents/:id/summary", h.summarize)

	admin := api.Group("/org/ai", middleware.RequireAuth(h.auth), middleware.RequireOrgAdmin())
	admin.GET("", h.settings)
	admin.PUT("", h.saveSettings)
	admin.DELETE("", h.deleteSettings)
	admin.POST("/test", h.testSettings)
}
func (h *AIHandler) run(kind string) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var input service.AIInput
		if err := bind(c, &input); err != nil {
			return err
		}
		job, err := h.ai.Run(c.Request().Context(), actor(c), kind, input)
		if errors.Is(err, applicationai.ErrDisabled) {
			return respondError(c, http.StatusServiceUnavailable, err.Error())
		}
		if err != nil {
			return respondError(c, http.StatusBadRequest, err.Error())
		}
		return respondJSON(c, http.StatusOK, dto.OK(job))
	}
}
func (h *AIHandler) job(c *echo.Context) error {
	job, err := h.ai.Get(c.Request().Context(), actor(c), c.Param("id"))
	if err != nil {
		return respondError(c, 404, err.Error())
	}
	return respondJSON(c, 200, dto.OK(job))
}

// answer replies to a question from the documents the user can open, with
// citations to the passages used.
func (h *AIHandler) answer(c *echo.Context) error {
	var input service.AnswerInput
	if err := bind(c, &input); err != nil {
		return err
	}
	result, err := h.ai.Answer(c.Request().Context(), actor(c), input)
	switch {
	case errors.Is(err, applicationai.ErrDisabled):
		return respondError(c, http.StatusServiceUnavailable, "AI is not configured on this installation")
	case errors.Is(err, service.ErrForbidden):
		return respondError(c, http.StatusForbidden, "you cannot open that folder")
	case err != nil:
		return respondError(c, http.StatusBadRequest, err.Error())
	}
	return respondJSON(c, http.StatusOK, dto.OK(result))
}

// label re-runs sensitive-data detection (and AI labelling when configured)
// for one document the user can edit.
func (h *AIHandler) label(c *echo.Context) error {
	ctx := c.Request().Context()
	if _, err := h.docs.GetFor(ctx, actor(c), "edit", c.Param("id")); err != nil {
		return respondError(c, http.StatusForbidden, "you cannot edit this document")
	}
	if err := h.labels.Process(ctx, c.Param("id")); err != nil {
		return respondError(c, http.StatusBadRequest, err.Error())
	}
	doc, err := h.docs.Get(ctx, actor(c), c.Param("id"))
	if err != nil {
		return serverError(c, err, "labelled, but the document could not be reloaded")
	}
	return respondJSON(c, http.StatusOK, dto.OK(dto.NewDocumentResponse(doc)))
}

// status tells the client whether AI features work in the current organization.
func (h *AIHandler) status(c *echo.Context) error {
	return respondJSON(c, http.StatusOK, dto.OK(h.ai.Status(c.Request().Context(), middleware.CurrentOrgID(c))))
}

// summary returns the stored summary of a document's current version, or
// null when it has not been summarized.
func (h *AIHandler) summary(c *echo.Context) error {
	result, err := h.ai.DocumentSummary(c.Request().Context(), actor(c), c.Param("id"))
	if errors.Is(err, service.ErrDocumentNotFound) {
		return respondError(c, http.StatusNotFound, "document not found")
	}
	if err != nil {
		return serverError(c, err, "failed to load the summary")
	}
	return respondJSON(c, http.StatusOK, dto.OK(result))
}

// summarize generates a structured summary of a document the user can open.
func (h *AIHandler) summarize(c *echo.Context) error {
	result, err := h.ai.SummarizeDocument(c.Request().Context(), actor(c), c.Param("id"))
	switch {
	case errors.Is(err, applicationai.ErrDisabled):
		return respondError(c, http.StatusServiceUnavailable, "AI is not configured for this organization")
	case errors.Is(err, service.ErrDocumentNotFound):
		return respondError(c, http.StatusNotFound, "document not found")
	case errors.Is(err, service.ErrNoDocumentText):
		return respondError(c, http.StatusUnprocessableEntity, err.Error())
	case err != nil:
		return respondError(c, http.StatusBadGateway, err.Error())
	}
	return respondJSON(c, http.StatusOK, dto.OK(result))
}

// settings returns the organization's AI provider without its API key.
func (h *AIHandler) settings(c *echo.Context) error {
	view, err := h.ai.Settings().Get(c.Request().Context(), middleware.CurrentOrgID(c))
	if err != nil {
		return serverError(c, err, "failed to load AI settings")
	}
	return respondJSON(c, http.StatusOK, dto.OK(view))
}

// saveSettings stores the organization's AI provider.
func (h *AIHandler) saveSettings(c *echo.Context) error {
	var input service.AISettingsInput
	if err := bind(c, &input); err != nil {
		return err
	}
	view, err := h.ai.Settings().Save(c.Request().Context(), middleware.CurrentOrgID(c), actor(c), input)
	if err != nil {
		return respondError(c, http.StatusBadRequest, err.Error())
	}
	return respondJSON(c, http.StatusOK, dto.OK(view))
}

// deleteSettings returns the organization to the installation's AI provider.
func (h *AIHandler) deleteSettings(c *echo.Context) error {
	ctx := c.Request().Context()
	if err := h.ai.Settings().Delete(ctx, middleware.CurrentOrgID(c)); err != nil {
		return serverError(c, err, "failed to remove AI settings")
	}
	view, err := h.ai.Settings().Get(ctx, middleware.CurrentOrgID(c))
	if err != nil {
		return serverError(c, err, "failed to load AI settings")
	}
	return respondJSON(c, http.StatusOK, dto.OK(view))
}

// testSettings checks submitted settings by sending the model a tiny prompt.
func (h *AIHandler) testSettings(c *echo.Context) error {
	var input service.AISettingsInput
	if err := bind(c, &input); err != nil {
		return err
	}
	reply, err := h.ai.Settings().Test(c.Request().Context(), middleware.CurrentOrgID(c), input)
	if err != nil {
		return respondJSON(c, http.StatusOK, dto.OK(map[string]any{"ok": false, "error": err.Error()}))
	}
	return respondJSON(c, http.StatusOK, dto.OK(map[string]any{"ok": true, "reply": reply}))
}
