package stream

import (
	"io"
	"strings"
)

// icyReader wraps an audio stream and strips inline Shoutcast/Icecast metadata
// blocks every metaint bytes, invoking onTitle whenever StreamTitle changes.
type icyReader struct {
	rc        io.ReadCloser
	metaint   int
	remaining int
	onTitle   func(string)
	lastTitle string
}

func newICYReader(rc io.ReadCloser, metaint int, onTitle func(string)) *icyReader {
	return &icyReader{
		rc:        rc,
		metaint:   metaint,
		remaining: metaint,
		onTitle:   onTitle,
	}
}

func (r *icyReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	if r.remaining == 0 {
		if err := r.readMetadataBlock(); err != nil {
			return 0, err
		}
		r.remaining = r.metaint
	}

	toRead := len(p)
	if toRead > r.remaining {
		toRead = r.remaining
	}

	n, err := r.rc.Read(p[:toRead])
	r.remaining -= n
	return n, err
}

func (r *icyReader) Close() error {
	return r.rc.Close()
}

func (r *icyReader) readMetadataBlock() error {
	var lenBuf [1]byte
	if _, err := io.ReadFull(r.rc, lenBuf[:]); err != nil {
		return err
	}

	metaLen := int(lenBuf[0]) * 16
	if metaLen == 0 {
		return nil
	}

	metaBuf := make([]byte, metaLen)
	if _, err := io.ReadFull(r.rc, metaBuf); err != nil {
		return err
	}

	if title := parseStreamTitle(string(metaBuf)); title != "" && title != r.lastTitle {
		r.lastTitle = title
		if r.onTitle != nil {
			r.onTitle(title)
		}
	}
	return nil
}

// parseStreamTitle extracts the value of StreamTitle='...'; from an ICY metadata block.
func parseStreamTitle(raw string) string {
	raw = strings.TrimRight(raw, "\x00 \t\r\n")
	const prefix = "StreamTitle='"
	idx := strings.Index(raw, prefix)
	if idx == -1 {
		return ""
	}
	rest := raw[idx+len(prefix):]

	// ICY metadata terminates StreamTitle with '; (or ' at end of string).
	if end := strings.Index(rest, "';"); end != -1 {
		return strings.TrimSpace(rest[:end])
	}
	if end := strings.LastIndex(rest, "'"); end != -1 {
		return strings.TrimSpace(rest[:end])
	}
	return strings.TrimSpace(rest)
}
