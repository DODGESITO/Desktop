// Package sponsorblock finds the parts of a YouTube video that the
// SponsorBlock community (sponsor.ajay.app) marked as not music: intros,
// outros, sponsors, self-promotion, "subscribe" reminders and the non-music
// sections of music videos. It asks by a prefix of the video's SHA-256, so
// the server never learns which video is playing.
package sponsorblock

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"time"
)

const (
	userAgent = "Echo Music (https://github.com/EchoMusicApp/Desktop)"
	// hashPrefix is how many hex digits of the hash are sent: 4 is what
	// SponsorBlock recommends, about a thousand videos share each prefix.
	hashPrefix = 4
	// minLength skips marks too short to be worth a jump.
	minLength = time.Second
	// endGuard leaves the last moments alone: jumping there only ends the
	// track early, which the player does by itself.
	endGuard = 500 * time.Millisecond
)

// DefaultServer is the public SponsorBlock API.
const DefaultServer = "https://sponsor.ajay.app"

// Categories are the kinds of segments skipped, the same as Echo Music for
// Android: everything that is not the song.
var Categories = []string{"sponsor", "intro", "outro", "interaction", "selfpromo", "music_offtopic"}

// Segment is a part of a video to skip.
type Segment struct {
	Start, End time.Duration
	Category   string
	UUID       string
}

// Client asks a SponsorBlock server for segments.
type Client struct {
	Server string
	HTTP   *http.Client
}

// New returns a client of the public server.
func New() *Client {
	return &Client{Server: DefaultServer, HTTP: &http.Client{Timeout: 5 * time.Second}}
}

// Segments returns the segments to skip in videoID, sorted by start. A
// video nobody marked has none, which is not an error.
func (c *Client) Segments(ctx context.Context, videoID string) ([]Segment, error) {
	if videoID == "" {
		return nil, nil
	}
	sum := sha256.Sum256([]byte(videoID))
	prefix := hex.EncodeToString(sum[:])[:hashPrefix]
	categories, err := json.Marshal(Categories)
	if err != nil {
		return nil, err
	}
	endpoint := c.Server + "/api/skipSegments/" + prefix + "?categories=" + url.QueryEscape(string(categories))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, nil // no video with this prefix has segments
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("sponsorblock returned %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return Parse(body, videoID)
}

// Parse reads the answer of /api/skipSegments/{prefix}: the videos that
// share the prefix, of which only videoID matters.
func Parse(body []byte, videoID string) ([]Segment, error) {
	var videos []struct {
		VideoID  string `json:"videoID"`
		Segments []struct {
			Segment    []float64 `json:"segment"`
			Category   string    `json:"category"`
			ActionType string    `json:"actionType"`
			UUID       string    `json:"UUID"`
		} `json:"segments"`
	}
	if err := json.Unmarshal(body, &videos); err != nil {
		return nil, err
	}
	var out []Segment
	for _, v := range videos {
		if v.VideoID != videoID {
			continue
		}
		for _, s := range v.Segments {
			if s.ActionType != "" && s.ActionType != "skip" {
				continue // "mute", "full", "poi": not a jump
			}
			if len(s.Segment) < 2 {
				continue
			}
			start := seconds(s.Segment[0])
			end := seconds(s.Segment[1])
			if end-start < minLength {
				continue
			}
			out = append(out, Segment{Start: start, End: end, Category: s.Category, UUID: s.UUID})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out, nil
}

// Skip returns where to jump to from position, or false when position is
// not inside a segment that was not skipped yet. skipped holds the UUIDs
// already jumped over in this playback, so seeking back into a segment on
// purpose plays it. A segment that runs to the end of the track (total, 0
// when unknown) is left for the track to end by itself.
func Skip(segments []Segment, position, total time.Duration, skipped map[string]bool) (Segment, bool) {
	for _, s := range segments {
		if position < s.Start || position >= s.End || skipped[s.UUID] {
			continue
		}
		if total > 0 && s.End >= total-endGuard {
			return Segment{}, false
		}
		return s, true
	}
	return Segment{}, false
}

// Label names a category for the notice shown after a jump.
func Label(category string) string {
	switch category {
	case "sponsor":
		return "sponsor"
	case "intro":
		return "intro"
	case "outro":
		return "outro"
	case "interaction":
		return "subscribe reminder"
	case "selfpromo":
		return "self-promotion"
	case "music_offtopic":
		return "non-music part"
	}
	return "segment"
}

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
