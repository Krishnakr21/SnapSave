// Package services provides Instagram media parsing and extraction
package services

import (
	"bytes"
	"context"
	"encoding/base64"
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
)

type YtDlpOutput struct {
	ID             string  `json:"id"`
	Title          string  `json:"title"`
	FullTitle      string  `json:"fulltitle"`
	Uploader       string  `json:"uploader"`
	UploaderID     string  `json:"uploader_id"`
	UploaderURL    string  `json:"uploader_url"`
	Thumbnail      string  `json:"thumbnail"`
	URL            string  `json:"url"`
	Ext            string  `json:"ext"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Duration       float64 `json:"duration"`
	Filesize       int64   `json:"filesize"`
	FilesizeApprox int64   `json:"filesize_approx"`
	LikeCount      int64   `json:"like_count"`
	CommentCount   int64   `json:"comment_count"`
	UploadDate     string  `json:"upload_date"`
	Thumbnails     []struct {
		URL string `json:"url"`
	} `json:"thumbnails"`
}

type ParserService struct {
	client *http.Client

	// Optional Instagram session credentials, used for Stories only. Instagram
	// does not show stories to signed-out visitors; everything else is read
	// from public pages. Set these via environment variables to enable stories:
	//   INSTAGRAM_SESSION_ID, INSTAGRAM_CSRF_TOKEN, INSTAGRAM_DS_USER_ID (optional)
	igSessionID string
	igCSRFToken string
	igDSUserID  string
}

func NewParserService() *ParserService {
	sessionID := strings.TrimSpace(os.Getenv("INSTAGRAM_SESSION_ID"))
	if sessionID == "" {
		sessionID = ""
	}
	csrfToken := strings.TrimSpace(os.Getenv("INSTAGRAM_CSRF_TOKEN"))
	if csrfToken == "" {
		csrfToken = ""
	}
	dsUserID := strings.TrimSpace(os.Getenv("INSTAGRAM_DS_USER_ID"))
	if dsUserID == "" {
		dsUserID = ""
	}

	return &ParserService{
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
		igSessionID: sessionID,
		igCSRFToken: csrfToken,
		igDSUserID:  dsUserID,
	}
}

// HasIGSession reports whether stories can be fetched. Without it we must not
// call the private endpoints or invent a result in their place.
func (s *ParserService) HasIGSession() bool {
	return s.igSessionID != ""
}

// ---------------------------------------------------------------------------
// URL classification
// ---------------------------------------------------------------------------

type igLinkType string

const (
	linkPost      igLinkType = "post"
	linkReel      igLinkType = "reel"
	linkTV        igLinkType = "tv"
	linkStory     igLinkType = "story"
	linkHighlight igLinkType = "highlight"
	linkProfile   igLinkType = "profile"
	linkUsername  igLinkType = "username" // bare username, no URL at all
	linkInvalid   igLinkType = "invalid"
)

var (
	reHighlightURL      = regexp.MustCompile(`instagram\.com/stories/highlights/([A-Za-z0-9_:-]+)`)
	reHighlightShortURL = regexp.MustCompile(`instagram\.com/s/([A-Za-z0-9_=-]+)`)
	reStoryURL          = regexp.MustCompile(`instagram\.com/stories/([A-Za-z0-9_.]+)/?([0-9]+)?`)
	reReelURL           = regexp.MustCompile(`instagram\.com/(?:reel|reels)/([A-Za-z0-9_-]+)`)
	reTVURL             = regexp.MustCompile(`instagram\.com/tv/([A-Za-z0-9_-]+)`)
	rePostURL           = regexp.MustCompile(`instagram\.com/p/([A-Za-z0-9_-]+)`)
	reProfileURL        = regexp.MustCompile(`^https?://(?:www\.)?instagram\.com/([A-Za-z0-9_.]+)/?(?:\?.*)?$`)
	reDigitsOnly        = regexp.MustCompile(`^\d+$`)
	reAudioPage         = regexp.MustCompile(`/reels/audio/|instagram\.com/audio/`)
)

var reservedProfilePaths = map[string]bool{
	"p": true, "reel": true, "reels": true, "tv": true, "stories": true,
	"highlights": true, "explore": true, "accounts": true, "direct": true,
	"about": true, "legal": true, "developer": true, "": true,
}

