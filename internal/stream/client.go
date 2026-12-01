package stream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const defaultUserAgent = "WaveLength/1.0"

// Codec identifies the audio stream container/encoding format.
type Codec int

const (
	CodecMP3 Codec = iota
	CodecOgg
	CodecAAC
	CodecFLAC
)

// String returns a human-readable name for the codec.
func (c Codec) String() string {
	switch c {
	case CodecMP3:
		return "MP3"
	case CodecOgg:
		return "Ogg Vorbis"
	case CodecAAC:
		return "AAC/AAC+"
	case CodecFLAC:
		return "FLAC"
	default:
		return "Unknown"
	}
}

// ErrUnsupportedCodec indicates the stream uses a codec that cannot be decoded.
var ErrUnsupportedCodec = errors.New("unsupported audio codec")

// OpenResult contains an open audio stream and its detected codec.
type OpenResult struct {
	Body        io.ReadCloser
	ContentType string
	Codec       Codec
}

// Client opens live HTTP radio streams with production timeouts.
type Client struct {
	httpClient *http.Client
	userAgent  string
}

// NewClient creates a stream Client with dial, TLS, and response header timeouts,
// without an overall body timeout so continuous streams remain open.
func NewClient() *Client {
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	}
	return &Client{
		httpClient: &http.Client{Transport: transport},
		userAgent:  defaultUserAgent,
	}
}

// NewClientWithHTTPClient creates a Client using a caller-provided http.Client.
func NewClientWithHTTPClient(hc *http.Client) *Client {
	if hc == nil {
		return NewClient()
	}
	return &Client{
		httpClient: hc,
		userAgent:  defaultUserAgent,
	}
}

// Open connects to stationURL and validates the HTTP status and Content-Type.
func (c *Client) Open(ctx context.Context, stationURL string) (*OpenResult, error) {
	return c.OpenWithMetadata(ctx, stationURL, nil)
}

// OpenWithMetadata connects to stationURL, requests ICY metadata, and strips
// inline metadata blocks before returning the audio body.
func (c *Client) OpenWithMetadata(ctx context.Context, stationURL string, onTitle func(string)) (*OpenResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, stationURL, nil)
	if err != nil {
		return nil, fmt.Errorf("invalid stream URL: %w", err)
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Icy-MetaData", "1")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}

	contentType := resp.Header.Get("Content-Type")
	codec, err := detectCodec(contentType)
	if err != nil {
		resp.Body.Close()
		return nil, err
	}

	body := resp.Body
	if metaintStr := strings.TrimSpace(resp.Header.Get("Icy-Metaint")); metaintStr != "" {
		if metaint, err := strconv.Atoi(metaintStr); err == nil && metaint > 0 {
			body = newICYReader(resp.Body, metaint, onTitle)
		}
	}

	return &OpenResult{
		Body:        body,
		ContentType: contentType,
		Codec:       codec,
	}, nil
}

func detectCodec(contentType string) (Codec, error) {
	mediaType := strings.TrimSpace(contentType)
	if mediaType != "" {
		if parsed, _, err := mime.ParseMediaType(mediaType); err == nil {
			mediaType = parsed
		}
		mediaType = strings.ToLower(mediaType)
	}

	switch mediaType {
	case "", "audio/mpeg", "audio/mp3", "audio/mpeg3", "audio/x-mpeg-3", "application/octet-stream":
		return CodecMP3, nil
	case "application/ogg", "audio/ogg", "audio/vorbis":
		return CodecOgg, nil
	case "audio/aac", "audio/aacp", "audio/x-aac", "audio/mp4", "audio/x-m4a", "audio/m4a":
		return CodecAAC, nil
	case "audio/flac", "audio/x-flac":
		return CodecFLAC, nil
	default:
		return 0, fmt.Errorf("%w: %s", ErrUnsupportedCodec, mediaType)
	}
}
