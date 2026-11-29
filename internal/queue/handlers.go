package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/hibiken/asynq"
	"github.com/rs/zerolog"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/aitools"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/config"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/downloader"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/edit"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/llm"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/ml"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/models"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/repository"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/scoring"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/storage"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/telegram"
	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/youtube"
)

type TaskHandlers struct {
	log            zerolog.Logger
	cfg            *config.Config
	videoRepo      *repository.VideoRepository
	clipRepo       *repository.ClipRepository
	fmRepo         *repository.FeatureMatrixRepository
	userRepo       *repository.UserRepository
	jobRepo        *repository.JobRepository
	transcriptRepo *repository.TranscriptRepository
	mlClient       ml.Service
	storage        *storage.SupabaseClient
	llmRotator     *llm.Rotator
	queue          *Client
	editClient     *edit.Client
	aiTools        *aitools.Engine
	telegram       *telegram.Client
}

func NewTaskHandlers(
	log zerolog.Logger,
	videoRepo *repository.VideoRepository,
	clipRepo *repository.ClipRepository,
	fmRepo *repository.FeatureMatrixRepository,
	userRepo *repository.UserRepository,
	jobRepo *repository.JobRepository,
	transcriptRepo *repository.TranscriptRepository,
	mlClient ml.Service,
	supabase *storage.SupabaseClient,
	llmRotator *llm.Rotator,
	queue *Client,
	cfg *config.Config,
) *TaskHandlers {
	return &TaskHandlers{
		log:            log,
		cfg:            cfg,
		videoRepo:      videoRepo,
		clipRepo:       clipRepo,
		fmRepo:         fmRepo,
		userRepo:       userRepo,
		jobRepo:        jobRepo,
		transcriptRepo: transcriptRepo,
		mlClient:       mlClient,
		storage:        supabase,
		llmRotator:     llmRotator,
		queue:          queue,
		editClient:     edit.NewClient(cfg.EditServiceURL, cfg.InternalAPIKey),
		aiTools:        aitools.NewEngine(llmRotator, log),
		telegram:       telegram.NewClient(cfg),
	}
}

func (h *TaskHandlers) notifyUser(ctx context.Context, userID, kind, title, message, jobID, clipID, videoURL string) {
	user, err := h.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil || user.TelegramID == 0 {
		return
	}
	if err := h.telegram.Notify(ctx, telegram.Notification{
		TelegramID: user.TelegramID,
		Type:       kind,
		Title:      title,
		Message:    message,
		JobID:      jobID,
		ClipID:     clipID,
		VideoURL:   videoURL,
	}); err != nil {
		h.log.Warn().Err(err).Str("userId", userID).Msg("telegram notification failed")
	}
}