// classifyURL determines exactly what kind of Instagram link/input this is,
// so requests get routed to the correct downloader instead of being guessed
// at. Returns linkInvalid for anything that isn't a recognizable Instagram
// URL and isn't a bare username either.
func (s *ParserService) classifyURL(raw string) igLinkType {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return linkInvalid
	}

	if !strings.Contains(clean, "instagram.com") && !strings.Contains(clean, "instagr.am") {
		// No domain at all -> treat as a bare username (used by Story,
		// Highlights, Profile, Profile Picture tools).
		if !strings.Contains(clean, "/") && !strings.Contains(clean, " ") {
			return linkUsername
		}
		return linkInvalid
	}

	// Order matters: highlight URLs also contain "/stories/" or "/s/", so check them first.
	if reHighlightURL.MatchString(clean) || reHighlightShortURL.MatchString(clean) {
		return linkHighlight
	}
	if reStoryURL.MatchString(clean) {
		return linkStory
	}
	if reReelURL.MatchString(clean) {
		return linkReel
	}
	if reTVURL.MatchString(clean) {
		return linkTV
	}
	if rePostURL.MatchString(clean) {
		return linkPost
	}
	if m := reProfileURL.FindStringSubmatch(clean); len(m) > 1 && !reservedProfilePaths[strings.ToLower(m[1])] {
		return linkProfile
	}

	return linkInvalid
}

// ProcessRequest routes extraction based on tool mode and input validation
func (s *ParserService) ProcessRequest(req models.ExtractRequest) (*models.MediaItem, string, error) {
	tool := strings.ToLower(strings.TrimSpace(req.Tool))
	input := strings.TrimSpace(req.URL)
	if input == "" {
		input = strings.TrimSpace(req.Username)
	}

	if input == "" {
		if tool == "story" || tool == "profile" || tool == "highlights" {
			return nil, "ERR_INVALID_INPUT", errors.New("Please enter an Instagram username.")
		}
		return nil, "ERR_INVALID_INPUT", errors.New("Please enter an Instagram URL.")
	}

	switch tool {
	case "story":
		return s.ParseStory(input)
	case "profile":
		return s.ParseProfile(input)
	case "highlights":
		return s.ParseHighlights(input)
	case "reels", "reel":
		return s.ParseVideoPost(input)
	case "photo":
		return s.ParsePhoto(input)
	case "audio":
		return s.ParseAudio(input)
	default:
		// "all" or generic URL
		return s.ParseAllInOne(input)
	}
}

// ---------------------------------------------------------------------------
// Stories
// ---------------------------------------------------------------------------

func (s *ParserService) extractStoryParts(raw string) (username, mediaID string) {
	clean := strings.TrimSpace(raw)
	if reHighlightURL.MatchString(clean) {
		return "", ""
	}
	m := reStoryURL.FindStringSubmatch(clean)
	if len(m) >= 2 {
		username = m[1]
	}
	if len(m) >= 3 {
		mediaID = m[2]
	}
	if username == "" {
		username = s.extractUsername(raw)
	}
	return username, mediaID
}

func (s *ParserService) extractHighlightID(raw string) string {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return ""
	}

	if m := reHighlightURL.FindStringSubmatch(clean); len(m) >= 2 {
		id := m[1]
		id = strings.TrimPrefix(id, "highlight:")
		return strings.Trim(id, "/")
	}

	if m := reHighlightShortURL.FindStringSubmatch(clean); len(m) >= 2 {
		encoded := m[1]
		decodedBytes, err := base64.RawURLEncoding.DecodeString(encoded)
		if err != nil {
			decodedBytes, err = base64.URLEncoding.DecodeString(encoded)
		}
		if err != nil {
			decodedBytes, err = base64.StdEncoding.DecodeString(encoded)
		}
		if err == nil {
			decoded := string(decodedBytes)
			if strings.HasPrefix(decoded, "highlight:") {
				return strings.TrimPrefix(decoded, "highlight:")
			}
			if reDigitsOnly.MatchString(decoded) {
				return decoded
			}
		}

		link, ok := normalizeInstagramURL(clean)
		if !ok {
			return ""
		}
		req, reqErr := http.NewRequest("HEAD", link, nil)
		if reqErr == nil {
			req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15")
			resp, doErr := s.client.Do(req)
			if doErr == nil {
				resp.Body.Close()
				if resp.Request != nil && resp.Request.URL != nil {
					finalURL := resp.Request.URL.String()
					if mFinal := reHighlightURL.FindStringSubmatch(finalURL); len(mFinal) >= 2 {
						id := mFinal[1]
						id = strings.TrimPrefix(id, "highlight:")
						return strings.Trim(id, "/")
					}
				}
			}
		}
	}

	return ""
}

