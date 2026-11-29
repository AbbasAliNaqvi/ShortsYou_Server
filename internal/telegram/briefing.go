package telegram

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/AbbasAliNaqvi/ShortsYou_Server/internal/repository"
)

// BriefingScheduler sends one concise, data-backed trend briefing at 09:00
// Asia/Kolkata. It reads portal data only; it never invents trend scores.
type BriefingScheduler struct {
	users  *repository.UserRepository
	trends *repository.TrendForecastRepository
	clips  *repository.ClipRepository
	client *Client
}

func NewBriefingScheduler(users *repository.UserRepository, trends *repository.TrendForecastRepository, clips *repository.ClipRepository, client *Client) *BriefingScheduler {
	return &BriefingScheduler{users: users, trends: trends, clips: clips, client: client}
}

func (s *BriefingScheduler) Start(ctx context.Context) {
	if s == nil || s.client == nil || !s.client.Enabled() {
		return
	}
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		location = time.FixedZone("IST", 5*60*60+30*60)
	}
	for {
		now := time.Now().In(location)
		next := time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, location)
		if !next.After(now) {
			next = next.AddDate(0, 0, 1)
		}
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			s.send(ctx)
		}
	}
}

func (s *BriefingScheduler) send(ctx context.Context) {
	users, err := s.users.FindTelegramLinked(ctx)
	if err != nil {
		return
	}
	for _, user := range users {
		trends, _ := s.trends.FindByUserID(ctx, user.ID)
		sort.Slice(trends, func(i, j int) bool { return trends[i].PeakPredictedScore > trends[j].PeakPredictedScore })
		topic := "No breakout keyword is available yet"
		if len(trends) > 0 {
			topic = fmt.Sprintf("%s (%.0f forecast)", trends[0].Topic, trends[0].PeakPredictedScore)
		}
		clips, _ := s.clips.FindByUserID(ctx, user.ID, 200, 0)
		var total float64
		for _, clip := range clips {
			total += clip.ViralScore
		}
		benchmark := "Generate more Shorts to establish your retention benchmark"
		if len(clips) > 0 {
			avg := total / float64(len(clips))
			if avg <= 1 {
				avg *= 100
			}
			benchmark = fmt.Sprintf("Your current viral-score benchmark: %.0f/100 across %d Shorts", avg, len(clips))
		}
		_ = s.client.Notify(ctx, Notification{TelegramID: user.TelegramID, Type: "daily_trend_briefing", Title: "Daily Trend Briefing", Message: fmt.Sprintf("Breakout keyword: %s\nRetention benchmark: %s", topic, benchmark)})
	}
}