// HandleProcessVideo is the full AI pipeline for a single video.
func (h *TaskHandlers) HandleProcessVideo(ctx context.Context, t *asynq.Task) error {
	var p ProcessVideoPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}

	videoID, err := primitive.ObjectIDFromHex(p.VideoID)
	if err != nil {
		return fmt.Errorf("invalid videoId: %w", err)
	}

	log := h.log.With().Str("videoId", p.VideoID).Str("userId", p.UserID).Logger()
	video, err := h.videoRepo.FindByID(ctx, videoID)
	if err != nil {
		return fmt.Errorf("find video: %w", err)
	}
	h.notifyUser(ctx, p.UserID, "processing_started", "Short creation started",
		fmt.Sprintf("We started preparing Shorts from “%s”. You’ll receive updates as each stage finishes.", video.Title), p.JobID, "", "")

	// Persist auto-create flag so the analysis callback will auto-export top clips.
	if p.AutoCreate && !video.AutoCreate {
		_ = h.videoRepo.UpdateFields(ctx, videoID, map[string]any{
			"autoCreate": true,
			"updatedAt":  time.Now(),
		})
	}

	fail := func(stage string, err error) error {
		log.Error().Err(err).Str("stage", stage).Msg("processing failed")
		_ = h.videoRepo.UpdateStatus(ctx, videoID, models.StatusFailed, err.Error())
		if p.JobID != "" {
			_ = h.jobRepo.Fail(ctx, p.JobID, err.Error())
		}
		h.notifyUser(ctx, p.UserID, "processing_failed", "ShortsYou processing failed", err.Error(), p.JobID, "", "")
		if isPermanentSourceFailure(err) {
			log.Warn().Msg("permanent source failure — skipping queue retry")
			return nil
		}
		return fmt.Errorf("%s: %w", stage, err)
	}

	// The transcription service accepts a publicly reachable source video URL
	// in audioUrl (confirmed by its working API request). Send that URL directly
	// and bypass local yt-dlp extraction, which is often blocked by YouTube.
	videoURL := downloader.WatchURL(video.YouTubeVideoID)
	mediaURL := video.AudioURL
	if mediaURL == "" {
		mediaURL = videoURL
	}
	log.Info().Str("mediaUrl", mediaURL).Msg("sending source URL directly to transcription service")

	// Stage 2 — Fire async transcription
	// Results come back via /api/internal/transcription/done
	log.Info().Msg("requesting transcription from ML service")
	h.notifyUser(ctx, p.UserID, "transcription_started", "Transcription started",
		"We are transcribing the source video and finding its strongest moments.", p.JobID, "", "")
	_ = h.videoRepo.UpdateStatus(ctx, videoID, models.StatusTranscribing, "")
	if p.JobID != "" {
		_ = h.jobRepo.UpdateStatus(ctx, p.JobID, models.JobStatusTranscribing, "transcribing", 0.25)
	}

	_, err = h.mlClient.Transcribe(ctx, ml.TranscribeRequest{
		JobID:    p.JobID,
		VideoID:  p.VideoID,
		UserID:   p.UserID,
		AudioURL: mediaURL,
		VideoURL: videoURL,
		Language: "auto",
	})
	if err != nil {
		return fail("transcribe", err)
	}

	// Job hands off here — Mayank's service will callback when transcription is done
	log.Info().Msg("transcription job accepted — waiting for callback")
	return nil
}

