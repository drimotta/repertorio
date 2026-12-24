// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/song"
)

// TestServer_SongDetailsCarryPlayer checks that saving and loading a song tell
// the page which player to show for its streaming link, if any.
func TestServer_SongDetailsCarryPlayer(t *testing.T) {
	t.Parallel()
	h := newTestServer(t)
	path := "/api/songs/" + song.SeedSongs[0].ID

	for link, want := range map[string]string{
		"https://www.deezer.com/br/track/3135556": "https://widget.deezer.com/widget/auto/track/3135556",
		"https://example.com/song":                "",
		"":                                        "",
	} {
		body, err := json.Marshal(map[string]string{"name": "Caos Honesto", "streamingUrl": link})
		if err != nil {
			t.Fatal(err)
		}
		for _, req := range []*http.Request{
			httptest.NewRequest(http.MethodPut, path+"/details", strings.NewReader(string(body))),
			httptest.NewRequest(http.MethodGet, path, nil),
		} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			var got struct {
				StreamingURL string `json:"streamingUrl"`
				Player       *struct {
					URL string `json:"url"`
				} `json:"streamingPlayer"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("%s: %v in %s", req.Method, err, rec.Body)
			}
			if got.StreamingURL != link {
				t.Errorf("%s: streamingUrl = %q, want %q", req.Method, got.StreamingURL, link)
			}
			if want == "" && got.Player != nil {
				t.Errorf("%s %q: unexpected player %+v", req.Method, link, got.Player)
			}
			if want != "" && (got.Player == nil || got.Player.URL != want) {
				t.Errorf("%s %q: player = %+v, want %q", req.Method, link, got.Player, want)
			}
		}
	}
}
