//go:build live

package youtube

import (
	"context"
	"testing"
	"time"
)

// Hits the real YouTube Music API; run with `go test -tags live ./internal/youtube`.
// The nightly canary workflow does, so a change to YouTube's response shape shows
// up as a red build here rather than as an empty page for users.
func TestLiveSearchStillParses(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	result, err := NewClient(Options{}).Search(ctx, "Rick Astley Never Gonna Give You Up", SearchOptions{Params: SearchSongsParams})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	if len(result.Items) == 0 {
		t.Fatal("search returned no items: the response parser may be out of date")
	}
	for _, item := range result.Items {
		if item.VideoID != "" && item.Title != "" {
			return
		}
	}
	t.Fatalf("no item had both a video ID and a title: %+v", result.Items[0])
}