func isPermanentSourceFailure(err error) bool {
	message := strings.ToLower(err.Error())
	for _, marker := range []string{
		"this video is not available",
		"video unavailable",
		"private video",
		"video has been removed",
		"sign in to confirm",
	} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

// Generates an AI hook via Groq then calls the Python edit service.
func (h *TaskHandlers) HandleExportClip(ctx context.Context, t *asynq.Task) error {
	var p ExportClipPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}

	log := h.log.With().
		Str("clipId", p.ClipID).
		Str("userId", p.UserID).
		Logger()

	log.Info().Msg("export job started")

	clipID, err := primitive.ObjectIDFromHex(p.ClipID)
	if err != nil {
		log.Error().Err(err).Msg("invalid clip ID")
		return fmt.Errorf("invalid clipId: %w", err)
	}

	clip, err := h.clipRepo.FindByID(ctx, clipID)
	if err != nil {
		log.Error().Err(err).Msg("failed to find clip")
		return fmt.Errorf("find clip: %w", err)
	}
	h.notifyUser(ctx, p.UserID, "rendering_started", "Short rendering started",
		"Your selected clip is being rendered with captions, framing, and audio.", "", p.ClipID, "")

	log.Info().Msg("clip found")

	video, err := h.videoRepo.FindByID(ctx, clip.VideoID)
	if err != nil {
		log.Error().Err(err).Msg("failed to find video")
		return fmt.Errorf("find video: %w", err)
	}

	log.Info().
		Str("videoId", video.ID.Hex()).
		Msg("video found")

	// Generate a fresh AI hook if the selected hook is still the original transcript, empty, or default.
	hookText := clip.SelectedHook
	if hookText == "" || hookText == clip.OriginalHook || hookText == "Your strongest moment starts here" {
		sourceText := clip.TranscriptText
		if strings.TrimSpace(sourceText) == "" {
			sourceText = video.Title
		}
		if strings.TrimSpace(sourceText) != "" {
			log.Info().Msg("generating ai viral hook via Groq AI tools")
			hookText = h.aiTools.GenerateViralHook(ctx, sourceText, clip.EmotionType)
			_ = h.clipRepo.UpdateFields(ctx, clipID, map[string]any{
				"selectedHook": hookText,
				"updatedAt":    time.Now(),
			})
			log.Info().Str("hook", truncate(hookText, 80)).Msg("ai viral hook generated")
		} else {
			hookText = ""
		}
	}

	// The renderer downloads this source locally with yt-dlp; only its final
	// short and thumbnail are uploaded to Supabase.
	videoURL := downloader.WatchURL(video.YouTubeVideoID)
	log.Info().Str("url", videoURL).Msg("YouTube source URL ready for renderer")

	style := styleFromEditSettings(clip.EditSettings)
	callbackURL := h.cfg.BaseURL + "/api/internal/short/done"
	if strings.Contains(h.cfg.EditServiceURL, "localhost") || strings.Contains(h.cfg.EditServiceURL, "127.0.0.1") {
		port := h.cfg.Port
		if port == "" {
			port = "5050"
		}
		callbackURL = fmt.Sprintf("http://127.0.0.1:%s/api/internal/short/done", port)
	}
	captionWords := h.captionWordsForClip(ctx, video.ID.Hex(), clip.StartTime, clip.EndTime)
	if len(captionWords) == 0 {
		log.Warn().Str("captionSource", "none").Msg("rendering without spoken captions: no stored transcript words for clip")
	} else {
		log.Info().Str("captionSource", "transcription_service").Int("captionWords", len(captionWords)).Msg("render will use stored transcription captions")
	}

	clipDuration := clip.EndTime - clip.StartTime
	if clipDuration <= 0 {
		clipDuration = 30.0
	}

	// Use AI Tools via Groq API to plan bespoke, contextual sound effects matching the clip's narrative beats
	sfxEvents := h.aiTools.PlanAudioEffects(ctx, clip.TranscriptText, captionWords, clipDuration, clip.EmotionType)

	editReq := edit.CreateShortRequest{
		JobID: p.ClipID, ClipID: p.ClipID, UserID: p.UserID, VideoURL: videoURL,
		StartTime: clip.StartTime, EndTime: clip.EndTime, Style: style, HookText: hookText,
		CaptionWords: captionWords,
		MusicMood:    moodFromSettings(clip.EditSettings), RemoveSilences: clip.EditSettings.RemoveSilences,
		RemoveFillers: clip.EditSettings.RemoveFillers, CallbackURL: callbackURL,
		CallbackKey: h.cfg.InternalAPIKey, Layout: layoutFromSettings(clip.EditSettings),
		BackgroundStyle: backgroundFromSettings(clip.EditSettings), ColorGrade: gradeFromSettings(clip.EditSettings),
		CaptionStyle: captionFromSettings(clip.EditSettings),
		EmotionType:  clip.EmotionType, SFXEvents: sfxEvents,
	}
	if len(captionWords) > 0 && (editReq.RemoveSilences || editReq.RemoveFillers) {
		// The caption clock is based on the original clip. A destructive edit
		// needs a timestamp remapping pass before it can safely be enabled.
		editReq.RemoveSilences = false
		editReq.RemoveFillers = false
		log.Info().Msg("caption timestamps present; disabling destructive cleanup to preserve sync")
	}
	log.Info().
		Str("url", h.cfg.EditServiceURL+"/create-short").
		Msg("calling edit service")

	accepted, err := h.editClient.CreateShort(ctx, editReq)
	if err != nil {
		log.Error().
			Err(err).
			Str("url", h.cfg.EditServiceURL+"/create-short").
			Msg("call edit service failed")
		return err
	}

	log.Info().
		Str("renderJobId", accepted.JobID).
		Int("etaSeconds", accepted.ETASeconds).
		Str("style", style).
		Str("hook", truncate(hookText, 60)).
		Msg("export job submitted to edit service")

	return nil
}

