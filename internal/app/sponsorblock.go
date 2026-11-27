package app

import (
	"context"
	"log"
	"time"

	"github.com/EchoMusicApp/Echo-Music/internal/sponsorblock"
	"github.com/EchoMusicApp/Echo-Music/internal/youtube"
)

// sponsorState holds the SponsorBlock segments of the track playing.
type sponsorState struct {
	client   *sponsorblock.Client
	load     task
	videoID  string
	segments []sponsorblock.Segment
	// skipped holds the segments already jumped over in this playback, so a
	// listener who seeks back into one hears it.
	skipped map[string]bool
}

const sponsorLookupTimeout = 6 * time.Second

// loadSponsorSegments asks SponsorBlock for the parts of item to skip.
// Podcast episodes are left alone: their segments are the show's business.
func (a *app) loadSponsorSegments(item youtube.MusicItem) {
	s := &a.sponsor
	s.load.stop()
	s.videoID, s.segments, s.skipped = item.VideoID, nil, map[string]bool{}
	if !a.settings.SponsorBlock || item.VideoID == "" || item.IsEpisode() {
		return
	}
	if s.client == nil {
		s.client = sponsorblock.New()
	}
	client := s.client
	startTask(a, &s.load, sponsorLookupTimeout, func(ctx context.Context) ([]sponsorblock.Segment, error) {
		return client.Segments(ctx, item.VideoID)
	}, func(segments []sponsorblock.Segment, err error) {
		if err != nil {
			log.Printf("sponsorblock: segments of %s: %v", item.VideoID, err)
			return
		}
		if a.current.VideoID == item.VideoID {
			s.segments = segments
		}
	})
}

// skipSponsorSegment jumps over a marked segment the playback is in. It runs
// with the playback poll.
func (a *app) skipSponsorSegment() {
	s := &a.sponsor
	if !a.settings.SponsorBlock || len(s.segments) == 0 || s.videoID != a.current.VideoID || a.seeking.busy() {
		return
	}
	segment, ok := sponsorblock.Skip(s.segments, a.player.Position(), a.total, s.skipped)
	if !ok {
		return
	}
	s.skipped[segment.UUID] = true
	a.seekLocal(segment.End)
	a.notice = "Skipped " + sponsorblock.Label(segment.Category) + " (SponsorBlock)"
}

func (a *app) setSponsorBlock(on bool) {
	a.settings.SponsorBlock = on
	a.saveSettings()
	a.loadSponsorSegments(a.current)
}
