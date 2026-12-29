// Package handlers provides HTTP request handlers for media operations
package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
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

func (h *MediaHandler) DirectDownload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")

	fileURL := r.URL.Query().Get("url")
	filename := sanitizeFilename(r.URL.Query().Get("filename"))

	if fileURL == "" {
		http.Error(w, `{"success":false,"errorCode":"ERR_INVALID_INPUT","message":"Missing url query parameter."}`, http.StatusBadRequest)
		return
	}
	if parsed, err := url.Parse(fileURL); err != nil || !isAllowedMediaURL(parsed) {
		http.Error(w, `{"success":false,"errorCode":"ERR_INVALID_INPUT","message":"Invalid download URL."}`, http.StatusBadRequest)
		return
	}

	isAudioMP3 := strings.HasSuffix(strings.ToLower(filename), ".mp3") || r.URL.Query().Get("format") == "mp3" || r.URL.Query().Get("type") == "audio"

	if isAudioMP3 {
		ffmpegPath, err := exec.LookPath("ffmpeg")
		if err != nil || ffmpegPath == "" {
			ffmpegPath = "/opt/homebrew/bin/ffmpeg"
		}

		client := newMediaClient(120 * time.Second)
		req, err := http.NewRequest("GET", fileURL, nil)
		if err == nil {
			req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36")
			resp, reqErr := client.Do(req)
			if reqErr == nil && resp.StatusCode == http.StatusOK {
				defer resp.Body.Close()

				tmpIn, tmpErr := os.CreateTemp("", "snapsave_input_*.mp4")
				if tmpErr == nil {
					tmpInPath := tmpIn.Name()
					defer os.Remove(tmpInPath)

					_, _ = io.Copy(tmpIn, resp.Body)
					tmpIn.Close()

					tmpOut, tmpOutErr := os.CreateTemp("", "snapsave_out_*.mp3")
					if tmpOutErr == nil {
						tmpOutPath := tmpOut.Name()
						defer os.Remove(tmpOutPath)
						tmpOut.Close()

						cmd := exec.Command(ffmpegPath,
							"-y",
							"-i", tmpInPath,
							"-vn",
							"-acodec", "libmp3lame",
							"-ab", "320k",
							"-ar", "44100",
							"-ac", "2",
							tmpOutPath,
						)

						if runErr := cmd.Run(); runErr == nil {
							outBytes, readErr := os.ReadFile(tmpOutPath)
							if readErr == nil && len(outBytes) > 0 {
								w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
								w.Header().Set("Content-Type", "audio/mpeg")
								w.Header().Set("Content-Length", fmt.Sprintf("%d", len(outBytes)))
								w.Header().Set("Cache-Control", "no-cache")
								w.WriteHeader(http.StatusOK)
								_, _ = w.Write(outBytes)
								return
							}
						}
					}
				}
			}
		}
	}

	req, err := http.NewRequestWithContext(r.Context(), "GET", fileURL, nil)
	if err != nil {
		http.Error(w, `{"success":false,"errorCode":"ERR_INVALID_INPUT","message":"Invalid download target."}`, http.StatusBadRequest)
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36")

	client := newMediaClient(0)
	resp, err := client.Do(req)
	if err != nil {
		http.Error(w, `{"success":false,"errorCode":"ERR_UNAVAILABLE","message":"Unable to connect to the media source."}`, http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		http.Error(w, `{"success":false,"errorCode":"ERR_UNAVAILABLE","message":"Failed to fetch file stream from source."}`, http.StatusBadGateway)
		return
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		lower := strings.ToLower(filename)
		switch {
		case strings.HasSuffix(lower, ".mp3"):
			contentType = "audio/mpeg"
		case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
			contentType = "image/jpeg"
		case strings.HasSuffix(lower, ".png"):
			contentType = "image/png"
		default:
			contentType = "video/mp4"
		}
	}

	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Content-Type", contentType)
	if resp.ContentLength > 0 {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", resp.ContentLength))
	}

	io.Copy(w, resp.Body)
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
