package sponsorblock

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const answer = `[
  {"videoID":"other","segments":[{"segment":[1,30],"category":"sponsor","actionType":"skip","UUID":"x"}]},
  {"videoID":"abc","segments":[
    {"segment":[200.5,230],"category":"outro","actionType":"skip","UUID":"b"},
    {"segment":[0,12.25],"category":"intro","actionType":"skip","UUID":"a"},
    {"segment":[50,51.5],"category":"interaction","actionType":"mute","UUID":"m"},
    {"segment":[60,60.4],"category":"sponsor","actionType":"skip","UUID":"tiny"}
  ]}
]`

func TestParseKeepsOnlyThisVideosJumps(t *testing.T) {
	got, err := Parse([]byte(answer), "abc")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d segments, want 2: %+v", len(got), got)
	}
	if got[0].UUID != "a" || got[0].End != 12250*time.Millisecond {
		t.Fatalf("first segment = %+v", got[0])
	}
	if got[1].UUID != "b" || got[1].Start != 200500*time.Millisecond {
		t.Fatalf("second segment = %+v", got[1])
	}
}

func TestSkip(t *testing.T) {
	segments, _ := Parse([]byte(answer), "abc")
	total := 240 * time.Second
	if s, ok := Skip(segments, 3*time.Second, total, nil); !ok || s.UUID != "a" {
		t.Fatalf("inside the intro: got %+v %v", s, ok)
	}
	if _, ok := Skip(segments, 3*time.Second, total, map[string]bool{"a": true}); ok {
		t.Fatal("a segment already skipped plays when the listener seeks back into it")
	}
	if _, ok := Skip(segments, 100*time.Second, total, nil); ok {
		t.Fatal("no segment at 100s")
	}
	if s, ok := Skip(segments, 210*time.Second, total, nil); !ok || s.UUID != "b" {
		t.Fatalf("outro before the end: got %+v %v", s, ok)
	}
	if _, ok := Skip(segments, 210*time.Second, 230*time.Second, nil); ok {
		t.Fatal("an outro that runs to the end is left for the track to end")
	}
}

func TestSegmentsSendsOnlyAHashPrefix(t *testing.T) {
	sum := sha256.Sum256([]byte("abc"))
	wantPath := "/api/skipSegments/" + hex.EncodeToString(sum[:])[:4]
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != wantPath {
			t.Errorf("path = %s, want %s", r.URL.Path, wantPath)
		}
		if strings.Contains(r.URL.String(), "abc") {
			t.Errorf("the request names the video: %s", r.URL)
		}
		if !strings.Contains(r.URL.Query().Get("categories"), "music_offtopic") {
			t.Errorf("categories = %q", r.URL.Query().Get("categories"))
		}
		w.Write([]byte(answer))
	}))
	defer srv.Close()

	c := &Client{Server: srv.URL, HTTP: srv.Client()}
	got, err := c.Segments(context.Background(), "abc")
	if err != nil || len(got) != 2 {
		t.Fatalf("Segments = %+v, %v", got, err)
	}
}

func TestSegmentsNotFoundIsNoSegments(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()
	got, err := (&Client{Server: srv.URL, HTTP: srv.Client()}).Segments(context.Background(), "abc")
	if err != nil || got != nil {
		t.Fatalf("Segments = %+v, %v; want none and no error", got, err)
	}
}
