// Package handlers provides HTTP request handlers for media operations
package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"snapsave-backend/models"
	"snapsave-backend/services"
)

type MediaHandler struct {
	parser *services.ParserService
}

func NewMediaHandler(parser *services.ParserService) *MediaHandler {
	return &MediaHandler{parser: parser}
}

// statusForErrorCode maps each real error code the parser can return to the
// HTTP status that best matches its meaning.
func statusForErrorCode(code string) int {
	switch code {
	case "ERR_INVALID_INPUT", "ERR_INVALID_URL", "ERR_NOT_A_REEL":
		return http.StatusBadRequest
	case "ERR_USER_NOT_FOUND":
		return http.StatusNotFound
	case "ERR_PRIVATE":
		return http.StatusForbidden
	case "ERR_NO_STORY", "ERR_NO_HIGHLIGHTS", "ERR_NO_VIDEO", "ERR_NO_PHOTO", "ERR_NO_AUDIO":
		return http.StatusOK
	case "ERR_UNAVAILABLE":
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

func (h *MediaHandler) Extract(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	if r.Method != http.MethodPost {
		http.Error(w, `{"success":false,"errorCode":"ERR_INVALID_INPUT","message":"Method not allowed."}`, http.StatusMethodNotAllowed)
		return
	}

	var req models.ExtractRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"success":false,"errorCode":"ERR_INVALID_INPUT","message":"Invalid JSON payload."}`, http.StatusBadRequest)
		return
	}

	mediaItem, errorCode, err := h.parser.ProcessRequest(req)
	if err != nil {
		status := statusForErrorCode(errorCode)
		json.NewEncoder(w).Encode(models.ExtractResponse{
			Success:   false,
			ErrorCode: errorCode,
			Message:   err.Error(),
		})
		_ = status
		return
	}

	json.NewEncoder(w).Encode(models.ExtractResponse{
		Success: true,
		Media:   mediaItem,
	})
}

var invalidFilenameChars = regexp.MustCompile(`[^A-Za-z0-9_.-]`)

func sanitizeFilename(name string) string {
	clean := strings.TrimSpace(name)
	if clean == "" {
		return "SnapSave_Download.mp4"
	}
	clean = invalidFilenameChars.ReplaceAllString(clean, "_")
	if len(clean) > 120 {
		clean = clean[:120]
	}
	return clean
}

// isAllowedMediaURL limits downloads to Instagram's own media servers.
// Without it this endpoint would fetch any address for anyone, including
// private services on the machine it runs on.
func isAllowedMediaURL(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return strings.HasSuffix(host, ".cdninstagram.com") || strings.HasSuffix(host, ".fbcdn.net")
}

var mediaTransport = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 20 * time.Second
	return t
}()

// newMediaClient takes 0 for no overall limit, used when the file is streamed
// at the visitor's own speed. A silent server is still dropped after 20s.
func newMediaClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: mediaTransport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if !isAllowedMediaURL(req.URL) {
				return errors.New("redirect to a host that is not allowed")
			}
			return nil
		},
	}
}

// maxTempFileBytes caps what one conversion may write to the server's disk.
const maxTempFileBytes = 1 << 30

// saveToTemp stores an allowed media file on disk so FFmpeg can read it.
// FFmpeg is never given the address itself, which would skip the host check.
func saveToTemp(ctx context.Context, mediaURL, dir, name string) (string, error) {
	resp, err := getMedia(ctx, newMediaClient(120*time.Second), mediaURL, "")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	path := filepath.Join(dir, name)
	file, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	written, err := io.Copy(file, io.LimitReader(resp.Body, maxTempFileBytes+1))
	if err != nil {
		return "", err
	}
	if written > maxTempFileBytes {
		return "", errors.New("file is too large to convert")
	}
	return path, nil
}

// getMedia requests a media file. byteRange is a browser's Range header, sent
// when someone seeks in a preview, or empty for the whole file.
func getMedia(ctx context.Context, client *http.Client, mediaURL, byteRange string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", mediaURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36")
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		return nil, fmt.Errorf("media server returned status %d", resp.StatusCode)
	}
	return resp, nil
}

// convertWithFFmpeg makes an MP3 from a video or, when soundURL is set, joins
// a video with its separate sound without re-encoding either of them.
func convertWithFFmpeg(ctx context.Context, dir, mediaURL, soundURL string) (string, error) {
	var video, sound string
	var videoErr, soundErr error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); video, videoErr = saveToTemp(ctx, mediaURL, dir, "input") }()
	if soundURL != "" {
		wg.Add(1)
		go func() { defer wg.Done(); sound, soundErr = saveToTemp(ctx, soundURL, dir, "sound") }()
	}
	wg.Wait()
	if err := errors.Join(videoErr, soundErr); err != nil {
		return "", err
	}

	args := []string{"-nostdin", "-v", "error", "-y", "-i", video}
	out := filepath.Join(dir, "out.mp3")
	if soundURL != "" {
		out = filepath.Join(dir, "out.mp4")
		args = append(args, "-i", sound, "-map", "0:v:0", "-map", "1:a:0", "-c", "copy", "-movflags", "+faststart", out)
	} else {
		args = append(args, "-vn", "-acodec", "libmp3lame", "-b:a", "320k", "-ar", "44100", "-ac", "2", out)
	}

	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		ffmpeg = "/opt/homebrew/bin/ffmpeg"
	}
	if output, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput(); err != nil {
		return "", fmt.Errorf("ffmpeg: %w: %s", err, output)
	}
	return out, nil
}

func (h *MediaHandler) DirectDownload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")

	query := r.URL.Query()
	fileURL, soundURL := query.Get("url"), query.Get("audio")
	filename := sanitizeFilename(query.Get("filename"))

	if fileURL == "" {
		http.Error(w, `{"success":false,"errorCode":"ERR_INVALID_INPUT","message":"Missing url query parameter."}`, http.StatusBadRequest)
		return
	}
	for _, raw := range []string{fileURL, soundURL} {
		if parsed, err := url.Parse(raw); raw != "" && (err != nil || !isAllowedMediaURL(parsed)) {
			http.Error(w, `{"success":false,"errorCode":"ERR_INVALID_INPUT","message":"Invalid download URL."}`, http.StatusBadRequest)
			return
		}
	}
	if query.Get("inline") == "1" {
		h.sendPreview(w, r, fileURL)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))

	if isMP3 := strings.HasSuffix(strings.ToLower(filename), ".mp3"); isMP3 || soundURL != "" {
		if isMP3 {
			soundURL = ""
		}
		h.sendConverted(w, r, fileURL, soundURL)
		return
	}

	resp, err := getMedia(r.Context(), newMediaClient(0), fileURL, "")
	if err != nil {
		http.Error(w, `{"success":false,"errorCode":"ERR_UNAVAILABLE","message":"Failed to fetch file stream from source."}`, http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		lower := strings.ToLower(filename)
		switch {
		case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
			contentType = "image/jpeg"
		case strings.HasSuffix(lower, ".png"):
			contentType = "image/png"
		default:
			contentType = "video/mp4"
		}
	}
	w.Header().Set("Content-Type", contentType)
	if resp.ContentLength > 0 {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", resp.ContentLength))
	}

	io.Copy(w, resp.Body)
}

// sendPreview shows media inside the page. Instagram's servers refuse to let
// browsers play their files on other websites, so previews come through here.
func (h *MediaHandler) sendPreview(w http.ResponseWriter, r *http.Request, mediaURL string) {
	resp, err := getMedia(r.Context(), newMediaClient(0), mediaURL, r.Header.Get("Range"))
	if err != nil {
		http.Error(w, "Preview unavailable.", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "video/") && !strings.HasPrefix(contentType, "image/") && !strings.HasPrefix(contentType, "audio/") {
		http.Error(w, "Preview unavailable.", http.StatusBadGateway)
		return
	}
	for _, name := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"} {
		if value := resp.Header.Get(name); value != "" {
			w.Header().Set(name, value)
		}
	}
	w.Header().Set("Content-Disposition", "inline")
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

func (h *MediaHandler) sendConverted(w http.ResponseWriter, r *http.Request, mediaURL, soundURL string) {
	fail := func(err error) {
		log.Printf("conversion failed: %v", err)
		http.Error(w, `{"success":false,"errorCode":"ERR_UNAVAILABLE","message":"Unable to prepare this file. Please try again."}`, http.StatusBadGateway)
	}
	dir, err := os.MkdirTemp("", "snapsave_*")
	if err != nil {
		fail(err)
		return
	}
	defer os.RemoveAll(dir)

	path, err := convertWithFFmpeg(r.Context(), dir, mediaURL, soundURL)
	if err != nil {
		fail(err)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		fail(err)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", "audio/mpeg")
	if soundURL != "" {
		w.Header().Set("Content-Type", "video/mp4")
	}
	if info, err := file.Stat(); err == nil {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", info.Size()))
	}
	io.Copy(w, file)
}

func (h *MediaHandler) Health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	json.NewEncoder(w).Encode(models.HealthResponse{
		Status:              "OK",
		Version:             "1.1.0-Go",
		Service:             "SnapSave Go Backend Engine",
		Timestamp:           time.Now().Format(time.RFC3339),
		IGSessionConfigured: h.parser.HasIGSession(),
	})
}
