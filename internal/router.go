package app

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	scalar "github.com/MarceloPetrucio/go-scalar-api-reference"
	"github.com/gin-gonic/gin"
	"gopkg.in/yaml.v3"

	"github.com/AppeiYA/subora-backend/docs"
	identityhttp "github.com/AppeiYA/subora-backend/internal/identity/adapters/in/http"
	subscriptionhttp "github.com/AppeiYA/subora-backend/internal/subscription/adapters/in/http"
)

// NewRouter registers the route table and the API docs.
func NewRouter(
	router *gin.RouterGroup,
	identityHandler *identityhttp.Handler,
	subscriptionHandler *subscriptionhttp.Handler,
	authMiddleware *identityhttp.AuthMiddleware,
) error {
	scalarHTML, err := renderScalarReference()
	if err != nil {
		return err
	}

	v1 := router.Group("/v1")

	v1.GET("/docs", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(scalarHTML))
	})

	v1.GET("/openapi.yaml", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/yaml; charset=utf-8", docs.OpenAPISpecYAML)
	})

	identityHandler.Register(v1)
	subscriptionHandler.Register(v1, authMiddleware.Handle())

	return nil
}

const maxRequestBodyBytes = 1 << 20

// requestBodyLimit caps every JSON request body at 1 MiB.
func requestBodyLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBodyBytes)
		c.Next()
	}
}

// corsMiddleware allows the configured frontend origin to call the API from a
// browser and answers preflight requests.
func corsMiddleware(frontendOrigin string) gin.HandlerFunc {
	allowedOrigin := strings.TrimRight(strings.TrimSpace(frontendOrigin), "/")

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			if allowedOrigin == "*" || strings.TrimRight(origin, "/") == allowedOrigin {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
				c.Header("Access-Control-Allow-Credentials", "true")
				c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
				c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			}
		}

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

// renderScalarReference renders the Scalar API reference page from the
// embedded OpenAPI 3 specification.
func renderScalarReference() (string, error) {
	var spec map[string]any
	if err := yaml.Unmarshal(docs.OpenAPISpecYAML, &spec); err != nil {
		return "", fmt.Errorf("parse embedded OpenAPI spec: %w", err)
	}

	html, err := scalar.ApiReferenceHTML(&scalar.Options{
		SpecContent: spec,
		CustomOptions: scalar.CustomOptions{
			PageTitle: "Subora API",
		},
	})
	if err != nil {
		return "", fmt.Errorf("render Scalar API reference: %w", err)
	}

	return html, nil
}

func apiBasePath(apiBaseURL string) string {
	base := strings.TrimSpace(apiBaseURL)
	if parsed, err := url.Parse(base); err == nil && parsed.Scheme != "" {
		base = parsed.Path
	}
	if base == "" {
		base = "/api/v1"
	}
	return strings.TrimRight(base, "/")
}
