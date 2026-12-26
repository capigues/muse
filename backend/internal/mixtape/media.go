package mixtape

import (
	"bytes"
	"fmt"
	"io"
)

const sniffBytes = 512

type MediaFormat struct {
	Ext         string
	ContentType string
}

// SniffAudio reads only the header bytes to verify the audio container without buffering the stream.
func SniffAudio(r io.Reader) (MediaFormat, io.Reader, error) {
	header := make([]byte, sniffBytes)
	n, err := io.ReadFull(r, header)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return MediaFormat{}, nil, fmt.Errorf("read audio header: %w", err)
	}
	header = header[:n]

	format, ok := matchAudioMagic(header)
	if !ok {
		return MediaFormat{}, nil, ErrUnsupportedMedia
	}

	return format, io.MultiReader(bytes.NewReader(header), r), nil
}

func matchAudioMagic(b []byte) (MediaFormat, bool) {
	switch {
	case len(b) >= 4 && string(b[:4]) == "fLaC":
		return MediaFormat{Ext: ".flac", ContentType: "audio/flac"}, true
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WAVE":
		return MediaFormat{Ext: ".wav", ContentType: "audio/wav"}, true
	case len(b) >= 3 && string(b[:3]) == "ID3":
		return MediaFormat{Ext: ".mp3", ContentType: "audio/mpeg"}, true
	case len(b) >= 2 && b[0] == 0xFF && (b[1]&0xE0) == 0xE0:
		return MediaFormat{Ext: ".mp3", ContentType: "audio/mpeg"}, true
	default:
		return MediaFormat{}, false
	}
}

// SniffImage validates JPEG, PNG, or WebP magic bytes without buffering the full image.
func SniffImage(r io.Reader) (MediaFormat, io.Reader, error) {
	header := make([]byte, sniffBytes)
	n, err := io.ReadFull(r, header)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return MediaFormat{}, nil, fmt.Errorf("read image header: %w", err)
	}
	header = header[:n]

	format, ok := matchImageMagic(header)
	if !ok {
		return MediaFormat{}, nil, ErrUnsupportedMedia
	}
	return format, io.MultiReader(bytes.NewReader(header), r), nil
}

func matchImageMagic(b []byte) (MediaFormat, bool) {
	switch {
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return MediaFormat{Ext: ".jpg", ContentType: "image/jpeg"}, true
	case len(b) >= 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n":
		return MediaFormat{Ext: ".png", ContentType: "image/png"}, true
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return MediaFormat{Ext: ".webp", ContentType: "image/webp"}, true
	default:
		return MediaFormat{}, false
	}
}

type limitedReader struct {
	r         io.Reader
	remaining int64
	exceeded  bool
}

func newStrictLimitReader(r io.Reader, limit int64) *limitedReader {
	return &limitedReader{r: r, remaining: limit}
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if l.remaining <= 0 {
		// Probe one extra byte to distinguish exact-limit files from oversized files.
		var probe [1]byte
		n, err := l.r.Read(probe[:])
		if n > 0 {
			l.exceeded = true
			return 0, ErrFileTooLarge
		}
		return 0, err
	}
	if int64(len(p)) > l.remaining {
		p = p[:l.remaining]
	}
	n, err := l.r.Read(p)
	l.remaining -= int64(n)
	return n, err
}
