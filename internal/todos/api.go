package todos

import (
	"errors"
	"net/http"

	"github.com/divilla/go-echo-template/internal/models"
	"github.com/labstack/echo/v5"
)

// API exposes HTTP endpoints for todos.
type API struct {
	e *echo.Echo
	g *echo.Group
	s *Service
}

// NewAPI registers todo RPC routes on the Echo instance.
func NewAPI(e *echo.Echo, s *Service) *API {
	a := &API{
		e: e,
		g: e.Group("/api").Group("/v1").Group("/todos"),
		s: s,
	}

	a.g.POST("/list", a.listTodos)
	a.g.POST("/get", a.getTodo)
	a.g.POST("/create", a.createTodo)
	a.g.POST("/update", a.updateTodo)
	a.g.POST("/delete", a.deleteTodo)

	return a
}

// listTodos godoc
//
// @Summary     List todos
// @Description Returns all todos.
// @Tags        todos
// @Produce     json
// @Success     200 {array}  models.Todo
// @Failure     500 {object} models.ErrorResponse
// @Router      /todos/list [post]
func (a *API) listTodos(c *echo.Context) error {
	res, err := a.s.ListTodos(c.Request().Context())
	if err != nil {
		return todoError(err)
	}

	return c.JSON(http.StatusOK, res)
}

// getTodo godoc
//
// @Summary     Get todo
// @Description Returns a single todo by ID.
// @Tags        todos
// @Accept      json
// @Produce     json
// @Param       request body     models.TodoIDRequest true "Todo ID"
// @Success     200     {object} models.Todo
// @Failure     400     {object} models.ErrorResponse
// @Failure     404     {object} models.ErrorResponse
// @Failure     500     {object} models.ErrorResponse
// @Router      /todos/get [post]
func (a *API) getTodo(c *echo.Context) error {
	var req models.TodoIDRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid todo get payload")
	}

	res, err := a.s.GetTodo(c.Request().Context(), req)
	if err != nil {
		return todoError(err)
	}

	return c.JSON(http.StatusOK, res)
}

// createTodo godoc
//
// @Summary     Create todo
// @Description Creates a new todo.
// @Tags        todos
// @Accept      json
// @Produce     json
// @Param       request body     models.TodoCreateRequest true "Todo payload"
// @Success     201     {object} models.Todo
// @Failure     400     {object} models.ErrorResponse
// @Failure     500     {object} models.ErrorResponse
// @Router      /todos/create [post]
func (a *API) createTodo(c *echo.Context) error {
	var req models.TodoCreateRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid todo create payload")
	}

	res, err := a.s.CreateTodo(c.Request().Context(), req)
	if err != nil {
		return todoError(err)
	}

	return c.JSON(http.StatusCreated, res)
}

// updateTodo godoc
//
// @Summary     Update todo
// @Description Updates an existing todo.
// @Tags        todos
// @Accept      json
// @Produce     json
// @Param       request body     models.TodoUpdateRequest true "Todo update payload"
// @Success     200     {object} models.Todo
// @Failure     400     {object} models.ErrorResponse
// @Failure     404     {object} models.ErrorResponse
// @Failure     500     {object} models.ErrorResponse
// @Router      /todos/update [post]
func (a *API) updateTodo(c *echo.Context) error {
	var req models.TodoUpdateRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid todo update payload")
	}

	res, err := a.s.UpdateTodo(c.Request().Context(), req)
	if err != nil {
		return todoError(err)
	}

	return c.JSON(http.StatusOK, res)
}

// deleteTodo godoc
//
// @Summary     Delete todo
// @Description Deletes a todo by ID.
// @Tags        todos
// @Accept      json
// @Produce     json
// @Param       request body models.TodoIDRequest true "Todo ID"
// @Success     204
// @Failure     400 {object} models.ErrorResponse
// @Failure     404 {object} models.ErrorResponse
// @Failure     500 {object} models.ErrorResponse
// @Router      /todos/delete [post]
func (a *API) deleteTodo(c *echo.Context) error {
	var req models.TodoIDRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid todo delete payload")
	}

	if err := a.s.DeleteTodo(c.Request().Context(), req); err != nil {
		return todoError(err)
	}

	return c.NoContent(http.StatusNoContent)
}

func todoError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidInput):
		return echo.NewHTTPError(http.StatusBadRequest, "invalid todo payload")
	case errors.Is(err, ErrNotFound):
		return echo.NewHTTPError(http.StatusNotFound, "todo not found")
	default:
		return err
	}
}
