package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/EchoMusicApp/Echo-Music/internal/sponsorblock"
	"github.com/EchoMusicApp/Echo-Music/internal/youtube"
)

func sponsorServer(t *testing.T) (*httptest.Server, *int) {
	t.Helper()
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		w.Write([]byte(`[{"videoID":"abc","segments":[{"segment":[0,10],"category":"intro","actionType":"skip","UUID":"u1"}]}]`))
	}))
	t.Cleanup(srv.Close)
	return srv, &asked
}

func TestSponsorSegmentsLoadOnlyWhenTurnedOn(t *testing.T) {
	a := newTestApp(t)
	srv, asked := sponsorServer(t)
	a.sponsor.client = &sponsorblock.Client{Server: srv.URL, HTTP: srv.Client()}
	song := youtube.MusicItem{VideoID: "abc", Title: "Song"}
	a.current = song

	a.loadSponsorSegments(song)
	if *asked != 0 || len(a.sponsor.segments) != 0 {
		t.Fatalf("asked SponsorBlock while it is off: asked=%d segments=%v", *asked, a.sponsor.segments)
	}

	a.setSponsorBlock(true)
	if len(a.sponsor.segments) != 1 || a.sponsor.segments[0].UUID != "u1" {
		t.Fatalf("segments after turning it on = %+v", a.sponsor.segments)
	}

	a.setSponsorBlock(false)
	if len(a.sponsor.segments) != 0 {
		t.Fatalf("segments kept after turning it off: %+v", a.sponsor.segments)
	}
}

func TestSponsorSegmentsSkipPodcastEpisodes(t *testing.T) {
	a := newTestApp(t)
	srv, asked := sponsorServer(t)
	a.sponsor.client = &sponsorblock.Client{Server: srv.URL, HTTP: srv.Client()}
	a.settings.SponsorBlock = true
	episode := youtube.MusicItem{VideoID: "abc", Title: "Episode", Kind: youtube.KindEpisode}
	a.current = episode

	a.loadSponsorSegments(episode)
	if *asked != 0 {
		t.Fatal("asked SponsorBlock for a podcast episode")
	}
}