// igAuthedGet performs a GET against Instagram's private API using the
// configured session cookies. Only ever called when hasSession() is true.
func (s *ParserService) igAuthedGet(url string) ([]byte, int, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "Instagram 275.0.0.27.98 Android")
	req.Header.Set("X-IG-App-ID", "936619743392459")

	cookie := fmt.Sprintf("sessionid=%s", s.igSessionID)
	if s.igCSRFToken != "" {
		req.Header.Set("X-CSRFToken", s.igCSRFToken)
		cookie += fmt.Sprintf("; csrftoken=%s", s.igCSRFToken)
	}
	if s.igDSUserID != "" {
		cookie += fmt.Sprintf("; ds_user_id=%s", s.igDSUserID)
	}
	req.Header.Set("Cookie", cookie)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

// extractUsername extracts a username from profile, story, or plain
// username input. Highlight links do NOT contain a username - callers
// needing highlight-only context should not rely on this for that case.
func (s *ParserService) extractUsername(raw string) string {
	clean := strings.TrimSpace(raw)
	clean = strings.TrimPrefix(clean, "@")

	if reHighlightURL.MatchString(clean) || reHighlightShortURL.MatchString(clean) || strings.Contains(clean, "/stories/highlights/") || strings.Contains(clean, "/s/") {
		// Highlight share links never contain a username - there is nothing valid to extract here.
		return ""
	}

	if strings.Contains(clean, "instagram.com") || strings.Contains(clean, "instagr.am") {
		if strings.Contains(clean, "?") {
			clean = strings.Split(clean, "?")[0]
		}
		clean = strings.TrimSuffix(clean, "/")

		if strings.Contains(clean, "/stories/") && !reHighlightURL.MatchString(clean) {
			parts := strings.Split(clean, "/stories/")
			if len(parts) > 1 {
				subParts := strings.Split(parts[1], "/")
				if len(subParts) > 0 && subParts[0] != "" {
					return strings.TrimSpace(subParts[0])
				}
			}
		}

		parts := strings.Split(clean, "/")
		for i := len(parts) - 1; i >= 0; i-- {
			p := strings.TrimSpace(parts[i])
			if p != "" && p != "instagram.com" && p != "instagr.am" && p != "www.instagram.com" &&
				!reservedProfilePaths[strings.ToLower(p)] && !reDigitsOnly.MatchString(p) {
				return p
			}
		}
		return ""
	}

	return strings.TrimSpace(clean)
}

// ExtractShortcode parses the media shortcode from a Post/Reel/Reels/TV URL.
// Stories/Highlights are handled separately since they are identified
// differently (username+media id, or a numeric highlight id).
func (s *ParserService) ExtractShortcode(rawURL string) string {
	re := regexp.MustCompile(`(?:/p/|/reel/|/reels/|/tv/)([A-Za-z0-9_-]+)`)
	matches := re.FindStringSubmatch(rawURL)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}

// ytDlpTimeout plus one page request stays under the time the Next.js proxy
// waits for, so the visitor gets our error message instead of a generic one.
const ytDlpTimeout = 16 * time.Second

// normalizeInstagramURL returns a clean https URL, or false when the input is
// not a link on Instagram itself. Everything handed to yt-dlp goes through it:
// yt-dlp accepts thousands of sites and treats a leading "-" as an option.
func normalizeInstagramURL(raw string) (string, bool) {
	clean := strings.TrimSpace(raw)
	if !strings.Contains(clean, "://") {
		clean = "https://" + clean
	}
	u, err := url.Parse(clean)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Port() != "" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host != "instagram.com" && !strings.HasSuffix(host, ".instagram.com") && host != "instagr.am" {
		return "", false
	}
	u.Scheme = "https"
	return u.String(), true
}

