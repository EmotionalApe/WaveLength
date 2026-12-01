package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"wavelength/internal/stream"
)

const (
	defaultBaseURL   = "https://all.api.radio-browser.info"
	maxResponseBytes = 2 << 20 // 2 MiB
)

// SearchResult represents a station returned by the Radio Browser API.
type SearchResult struct {
	Name     string
	URL      string
	Country  string
	Language string
	Tags     string
	Codec    string
	Bitrate  int
}

// ToStation converts a discovery result into a user-added Station.
func (r SearchResult) ToStation() stream.Station {
	genre := firstNonEmptyTag(r.Tags)
	if genre == "" {
		genre = strings.TrimSpace(r.Language)
	}
	if genre == "" {
		genre = strings.TrimSpace(r.Country)
	}
	return stream.Station{
		Name:      strings.TrimSpace(r.Name),
		URL:       strings.TrimSpace(r.URL),
		Genre:     genre,
		UserAdded: true,
	}
}

// Client queries the public Radio Browser directory API.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
	UserAgent  string
}

// NewClient creates a Radio Browser API client with sensible defaults.
func NewClient() *Client {
	return &Client{
		BaseURL: defaultBaseURL,
		HTTPClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		UserAgent: "WaveLength/1.0",
	}
}

type apiStation struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	URLResolved string `json:"url_resolved"`
	Country     string `json:"country"`
	Language    string `json:"language"`
	Tags        string `json:"tags"`
	Codec       string `json:"codec"`
	Bitrate     int    `json:"bitrate"`
}

// Search queries Radio Browser by station name, or by country:/tag:/lang: prefix.
func (c *Client) Search(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, errors.New("search query cannot be empty")
	}
	if limit <= 0 {
		limit = 20
	}

	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = defaultBaseURL
	}

	params := url.Values{}
	params.Set("limit", strconv.Itoa(limit))
	params.Set("hidebroken", "true")
	params.Set("order", "votes")
	params.Set("reverse", "true")

	paramKey, paramVal := parseSearchQuery(q)
	params.Set(paramKey, paramVal)

	endpoint := fmt.Sprintf("%s/json/stations/search?%s", base, params.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build search request: %w", err)
	}
	ua := c.UserAgent
	if ua == "" {
		ua = "WaveLength/1.0"
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "application/json")

	hc := c.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}

	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("query radio browser: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("radio browser returned HTTP %d", resp.StatusCode)
	}

	var raw []apiStation
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode radio browser response: %w", err)
	}

	results := make([]SearchResult, 0, len(raw))
	for _, item := range raw {
		streamURL := strings.TrimSpace(item.URLResolved)
		if streamURL == "" {
			streamURL = strings.TrimSpace(item.URL)
		}
		name := strings.TrimSpace(item.Name)
		if name == "" || streamURL == "" {
			continue
		}
		results = append(results, SearchResult{
			Name:     name,
			URL:      streamURL,
			Country:  strings.TrimSpace(item.Country),
			Language: strings.TrimSpace(item.Language),
			Tags:     strings.TrimSpace(item.Tags),
			Codec:    strings.TrimSpace(item.Codec),
			Bitrate:  item.Bitrate,
		})
	}

	return results, nil
}

func parseSearchQuery(q string) (string, string) {
	lower := strings.ToLower(q)
	prefixes := []struct {
		prefix string
		param  string
	}{
		{"country:", "country"},
		{"tag:", "tag"},
		{"lang:", "language"},
		{"language:", "language"},
	}
	for _, p := range prefixes {
		if strings.HasPrefix(lower, p.prefix) {
			val := strings.TrimSpace(q[len(p.prefix):])
			if val != "" {
				return p.param, val
			}
		}
	}
	return "name", q
}

func firstNonEmptyTag(tags string) string {
	for _, part := range strings.Split(tags, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}
