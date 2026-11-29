package server

import (
	"context"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/workspace"
	"github.com/gin-gonic/gin"
	"time"

	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/aitools"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/handler"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/middleware"
)

func (s *Server) registerRoutes(r *gin.Engine) {
	r.Use(middleware.Recovery(s.log))
	r.Use(middleware.RequestLogger(s.log))
	r.Use(middleware.CORS(s.cfg.AllowedOrigins))
	r.Use(middleware.RateLimit(100))

	// Public API reference. Scalar loads the same-origin OpenAPI document, so it
	// works behind a reverse proxy without a separate documentation service.
	r.GET("/openapi.json", gin.WrapF(openAPISpecHandler))
	r.GET("/docs", gin.WrapF(scalarDocsHandler))

	healthHandler := handler.NewHealth(
		s.mongo,
		s.redis,
	)

	r.GET("/health", healthHandler.Check)
	r.GET("/version", handler.Version)
	if s.cfg.Env != "production" {
		r.GET("/debug/config", func(c *gin.Context) {
			handler.Debug(c, s.cfg)
		})
	}

	authHandler := handler.NewAuthHandler(
		s.cfg,
		s.oauthCfg,
		s.userRepo,
	)
	telegramHandler := handler.NewTelegramHandler(
		s.cfg,
		s.userRepo,
		s.telegramLinks,
		s.clipRepo,
		s.videoRepo,
	)

	r.GET(
		"/api/v1/auth/google",
		authHandler.GoogleLogin,
	)

	r.GET(
		"/api/v1/auth/google/callback",
		authHandler.GoogleCallback,
	)

	channelHandler := handler.NewChannelHandler(s.cfg, s.userRepo)
	aiTools := aitools.NewEngine(s.llmRotator, s.log)
	clipHandler := handler.NewClipHandler(
		s.clipRepo,
		s.videoRepo,
		s.transcriptRepo,
		s.queueClient,
		s.supabase,
		aiTools,
	)
	// One handler instance serves both the signed-in web routes and the scoped
	// Telegram adapter. The adapter only establishes the authenticated user;
	// it then calls the exact same AutoCreateIngest business workflow.
	videoHandler := handler.NewVideoHandler(
		s.videoRepo,
		s.clipRepo,
		s.userRepo,
		s.queueClient,
		s.oauthCfg,
		s.jobRepo,
		s.cfg,
		s.telegramClient,
		clipHandler,
		s.log,
	)

	r.GET(
		"/api/v1/channels/search",
		channelHandler.SearchChannel,
	)

	r.GET(
		"/api/v1/channels/:channelId/videos",
		channelHandler.GetChannelVideos,
	)
	internalHandler := handler.NewInternalHandler(
		s.clipRepo,
		s.videoRepo,
		s.fmRepo,
		s.dnaRepo,
		s.personaRepo,
		s.trendRepo,
		s.transcriptRepo,
		s.jobRepo,
		s.userRepo,
		s.llmRotator,
		s.queueClient,
		s.cfg,
		s.log,
		s.telegramClient,
	)
	internal := r.Group("/api/internal")

	internal.Use(
		middleware.InternalKeyAuth(
			s.cfg.InternalAPIKey,
		),
	)

	{
		internal.POST(
			"/short/done",
			internalHandler.ShortDone,
		)

		internal.POST(
			"/cpep/done",
			internalHandler.CPEPDone,
		)

		internal.POST(
			"/dna/done",
			internalHandler.DNADone,
		)

		internal.POST(
			"/personas/done",
			internalHandler.PersonasDone,
		)

		internal.POST(
			"/forecast/done",
			internalHandler.ForecastDone,
		)

		internal.POST(
			"/transcription/done",
			internalHandler.TranscriptionDone,
		)

		internal.POST(
			"/analysis/done",
			internalHandler.AnalysisDone,
		)
	}

	// Telegram is a separate service boundary. Its bot uses this scoped key for
	// linking and actions rather than the general internal-callback key.
	telegramInternal := r.Group("/api/internal/telegram")
	telegramInternal.Use(middleware.InternalKeyAuth(s.cfg.TelegramServiceKey))
	telegramInternal.POST("/link", telegramHandler.Link)
	telegramInternal.POST("/action", telegramHandler.Action)
	telegramInternal.GET("/status/:telegramId", telegramHandler.BotStatus)
	telegramInternal.GET("/latest/:telegramId", telegramHandler.Latest)
	telegramInternal.POST("/generate", videoHandler.TelegramGenerate)

	protected := r.Group("/api/v1")

	protected.Use(
		middleware.JWTAuth(s.cfg.JWTSecret),
	)
	teamStore := &workspace.Store{Col: s.mongo.Collection("team_members")}
	indexCtx, indexCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := teamStore.EnsureIndexes(indexCtx); err != nil {
		s.log.Error().Err(err).Msg("team indexes unavailable")
	}
	indexCancel()
	teamHandler := &handler.TeamHandler{Store: teamStore, Users: s.userRepo}
	protected.GET("/workspaces", teamHandler.Dashboards)
	protected.GET("/auth/me", authHandler.Me)
	s.presence = workspace.NewPresence(teamStore, s.userRepo, s.redis.Client, s.cfg.JWTSecret, s.cfg.AllowedOrigins)
	r.GET("/api/v1/presence", s.presence.Serve)
	protected.Use(teamStore.Middleware(), s.presence.Changed())
	protected.GET("/team/members", teamHandler.Members)
	protected.POST("/team/members", teamHandler.Grant)
	protected.DELETE("/team/members/:memberId", teamHandler.Revoke)
	protected.GET("/integrations/telegram", telegramHandler.Status)
	protected.POST("/integrations/telegram/connect", telegramHandler.Connect)
	protected.DELETE("/integrations/telegram", telegramHandler.Disconnect)
	editHandler := handler.NewEditHandler(s.cfg.EditServiceURL)

	{
		protected.GET(
			"/edit/health",
			editHandler.Health,
		)

		protected.PUT(
			"/channels/:channelId/studio",
			channelHandler.AddToStudio,
		)

		protected.POST(
			"/videos/sync",
			videoHandler.SyncChannel,
		)

		protected.POST(
			"/videos/ingest",
			videoHandler.IngestURL,
		)

		protected.GET(
			"/videos",
			videoHandler.ListVideos,
		)
		protected.GET("/videos/search", videoHandler.SearchYouTubeVideos)

		protected.DELETE("/videos/:id", videoHandler.DeleteVideo)

		protected.GET(
			"/videos/:id/transcript",
			internalHandler.GetTranscript,
		)

		protected.POST(
			"/videos/:id/generate",
			videoHandler.GenerateVideo,
		)

		protected.POST(
			"/videos/:id/auto-create",
			videoHandler.AutoCreate,
		)

		protected.POST(
			"/videos/auto-create",
			videoHandler.AutoCreateIngest,
		)

		protected.POST(
			"/channels/:channelId/videos/:youtubeVideoId/process",
			videoHandler.ProcessPublicVideo,
		)

		protected.GET(
			"/jobs/:jobId",
			videoHandler.GetJobStatus,
		)

		protected.GET(
			"/jobs",
			videoHandler.ListJobs,
		)

		swipeHandler := handler.NewSwipeHandler(
			s.clipRepo,
			s.videoRepo,
			s.transcriptRepo,
			s.queueClient,
			s.supabase,
			aiTools,
		)
		protected.GET("/swipe/deck", swipeHandler.GetDeck)
		protected.POST("/swipe/action", swipeHandler.HandleAction)
		protected.POST("/swipe/undo", swipeHandler.HandleUndo)
		protected.GET("/swipe/stats", swipeHandler.GetStats)
		protected.GET("/clips/daily-reels", clipHandler.GetDailyReels)
		protected.POST("/editor/auto-compose", clipHandler.AutoCompose)
		protected.POST("/editor/generate-hooks", clipHandler.GenerateHooks)
		protected.POST("/videos/:id/clips/manual", clipHandler.CreateManual)

		protected.POST(
			"/clips/:id/export",
			clipHandler.ExportClip,
		)

		protected.GET(
			"/clips/:id/download",
			clipHandler.GetDownloadURL,
		)

		protected.POST(
			"/clips/:id/published",
			clipHandler.MarkPublished,
		)

		protected.GET(
			"/clips/pending",
			clipHandler.ListPendingClips,
		)

		protected.GET(
			"/clips/approved",
			clipHandler.ListApprovedClips,
		)

		protected.PATCH(
			"/clips/:id/approve",
			clipHandler.ApproveClip,
		)

		protected.PATCH(
			"/clips/:id/reject",
			clipHandler.RejectClip,
		)

		protected.GET(
			"/clips",
			clipHandler.ListClips,
		)

		protected.GET(
			"/clips/:id",
			clipHandler.GetClip,
		)

		protected.PATCH(
			"/clips/:id",
			clipHandler.UpdateClip,
		)

		protected.DELETE("/clips/:id", clipHandler.DeleteClip)

		analyticsHandler := handler.NewAnalyticsHandler(
			s.dnaRepo,
			s.personaRepo,
			s.trendRepo,
			s.fmRepo,
			s.clipRepo,
			s.abRepo,
			s.cfg,
		)

		protected.POST("/analytics/dna/generate", analyticsHandler.GenerateDNA)
		protected.POST("/analytics/dna/generate/sync", func(c *gin.Context) {
			c.Request.URL.RawQuery = "sync=true"
			analyticsHandler.GenerateDNA(c)
		})

		protected.GET(
			"/analytics/dna",
			analyticsHandler.GetDNA,
		)

		protected.GET(
			"/analytics/knowledge-graph",
			analyticsHandler.GetKnowledgeGraph,
		)

		protected.GET(
			"/analytics/content-gaps",
			analyticsHandler.GetContentGaps,
		)

		protected.GET(
			"/analytics/personas",
			analyticsHandler.GetPersonas,
		)

		protected.GET(
			"/analytics/trend-forecast",
			analyticsHandler.GetTrendForecast,
		)

		protected.GET(
			"/analytics/performance",
			analyticsHandler.GetPerformance,
		)

		protected.GET(
			"/analytics/model-accuracy",
			analyticsHandler.GetModelAccuracy,
		)

		protected.GET(
			"/analytics/ab-tests",
			analyticsHandler.GetABTests,
		)

		// Admin

		adminHandler := handler.NewAdminHandler(
			s.llmRotator,
		)

		protected.GET(
			"/admin/key-health",
			adminHandler.KeyHealth,
		)
	}
}
