package discovery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSearchByNameAndPrefixes(t *testing.T) {
	var capturedQuery string
	var capturedUA string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedQuery = r.URL.RawQuery
		capturedUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{
				"name": "  Radio Mirchi  ",
				"url": "http://fallback.example/stream",
				"url_resolved": "https://resolved.example/mirchi.mp3",
				"country": "India",
				"language": "hindi",
				"tags": "bollywood, hindi, pop",
				"codec": "MP3",
				"bitrate": 128
			},
			{
				"name": "",
				"url": "https://invalid.example/empty-name.mp3"
			}
		]`))
	}))
	defer srv.Close()

	client := NewClient()
	client.BaseURL = srv.URL

	results, err := client.Search(context.Background(), "mirchi", 15)
	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}
	if capturedUA == "" {
		t.Fatal("expected User-Agent header to be set")
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 valid result, got %d", len(results))
	}
	if results[0].Name != "Radio Mirchi" {
		t.Fatalf("expected trimmed name 'Radio Mirchi', got %q", results[0].Name)
	}
	if results[0].URL != "https://resolved.example/mirchi.mp3" {
		t.Fatalf("expected url_resolved to be preferred, got %q", results[0].URL)
	}

	st := results[0].ToStation()
	if !st.UserAdded || st.Genre != "bollywood" {
		t.Fatalf("unexpected converted station: %+v", st)
	}

	if _, err := client.Search(context.Background(), "country:India", 10); err != nil {
		t.Fatalf("Search with country prefix failed: %v", err)
	}
	if capturedQuery == "" || capturedQuery == "name=country%3AIndia" {
		t.Fatalf("expected country query parameter, got %q", capturedQuery)
	}
}

func TestSearchHandlesHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	client := NewClient()
	client.BaseURL = srv.URL

	if _, err := client.Search(context.Background(), "jazz", 10); err == nil {
		t.Fatal("expected error on HTTP 503 response")
	}
}