func (h *TaskHandlers) captionWordsForClip(ctx context.Context, videoID string, start, end float64) []edit.CaptionWord {
	transcript, err := h.transcriptRepo.FindByVideoID(ctx, videoID)
	if err != nil || transcript == nil {
		if err != nil {
			h.log.Warn().Err(err).Str("videoId", videoID).Msg("load transcript captions")
		}
		return nil
	}
	words := make([]edit.CaptionWord, 0)
	for _, segment := range transcript.Segments {
		if len(segment.Words) > 0 {
			for _, word := range segment.Words {
				if word.Word == "" || word.End <= start || word.Start >= end {
					continue
				}
				words = append(words, edit.CaptionWord{
					Word: word.Word, Start: maxFloat(0, word.Start-start), End: minFloat(end-start, word.End-start),
				})
			}
		} else if strings.TrimSpace(segment.Text) != "" && segment.End > start && segment.Start < end {
			// Fallback: If segment text exists without explicit word-level timestamps,
			// interpolate words across segment duration so captions are never omitted.
			textWords := strings.Fields(segment.Text)
			if len(textWords) > 0 {
				segStart := maxFloat(start, segment.Start)
				segEnd := minFloat(end, segment.End)
				wordDuration := (segEnd - segStart) / float64(len(textWords))
				for i, tw := range textWords {
					wStart := segStart + float64(i)*wordDuration
					wEnd := wStart + wordDuration
					words = append(words, edit.CaptionWord{
						Word: tw, Start: maxFloat(0, wStart-start), End: minFloat(end-start, wEnd-start),
					})
				}
			}
		}
	}
	return words
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// HandleCollectAnalytics fires 48 hours after a clip is published.
func (h *TaskHandlers) HandleCollectAnalytics(ctx context.Context, t *asynq.Task) error {
	var p CollectAnalyticsPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}

	log := h.log.With().Str("clipId", p.ClipID).Str("userId", p.UserID).Logger()
	log.Info().Msg("collecting youtube analytics for clip")

	clipID, err := primitive.ObjectIDFromHex(p.ClipID)
	if err != nil {
		return fmt.Errorf("invalid clipId: %w", err)
	}
	userID, err := primitive.ObjectIDFromHex(p.UserID)
	if err != nil {
		return fmt.Errorf("invalid userId: %w", err)
	}

	user, err := h.userRepo.FindByID(ctx, p.UserID)
	if err != nil || user == nil {
		return fmt.Errorf("find user: %w", err)
	}

	clip, err := h.clipRepo.FindByID(ctx, clipID)
	if err != nil {
		return fmt.Errorf("find clip: %w", err)
	}

	video, err := h.videoRepo.FindByID(ctx, clip.VideoID)
	if err != nil {
		return fmt.Errorf("find video: %w", err)
	}

	ytClient, err := youtube.NewAnalyticsClient(ctx, user.AccessToken)
	if err != nil {
		return fmt.Errorf("create analytics client: %w", err)
	}

	metrics, err := ytClient.FetchClipMetrics(ctx, video.YouTubeVideoID, user.ChannelID, video.PublishedAt)
	if err != nil {
		log.Warn().Err(err).Msg("analytics fetch failed — storing zero values")
		metrics = &youtube.ClipMetrics{}
	}

	band := scoring.PerformanceBand(metrics.Views)

	if err := h.fmRepo.UpdatePerformanceLabels(ctx, clipID, metrics.Views, metrics.CTR, metrics.AvgWatchTime, band); err != nil {
		return fmt.Errorf("update performance labels: %w", err)
	}

	if err := h.clipRepo.UpdateFields(ctx, clipID, map[string]any{
		"performanceData": models.PerformanceData{
			Views48h:        metrics.Views,
			CTR48h:          metrics.CTR,
			AvgWatchTimeSec: metrics.AvgWatchTime,
			CollectedAt:     time.Now(),
		},
	}); err != nil {
		log.Warn().Err(err).Msg("update clip performance data failed — non-fatal")
	}

	labeled, err := h.fmRepo.CountLabeledForUser(ctx, userID)
	if err != nil {
		log.Warn().Err(err).Msg("count labeled failed — skipping retrain check")
		return nil
	}

	log.Info().
		Int64("views", metrics.Views).
		Int64("labeledRows", labeled).
		Msg("analytics collected")

	if labeled >= 10 {
		task, err := NewRetrainCPEPTask(p.UserID)
		if err == nil {
			if err := h.queue.Enqueue(task); err != nil {
				log.Warn().Err(err).Msg("enqueue retrain failed — non-fatal")
			} else {
				log.Info().Msg("cpep retraining job enqueued")
			}
		}
	}

	return nil
}

