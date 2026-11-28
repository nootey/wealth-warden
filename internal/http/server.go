package http

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"wealth-warden/internal/bootstrap"
	appConfig "wealth-warden/internal/config"
	"wealth-warden/internal/middleware"

	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/timeout"
	ginzap "github.com/gin-contrib/zap"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.uber.org/zap"
)

const healthPath = "/health"

type HttpServer struct {
	Router *gin.Engine
	server *http.Server
	logger *zap.Logger
}

func NewServer(container *bootstrap.ServiceContainer, logger *zap.Logger, healthHandler http.Handler) *HttpServer {
	router := NewRouter(container, logger, healthHandler)

	addr := net.JoinHostPort(container.Config.Server.Host, container.Config.Server.Port)

	return &HttpServer{
		Router: router,
		logger: logger,
		server: &http.Server{
			Addr:              addr,
			Handler:           router,
			ReadHeaderTimeout: 10 * time.Second,
		},
	}
}

func (s *HttpServer) Name() string { return "http" }

func (s *HttpServer) Start(ctx context.Context) error {
	s.logger.Info("Starting the server")
	s.server.Handler = s.Router.Handler()

	errCh := make(chan error, 1)
	go func() {
		if err := s.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		return nil
	}
}

func (s *HttpServer) Shutdown() error {
	s.logger.Info("Shutting down the server")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := s.server.Shutdown(ctx); err != nil {
		return err
	}

	<-ctx.Done()
	return nil
}

func NewRouter(container *bootstrap.ServiceContainer, logger *zap.Logger, healthHandler http.Handler) *gin.Engine {
	var r *gin.Engine
	if container.Config.Release {
		gin.SetMode(gin.ReleaseMode)
		r = gin.New()
	} else {
		// Skip the per-route dump; too many routes.
		gin.DebugPrintRouteFunc = func(httpMethod, absolutePath, handlerName string, nuHandlers int) {}
		r = gin.Default()
	}

	// Observability
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))
	// The Docker healthcheck calls /health every 10s; a trace per call only fills Tempo.
	r.Use(otelgin.Middleware("wealth-warden", otelgin.WithFilter(func(req *http.Request) bool {
		return req.URL.Path != healthPath
	})))
	r.Use(middleware.PropagateRequestID())

	// Logging & recovery
	wm := middleware.NewWebClientMiddleware(container.Config, logger, container.SessionStore)

	r.Use(ginzap.RecoveryWithZap(logger, true))

	// Timeout
	reqTimeout := timeout.New(
		timeout.WithTimeout(time.Duration(container.Config.Server.ReqTimeout)*time.Second),
		timeout.WithResponse(timeoutResponse),
	)
	r.Use(func(c *gin.Context) {
		// The websocket hijacks the writer and lives for hours; a request timeout would
		// fire a 408 into the open connection.
		if c.FullPath() == wsRoutePath {
			c.Next()
			return
		}
		reqTimeout(c)
	})

	// Must run after the timeout middleware: gin timeout buffers
	// c.Writer and only restores it on panic, not on normal completion, so
	// writing here before timeout would silently drop the response body.
	r.Use(middleware.ErrorHandler(logger))

	r.GET(healthPath, gin.WrapH(healthHandler))

	// CORS
	if container.Config.Release {
		// Skip CORS in dev mode
		c := defineCORS(container.Config)
		r.Use(cors.New(c))
	}

	routeInitializer := NewRouteInitializerHTTP(r, container)
	routeInitializer.InitEndpoints(wm)

	return r
}

func defineCORS(cfg *appConfig.Config) cors.Config {
	origins := cfg.CORS.AllowedOrigins

	allowList := make(map[string]struct{}, len(origins))
	for _, o := range origins {
		allowList[strings.TrimSpace(o)] = struct{}{}
	}

	// Optional wildcard support (e.g., *.example.com)
	var wildcardSuffixes []string
	for _, sfx := range cfg.CORS.WildcardSuffixes {
		wildcardSuffixes = append(wildcardSuffixes, strings.ToLower(sfx))
	}
	return cors.Config{
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "Accept", "X-Requested-With", "wealth-warden-client"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		AllowOriginFunc: func(origin string) bool {
			// Compare exact allow-list (scheme + host + optional port)
			if _, ok := allowList[origin]; ok {
				return true
			}
			// Optional wildcard suffix check
			u, err := url.Parse(origin)
			if err != nil {
				return false
			}
			host := strings.ToLower(u.Hostname())
			for _, sfx := range wildcardSuffixes {
				if strings.HasSuffix(host, sfx) {
					// Optionally enforce scheme:
					if len(cfg.CORS.AllowedSchemes) > 0 {
						if u.Scheme == "" {
							return false
						}
						ok := false
						for _, sch := range cfg.CORS.AllowedSchemes {
							if u.Scheme == sch {
								ok = true
								break
							}
						}
						return ok
					}
					return true
				}
			}
			return false
		},
	}
}

func timeoutResponse(c *gin.Context) {
	c.JSON(http.StatusRequestTimeout, gin.H{
		"error":   "request_timeout",
		"message": "The request took too long to process",
	})
}
