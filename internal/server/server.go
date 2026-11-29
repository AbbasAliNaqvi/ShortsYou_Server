package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
	"golang.org/x/oauth2"

	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/config"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/database"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/llm"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/queue"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/repository"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/storage"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/telegram"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/workspace"
)

type Server struct {
	presence       *workspace.Presence
	http           *http.Server
	log            zerolog.Logger
	cfg            *config.Config
	mongo          *database.MongoDB
	redis          *database.RedisClient
	oauthCfg       *oauth2.Config
	userRepo       *repository.UserRepository
	videoRepo      *repository.VideoRepository
	clipRepo       *repository.ClipRepository
	fmRepo         *repository.FeatureMatrixRepository
	dnaRepo        *repository.CreatorDNARepository
	personaRepo    *repository.PersonaRepository
	trendRepo      *repository.TrendForecastRepository
	abRepo         *repository.ABExperimentRepository
	queueClient    *queue.Client
	llmRotator     *llm.Rotator
	supabase       *storage.SupabaseClient
	jobRepo        *repository.JobRepository
	transcriptRepo *repository.TranscriptRepository
	telegramLinks  *repository.TelegramLinkRepository
	telegramClient *telegram.Client
}

func New(
	cfg *config.Config,
	log zerolog.Logger,
	mongo *database.MongoDB,
	redis *database.RedisClient,
	oauthCfg *oauth2.Config,
	userRepo *repository.UserRepository,
	videoRepo *repository.VideoRepository,
	clipRepo *repository.ClipRepository,
	fmRepo *repository.FeatureMatrixRepository,
	dnaRepo *repository.CreatorDNARepository,
	personaRepo *repository.PersonaRepository,
	trendRepo *repository.TrendForecastRepository,
	abRepo *repository.ABExperimentRepository,
	queueClient *queue.Client,
	llmRotator *llm.Rotator,
	supabase *storage.SupabaseClient,
	jobRepo *repository.JobRepository,
	transcriptRepo *repository.TranscriptRepository,
	telegramLinks *repository.TelegramLinkRepository,
	telegramClient *telegram.Client,
) *Server {

	if cfg.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}

	router := gin.New()

	s := &Server{
		cfg:            cfg,
		log:            log,
		mongo:          mongo,
		redis:          redis,
		oauthCfg:       oauthCfg,
		userRepo:       userRepo,
		videoRepo:      videoRepo,
		clipRepo:       clipRepo,
		fmRepo:         fmRepo,
		dnaRepo:        dnaRepo,
		personaRepo:    personaRepo,
		trendRepo:      trendRepo,
		abRepo:         abRepo,
		queueClient:    queueClient,
		llmRotator:     llmRotator,
		supabase:       supabase,
		jobRepo:        jobRepo,
		transcriptRepo: transcriptRepo,
		telegramLinks:  telegramLinks,
		telegramClient: telegramClient,
	}

	s.registerRoutes(router)

	s.http = &http.Server{
		Addr:              fmt.Sprintf(":%s", cfg.Port),
		Handler:           router,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
	}

	return s
}

func (s *Server) Start() error {
	s.log.Info().
		Str("addr", s.http.Addr).
		Msg("HTTP server listening")

	return s.http.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	if s.presence != nil {
		s.presence.Close()
	}
	s.log.Info().Msg("HTTP server shutting down")
	return s.http.Shutdown(ctx)
}
