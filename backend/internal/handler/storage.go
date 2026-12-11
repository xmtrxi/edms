package handler

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/labstack/echo/v5"

	"github.com/xmtrxi/edms/internal/middleware"
	"github.com/xmtrxi/edms/internal/service"
)

type StorageHandler struct {
	auth    *service.AuthService
	engines *service.StorageEngineService
	docs    *service.DocumentService
	appURL  string
}

// NewStorageHandler serves an organization's storage engines.
func NewStorageHandler(deps Deps) *StorageHandler {
	return &StorageHandler{
		auth:    service.NewAuthService(deps.Cfg, deps.Client(), deps.Logger),
		engines: service.NewStorageEngineService(deps.Client(), deps.Cfg),
		docs:    service.NewDocumentService(deps.Cfg, deps.Client(), deps.Storage, deps.Queue, deps.Search, deps.Logger),
		appURL:  deps.Cfg.StorageEngines.AppURL,
	}
}

func (h *StorageHandler) RegisterRoutes(api *echo.Group) {
	api.GET("/storage/google/callback", h.googleCallback)

	g := api.Group("", middleware.RequireAuth(h.auth))
	g.GET("/storage/engines", h.choices)

	admin := g.Group("/org/storage", middleware.RequireOrgAdmin())
	admin.GET("", h.list)
	admin.POST("", h.create)
	admin.PATCH("/:id", h.update)
	admin.DELETE("/:id", h.remove)
	admin.POST("/:id/test", h.test)
	admin.POST("/:id/sync", h.sync)
	admin.PUT("/:id/auto-sync", h.autoSync)
	admin.POST("/default", h.setDefault)
	admin.POST("/google/authorize", h.googleAuthorize)
}

func (h *StorageHandler) engineError(c *echo.Context, err error) error {
	switch {
	case errors.Is(err, service.ErrStorageEngineNotFound):
		return respondError(c, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrStorageEngineInUse), errors.Is(err, service.ErrSyncRunning):
		return respondError(c, http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrGoogleNotConfigured), errors.Is(err, service.ErrLocalStorageDisabled):
		return respondError(c, http.StatusServiceUnavailable, err.Error())
	}
	return respondError(c, http.StatusBadRequest, err.Error())
}

// choices lists the engines any member may pick when creating a folder.
func (h *StorageHandler) choices(c *echo.Context) error {
	views, err := h.engines.List(c.Request().Context(), middleware.CurrentOrgID(c))
	if err != nil {
		return serverError(c, err, "failed to list storage")
	}
	type choice struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Kind      string `json:"kind"`
		IsDefault bool   `json:"is_default"`
		Status    string `json:"status"`
	}
	items := make([]choice, 0, len(views))
	for _, v := range views {
		items = append(items, choice{ID: v.ID, Name: v.Name, Kind: v.Kind, IsDefault: v.IsDefault, Status: v.Status})
	}
	return respondJSON(c, http.StatusOK, map[string]any{"data": items})
}

func (h *StorageHandler) list(c *echo.Context) error {
	views, err := h.engines.List(c.Request().Context(), middleware.CurrentOrgID(c))
	if err != nil {
		return serverError(c, err, "failed to list storage")
	}
	return respondJSON(c, http.StatusOK, map[string]any{"data": map[string]any{
		"engines": views, "kinds": h.engines.Kinds(),
	}})
}

func (h *StorageHandler) create(c *echo.Context) error {
	var in service.StorageEngineInput
	if err := bind(c, &in); err != nil {
		return err
	}
	view, err := h.engines.Create(c.Request().Context(), middleware.CurrentOrgID(c), string(middleware.CurrentUser(c).ID), in)
	if err != nil {
		return h.engineError(c, err)
	}
	return respondJSON(c, http.StatusCreated, map[string]any{"data": view})
}

func (h *StorageHandler) update(c *echo.Context) error {
	var in service.StorageEngineInput
	if err := bind(c, &in); err != nil {
		return err
	}
	view, err := h.engines.Update(c.Request().Context(), middleware.CurrentOrgID(c), string(middleware.CurrentUser(c).ID), c.Param("id"), in)
	if err != nil {
		return h.engineError(c, err)
	}
	return respondJSON(c, http.StatusOK, map[string]any{"data": view})
}

func (h *StorageHandler) remove(c *echo.Context) error {
	if err := h.engines.Delete(c.Request().Context(), middleware.CurrentOrgID(c), c.Param("id")); err != nil {
		return h.engineError(c, err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *StorageHandler) test(c *echo.Context) error {
	view, err := h.engines.Test(c.Request().Context(), middleware.CurrentOrgID(c), c.Param("id"))
	if err != nil {
		return h.engineError(c, err)
	}
	return respondJSON(c, http.StatusOK, map[string]any{"data": view})
}

func (h *StorageHandler) setDefault(c *echo.Context) error {
	var in struct {
		ID string `json:"id"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := h.engines.SetDefault(c.Request().Context(), middleware.CurrentOrgID(c), in.ID); err != nil {
		return h.engineError(c, err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *StorageHandler) googleAuthorize(c *echo.Context) error {
	var in struct {
		Name     string `json:"name"`
		EngineID string `json:"engine_id"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	link, err := h.engines.GoogleAuthURL(middleware.CurrentOrgID(c), string(middleware.CurrentUser(c).ID), in.Name, in.EngineID)
	if err != nil {
		return h.engineError(c, err)
	}
	return respondJSON(c, http.StatusOK, map[string]any{"data": map[string]string{"url": link}})
}

// googleCallback is where Google returns the browser; it always redirects
// back to the storage settings page with the outcome.
func (h *StorageHandler) googleCallback(c *echo.Context) error {
	target := h.appURL + "/admin/storage"
	if reason := c.QueryParam("error"); reason != "" {
		message := "Google sign-in was cancelled"
		if reason != "access_denied" {
			message = "Google sign-in failed: " + reason
		}
		return c.Redirect(http.StatusFound, target+"?error="+url.QueryEscape(message))
	}
	if _, err := h.engines.GoogleCallback(c.Request().Context(), c.QueryParam("code"), c.QueryParam("state")); err != nil {
		return c.Redirect(http.StatusFound, target+"?error="+url.QueryEscape(err.Error()))
	}
	return c.Redirect(http.StatusFound, target+"?connected=gdrive")
}

// sync pulls the files already in an engine into the app; dry_run only counts.
func (h *StorageHandler) sync(c *echo.Context) error {
	dryRun := c.QueryParam("dry_run") == "true"
	result, err := h.engines.SyncEngine(c.Request().Context(), h.docs, middleware.CurrentOrgID(c), string(middleware.CurrentUser(c).ID), c.Param("id"), dryRun)
	if err != nil {
		return h.engineError(c, err)
	}
	return respondJSON(c, http.StatusOK, map[string]any{"data": result})
}

func (h *StorageHandler) autoSync(c *echo.Context) error {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := h.engines.SetAutoSync(c.Request().Context(), middleware.CurrentOrgID(c), c.Param("id"), in.Enabled); err != nil {
		return h.engineError(c, err)
	}
	return c.NoContent(http.StatusNoContent)
}
