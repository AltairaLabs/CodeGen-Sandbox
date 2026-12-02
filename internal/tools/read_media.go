package tools

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

// maxReadMediaBytes caps the image or audio file Read returns as media. A
// model sees a few megabytes of image at most, and a base64 body this size
// is already large for one tool result.
const maxReadMediaBytes = 5 * 1024 * 1024

// mediaKind is what Read returns a file as: text (the default), an image or
// audio.
type mediaKind int

const (
	mediaText mediaKind = iota
	mediaImage
	mediaAudio
)

// sniffedImageTypes are the image types every major model accepts. SVG is
// not among them: it is text, and Read returns it as text.
var sniffedImageTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/gif":  true,
	"image/webp": true,
}

// audioByExtension names audio the content sniffer cannot always identify
// (an MP3 without an ID3 tag, Ogg audio sniffed as application/ogg).
var audioByExtension = map[string]string{
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".ogg":  "audio/ogg",
	".oga":  "audio/ogg",
	".opus": "audio/ogg",
}

// detectMedia sniffs abs and reports whether Read should return it as an
// image or audio, with the MIME type to send. Anything else is text.
func detectMedia(abs string) (mediaKind, string, error) {
	f, err := os.Open(abs) //nolint:gosec // path already contained by the caller
	if err != nil {
		return mediaText, "", err
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return mediaText, "", err
	}
	return classifyMedia(head[:n], filepath.Ext(abs))
}

func classifyMedia(head []byte, ext string) (mediaKind, string, error) {
	if len(head) == 0 {
		return mediaText, "", nil
	}
	sniffed := http.DetectContentType(head)
	if sniffedImageTypes[sniffed] {
		return mediaImage, sniffed, nil
	}
	switch sniffed {
	case "audio/wave":
		return mediaAudio, "audio/wav", nil
	case "audio/mpeg":
		return mediaAudio, sniffed, nil
	}
	if strings.HasPrefix(sniffed, "text/") {
		return mediaText, "", nil
	}
	if mime, ok := audioByExtension[strings.ToLower(ext)]; ok {
		return mediaAudio, mime, nil
	}
	return mediaText, "", nil
}

// readMediaResult returns abs as one image or audio content block.
func readMediaResult(abs string, kind mediaKind, mime string) (*mcp.CallToolResult, int, error) {
	info, err := os.Stat(abs)
	if err != nil {
		return nil, 0, err
	}
	if info.Size() > maxReadMediaBytes {
		return nil, 0, fmt.Errorf("%s is %d bytes, over the %d a Read returns as media; make a smaller version to look at",
			filepath.Base(abs), info.Size(), maxReadMediaBytes)
	}
	data, err := os.ReadFile(abs) //nolint:gosec // path already contained by the caller
	if err != nil {
		return nil, 0, err
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	var content mcp.Content = mcp.NewImageContent(encoded, mime)
	if kind == mediaAudio {
		content = mcp.NewAudioContent(encoded, mime)
	}
	return &mcp.CallToolResult{Content: []mcp.Content{content}}, len(data), nil
}