// HandleRetrainCPEP calls the ML audio service to retrain the XGBoost model.
func (h *TaskHandlers) HandleRetrainCPEP(ctx context.Context, t *asynq.Task) error {
	var p RetrainCPEPPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}

	log := h.log.With().Str("userId", p.UserID).Logger()
	log.Info().Msg("cpep retraining job started")

	result, err := h.mlClient.TrainCPEP(ctx, ml.TrainCPEPRequest{UserID: p.UserID})
	if err != nil {
		return fmt.Errorf("train cpep: %w", err)
	}

	log.Info().
		Str("modelVersion", result.ModelVersion).
		Float64("pearsonR", result.PearsonR).
		Float64("rmse", result.RMSE).
		Float64("r2", result.R2).
		Msg("cpep model retrained successfully")

	return nil
}

func hookPrompt(transcriptText string) string {
	return `You are a viral short-form video strategist.
Write ONE hook line for a YouTube Short based on this transcript.
Rules:
- Under 12 words
- Creates curiosity or delivers a strong statement
- No quotes, no explanation, just the hook
- Make it feel human, not AI-generated

Transcript: ` + truncate(transcriptText, 400)
}

func styleFromEditSettings(s models.EditSettings) string {
	switch s.BackgroundStyle {
	case "dark_gradient":
		return "bold"
	case "original":
		return "minimal"
	default:
		return "clean"
	}
}

func backgroundFromSettings(s models.EditSettings) string {
	if s.BackgroundStyle != "" && s.BackgroundStyle != "two_frame" {
		return s.BackgroundStyle
	}
	return "crop"
}

func gradeFromSettings(s models.EditSettings) string {
	if s.ColorGrade != "" {
		return s.ColorGrade
	}
	return "warm"
}

func captionFromSettings(s models.EditSettings) string {
	if s.CaptionStyle != "" {
		return s.CaptionStyle
	}
	return "bold"
}

func moodFromSettings(s models.EditSettings) string {
	if s.MusicMood != "" {
		return s.MusicMood
	}
	return "energetic"
}

func clampSegments(segments []scoring.SegmentScore, maxDuration float64) []scoring.SegmentScore {
	clamped := make([]scoring.SegmentScore, 0, len(segments))
	for _, s := range segments {
		if s.Start >= maxDuration {
			continue
		}
		if s.End > maxDuration {
			s.End = maxDuration
		}
		if s.End-s.Start < 1.0 {
			continue
		}
		clamped = append(clamped, s)
	}
	return clamped
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func layoutFromSettings(s models.EditSettings) string {
	if s.Layout != "" {
		return s.Layout
	}
	if s.BackgroundStyle == "two_frame" {
		return "two_frame"
	}
	return "standard"
}