func (s *ParserService) extractWithYtDlp(targetURL string) (*models.MediaItem, string, error) {
	safeURL, ok := normalizeInstagramURL(targetURL)
	if !ok {
		return nil, "ERR_INVALID_URL", errors.New("Invalid Instagram URL.")
	}

	ctx, cancel := context.WithTimeout(context.Background(), ytDlpTimeout)
	defer cancel()

	// "b" asks for a file that already has video and audio together. The
	// default picks separate streams, which come back without a single URL.
	cmd := exec.CommandContext(ctx, "yt-dlp", "--ignore-config", "-j", "--no-playlist", "-f", "b/bv*", "--", safeURL)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		errStr := strings.ToLower(stderr.String())
		if strings.Contains(errStr, "private") {
			return nil, "ERR_PRIVATE", errors.New("Private content cannot be accessed.")
		}
		if strings.Contains(errStr, "not found") || strings.Contains(errStr, "404") {
			return nil, "ERR_DELETED", errors.New("This content no longer exists.")
		}
		if strings.Contains(errStr, "rate") || strings.Contains(errStr, "429") {
			return nil, "ERR_RATE_LIMIT", errors.New("Instagram temporarily blocked requests. Please try again later.")
		}
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to extract media from this Instagram link. Please verify the URL.")
	}

	var data YtDlpOutput
	if err := json.Unmarshal(stdout.Bytes(), &data); err != nil {
		return nil, "ERR_SERVER", errors.New("Unable to process media stream output.")
	}

	if data.URL == "" {
		return nil, "ERR_NO_VIDEO", errors.New("No video stream found in this post.")
	}

	title := data.FullTitle
	if title == "" {
		title = data.Title
	}

	authorHandle := data.UploaderID
	author := data.Uploader

	if strings.HasPrefix(title, "Video by ") {
		authorHandle = strings.TrimSpace(strings.TrimPrefix(title, "Video by "))
		author = authorHandle
	} else if strings.HasPrefix(title, "Photo by ") {
		authorHandle = strings.TrimSpace(strings.TrimPrefix(title, "Photo by "))
		author = authorHandle
	}

	if authorHandle == "" || reDigitsOnly.MatchString(authorHandle) {
		if author != "" && !reDigitsOnly.MatchString(author) {
			authorHandle = strings.ToLower(strings.ReplaceAll(author, " ", "_"))
		} else {
			authorHandle = "instagram_user"
		}
	}

	if author == "" || reDigitsOnly.MatchString(author) {
		author = authorHandle
	}

	if title == "" {
		title = fmt.Sprintf("Instagram Video by @%s", authorHandle)
	}

	thumb := strings.ReplaceAll(data.Thumbnail, `&amp;`, "&")
	if thumb == "" && len(data.Thumbnails) > 0 {
		thumb = strings.ReplaceAll(data.Thumbnails[len(data.Thumbnails)-1].URL, `&amp;`, "&")
	}

	likesStr := "Public Post"
	if data.LikeCount > 0 {
		likesStr = fmt.Sprintf("%d Likes", data.LikeCount)
	}

	commentsStr := "Public"
	if data.CommentCount > 0 {
		commentsStr = fmt.Sprintf("%d Comments", data.CommentCount)
	}

	formattedDate := ""
	if len(data.UploadDate) == 8 {
		formattedDate = fmt.Sprintf("%s-%s-%s", data.UploadDate[0:4], data.UploadDate[4:6], data.UploadDate[6:8])
	}

	mainVideoURL := data.URL

	var options []models.QualityOption
	if mainVideoURL != "" {
		size := ""
		if data.Filesize > 0 {
			size = fmt.Sprintf("%.1f MB", float64(data.Filesize)/(1024*1024))
		} else if data.FilesizeApprox > 0 {
			size = fmt.Sprintf("%.1f MB", float64(data.FilesizeApprox)/(1024*1024))
		}

		options = append(options, models.QualityOption{
			Label:      "HD Video (Original)",
			Resolution: resolutionOrEmpty(data.Width, data.Height),
			Size:       size,
			Format:     "MP4",
			URL:        mainVideoURL,
			Badge:      "Original HD",
			Filename:   authorHandle + "_" + data.ID + ".mp4",
		})
	}

	if mainVideoURL != "" {
		options = append(options, models.QualityOption{
			Label: "Audio only", Resolution: "320 kbps", Format: "MP3", URL: mainVideoURL, Filename: authorHandle + "_" + data.ID + ".mp3",
		})
	}

	if thumb != "" {
		options = append(options, models.QualityOption{
			Label:      "Cover Photo (High Res JPG)",
			Resolution: "Original",
			Format:     "JPG",
			URL:        thumb,
			Badge:      "Cover Image",
			Filename:   authorHandle + "_" + data.ID + "_cover.jpg",
		})
	}

	durationStr := ""
	if data.Duration > 0 {
		durationStr = fmt.Sprintf("%.0fs", data.Duration)
	}

	slides := []models.Slide{
		{Type: "video", URL: mainVideoURL, Thumb: thumb, Resolution: resolutionOrEmpty(data.Width, data.Height), HasAudio: true},
	}

	return &models.MediaItem{
		ID:             fmt.Sprintf("yt-%s", data.ID),
		Type:           "reel",
		Author:         author,
		AuthorAvatar:   thumb,
		AuthorHandle:   authorHandle,
		Title:          title,
		Caption:        title,
		Likes:          likesStr,
		Comments:       commentsStr,
		Duration:       durationStr,
		Date:           formattedDate,
		Slides:         slides,
		QualityOptions: options,
	}, "", nil
}

func resolutionOrEmpty(w, h int) string {
	if w > 0 && h > 0 {
		return fmt.Sprintf("%dx%d", w, h)
	}
	return ""
}

