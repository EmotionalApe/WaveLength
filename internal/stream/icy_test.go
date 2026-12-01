package stream

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func buildICYStream(audioChunks [][]byte, titles []string) []byte {
	var buf bytes.Buffer
	for i, chunk := range audioChunks {
		buf.Write(chunk)
		if i < len(titles) {
			title := titles[i]
			if title == "" {
				buf.WriteByte(0)
				continue
			}
			meta := "StreamTitle='" + title + "';"
			blocks := (len(meta) + 15) / 16
			buf.WriteByte(byte(blocks))
			buf.WriteString(meta)
			if pad := blocks*16 - len(meta); pad > 0 {
				buf.Write(bytes.Repeat([]byte{0}, pad))
			}
		}
	}
	return buf.Bytes()
}

func TestICYReaderStripsMetadataAndEmitsTitles(t *testing.T) {
	raw := buildICYStream(
		[][]byte{[]byte("AAAA"), []byte("BBBB"), []byte("CCCC")},
		[]string{"Artist One - Song One", "", "Artist Two - Song Two"},
	)

	var gotTitles []string
	r := newICYReader(io.NopCloser(bytes.NewReader(raw)), 4, func(title string) {
		gotTitles = append(gotTitles, title)
	})
	defer r.Close()

	// Read with small 3-byte buffer to test partial reads across metaint boundaries.
	var audio bytes.Buffer
	buf := make([]byte, 3)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			audio.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("unexpected read error: %v", err)
		}
	}

	if audio.String() != "AAAABBBBCCCC" {
		t.Fatalf("expected stripped audio AAAABBBBCCCC, got %q", audio.String())
	}
	if len(gotTitles) != 2 || gotTitles[0] != "Artist One - Song One" || gotTitles[1] != "Artist Two - Song Two" {
		t.Fatalf("unexpected titles: %+v", gotTitles)
	}
}

func TestClientOpenWithMetadataHeader(t *testing.T) {
	payload := buildICYStream([][]byte{[]byte("12345"), []byte("67890")}, []string{"Live Track"})

	var gotHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("Icy-MetaData")
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Icy-Metaint", "5")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	client := NewClientWithHTTPClient(srv.Client())
	var title string
	res, err := client.OpenWithMetadata(context.Background(), srv.URL, func(s string) {
		title = s
	})
	if err != nil {
		t.Fatalf("OpenWithMetadata failed: %v", err)
	}
	defer res.Body.Close()

	all, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if gotHeader != "1" {
		t.Fatalf("expected Icy-MetaData: 1 header, got %q", gotHeader)
	}
	if string(all) != "1234567890" {
		t.Fatalf("expected pure audio 1234567890, got %q", string(all))
	}
	if !strings.Contains(title, "Live Track") {
		t.Fatalf("expected Live Track title, got %q", title)
	}
}
