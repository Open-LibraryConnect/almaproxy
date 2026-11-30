package server

import (
	"context"
	"net/http"
	"strings"

	"emperror.dev/errors"
	"github.com/Open-LibraryConnect/go-libraryclient/pkg/libraryclient"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/je4/utils/v2/pkg/zLogger"
)

// Config defines the configuration for the Alma SOAP TagService server.
type Config struct {
	Addr        string
	ExtAddr     string
	ClientName  string
	Channels    []string
	DefaultISIL string
	DefaultAFI  string
	TagStore    *TagStore
	RFIDClient  libraryclient.Client
	Logger      zLogger.ZLogger
}

// Server provides the HTTP/SOAP TagService endpoints for Ex Libris Alma.
type Server struct {
	cfg        Config
	store      *TagStore
	rfidClient libraryclient.Client
	logger     zLogger.ZLogger
	router     *gin.Engine
	srv        *http.Server
}

// NewServer initializes a new Alma SOAP Server instance.
func NewServer(cfg Config) (*Server, error) {
	if cfg.Logger == nil {
		gin.SetMode(gin.ReleaseMode)
	}

	store := cfg.TagStore
	if store == nil {
		store = NewTagStore(100)
	}

	s := &Server{
		cfg:        cfg,
		store:      store,
		rfidClient: cfg.RFIDClient,
		logger:     cfg.Logger,
		router:     gin.Default(),
	}

	s.setupRoutes()
	return s, nil
}

// SetRFIDClient sets or updates the RFID client for executing write RPC operations.
func (s *Server) SetRFIDClient(cli libraryclient.Client) {
	s.rfidClient = cli
}

// Router returns the underlying Gin engine (useful for testing).
func (s *Server) Router() *gin.Engine {
	return s.router
}

// TagStore returns the underlying TagStore.
func (s *Server) TagStore() *TagStore {
	return s.store
}

func (s *Server) setupRoutes() {
	s.router.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Content-Length", "Accept", "Accept-Encoding", "X-CSRF-Token", "Authorization", "Cache-Control", "X-Requested-With", "SOAPAction"},
		AllowCredentials: true,
	}))

	// Global Alma RFID SOAP Service routes (/TagService)
	tagServiceGroup := s.router.Group("/TagService")
	{
		tagServiceGroup.POST("", s.handleSOAPTagService)
		tagServiceGroup.POST("/", s.handleSOAPTagService)
		tagServiceGroup.GET("", s.handleSOAPWSDL)
		tagServiceGroup.GET("/", s.handleSOAPWSDL)
		tagServiceGroup.OPTIONS("", func(c *gin.Context) { c.Status(http.StatusOK) })
		tagServiceGroup.OPTIONS("/", func(c *gin.Context) { c.Status(http.StatusOK) })
	}

	// Channel-specific Alma RFID SOAP Service routes (/:channel/TagService)
	channelGroup := s.router.Group("/:channel")
	{
		channelGroup.Use(func(c *gin.Context) {
			ch := c.Param("channel")
			if ch != "" && !s.isValidChannel(ch) {
				c.AbortWithStatus(http.StatusNotFound)
				return
			}
			c.Next()
		})

		channelTagGroup := channelGroup.Group("/TagService")
		{
			channelTagGroup.POST("", s.handleSOAPTagService)
			channelTagGroup.POST("/", s.handleSOAPTagService)
			channelTagGroup.GET("", s.handleSOAPWSDL)
			channelTagGroup.GET("/", s.handleSOAPWSDL)
			channelTagGroup.OPTIONS("", func(c *gin.Context) { c.Status(http.StatusOK) })
			channelTagGroup.OPTIONS("/", func(c *gin.Context) { c.Status(http.StatusOK) })
		}
	}
}

func (s *Server) isValidChannel(ch string) bool {
	if len(s.cfg.Channels) == 0 {
		return true
	}
	for _, c := range s.cfg.Channels {
		if strings.EqualFold(c, ch) || strings.EqualFold(c, "all") || ch == "all" {
			return true
		}
	}
	return false
}

// Start begins listening on the configured HTTP address.
func (s *Server) Start() error {
	addr := s.cfg.Addr
	if addr == "" {
		addr = ":5000"
	}
	s.srv = &http.Server{
		Addr:    addr,
		Handler: s.router,
	}

	if s.logger != nil {
		s.logger.Info().
			Str("addr", addr).
			Str("extAddr", s.cfg.ExtAddr).
			Msg("Starting Alma TagService SOAP server")
	}

	if err := s.srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return errors.Wrapf(err, "cannot listen on %s", addr)
	}
	return nil
}

// Shutdown gracefully stops the HTTP server.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.srv != nil {
		return s.srv.Shutdown(ctx)
	}
	return nil
}
