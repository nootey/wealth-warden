package utils

import (
	"errors"
	"net/url"
	"strconv"
	"wealth-warden/internal/apperr"

	"github.com/gin-gonic/gin"
)

type APIResponse struct {
	Title   string `json:"title"`
	Message string `json:"message"`
	Code    int    `json:"code"`
}

type Error struct {
	StatusCode int
	Message    string
}

func (e *Error) Error() string {
	return e.Message
}

func SuccessMessage(c *gin.Context, message, title string, code int) {
	response := APIResponse{
		Title:   title,
		Message: message,
		Code:    code,
	}
	c.JSON(code, response)
}

func ParseID(c *gin.Context, param string) (int64, error) {
	id, err := strconv.ParseInt(c.Param(param), 10, 64)
	if err != nil {
		return 0, apperr.Wrap(apperr.Invalid, "id must be a valid integer", err)
	}
	return id, nil
}

// ValidateServiceURL accepts private addresses, because a provider normally runs next to the server.
func ValidateServiceURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("the URL must start with http:// or https://")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("the URL cannot contain a user, a query or a fragment")
	}
	return nil
}
