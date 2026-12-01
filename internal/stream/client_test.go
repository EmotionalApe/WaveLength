package stream

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientOpen(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("mp3data"))
		case "/ogg":
			w.Header().Set("Content-Type", "application/ogg; charset=binary")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("oggdata"))
		case "/aac":
			w.Header().Set("Content-Type", "audio/aacp")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("aacdata"))
		case "/flac":
			w.Header().Set("Content-Type", "audio/flac")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("flacdata"))
		case "/unsupported":
			w.Header().Set("Content-Type", "audio/x-unknown")
			w.WriteHeader(http.StatusOK)
		case "/notfound":
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClientWithHTTPClient(srv.Client())

	res, err := client.Open(context.Background(), srv.URL+"/mp3")
	if err != nil {
		t.Fatalf("expected mp3 stream to open, got error: %v", err)
	}
	res.Body.Close()
	if res.Codec != CodecMP3 {
		t.Fatalf("expected CodecMP3, got %v", res.Codec)
	}

	res, err = client.Open(context.Background(), srv.URL+"/ogg")
	if err != nil {
		t.Fatalf("expected ogg stream to open, got error: %v", err)
	}
	res.Body.Close()
	if res.Codec != CodecOgg {
		t.Fatalf("expected CodecOgg, got %v", res.Codec)
	}

	res, err = client.Open(context.Background(), srv.URL+"/aac")
	if err != nil {
		t.Fatalf("expected aac stream to open, got error: %v", err)
	}
	res.Body.Close()
	if res.Codec != CodecAAC {
		t.Fatalf("expected CodecAAC, got %v", res.Codec)
	}

	res, err = client.Open(context.Background(), srv.URL+"/flac")
	if err != nil {
		t.Fatalf("expected flac stream to open, got error: %v", err)
	}
	res.Body.Close()
	if res.Codec != CodecFLAC {
		t.Fatalf("expected CodecFLAC, got %v", res.Codec)
	}

	_, err = client.Open(context.Background(), srv.URL+"/unsupported")
	if !errors.Is(err, ErrUnsupportedCodec) {
		t.Fatalf("expected ErrUnsupportedCodec, got %v", err)
	}

	_, err = client.Open(context.Background(), srv.URL+"/notfound")
	if err == nil {
		t.Fatal("expected error for 404 response, got nil")
	}
}

func TestClientOpenContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()

	client := NewClientWithHTTPClient(srv.Client())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := client.Open(ctx, srv.URL)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
