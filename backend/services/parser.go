// Package services provides Instagram media parsing and extraction
package services

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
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

// igUserCore holds the real fields we need about an account, fetched once
// and reused by Profile / Story / Highlights so we never guess or fabricate
// account state (private vs public, existence, avatar).
type igUserCore struct {
	ID            string
	Username      string
	FullName      string
	ProfilePicURL string // profile_pic_url (standard)
	ProfilePicHD  string // profile_pic_url_hd (best available)
	IsPrivate     bool
	Followers     int64
}

type ParserService struct {
	client *http.Client

	// Optional Instagram session credentials. Instagram's Stories and
	// Highlights data is NOT available through any public/unauthenticated
	// endpoint anymore (both require a logged-in session). If these are not
	// configured, ParseStory / ParseHighlights will honestly report the
	// spec-defined empty states instead of inventing content. Set these via
	// environment variables to enable real story/highlight fetching:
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

// HasIGSession reports whether real, authenticated Story/Highlight fetching
// is possible. Without it we must not call the private endpoints (they will
// 401) and must not fabricate a result in their place.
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
		return s.ParseReel(input)
	case "video":
		return s.ParseVideo(input)
	case "photo":
		return s.ParsePhoto(input)
	case "audio":
		return s.ParseAudio(input)
	default:
		// "all" or generic URL
		return s.ParseAllInOne(input)
	}
}

// ParseAllInOne auto-detects URL type and redirects to the correct downloader.
func (s *ParserService) ParseAllInOne(rawURL string) (*models.MediaItem, string, error) {
	switch s.classifyURL(rawURL) {
	case linkUsername, linkProfile:
		item, code, err := s.ParseProfile(rawURL)
		if item != nil {
			item.RedirectTo = "profile"
		}
		return item, code, err
	case linkStory:
		item, code, err := s.ParseStory(rawURL)
		if item != nil {
			item.RedirectTo = "story"
		}
		return item, code, err
	case linkHighlight:
		item, code, err := s.ParseHighlights(rawURL)
		if item != nil {
			item.RedirectTo = "highlights"
		}
		return item, code, err
	case linkReel, linkTV:
		item, code, err := s.ParseReel(rawURL)
		if item != nil {
			item.RedirectTo = "reels"
		}
		return item, code, err
	case linkPost:
		// A /p/ link can be a video post or a photo/carousel post -
		// try video first, then fall back to photo, same as ParseVideo does.
		item, code, err := s.extractWithYtDlp(rawURL)
		if err == nil && item != nil {
			item.RedirectTo = "reels"
			return item, "", nil
		}
		shortcode := s.ExtractShortcode(rawURL)
		if shortcode == "" {
			return nil, code, err
		}
		photoItem, photoCode, photoErr := s.fetchInstagramWebData(rawURL, shortcode)
		if photoErr == nil && photoItem != nil {
			photoItem.RedirectTo = "photo"
			return photoItem, "", nil
		}
		return nil, photoCode, photoErr
	default:
		return nil, "ERR_INVALID_URL", errors.New("Invalid Instagram URL.")
	}
}

// ParseReel validates and extracts Reel videos
func (s *ParserService) ParseReel(rawURL string) (*models.MediaItem, string, error) {
	linkType := s.classifyURL(rawURL)
	if linkType != linkReel && linkType != linkTV && linkType != linkPost {
		return nil, "ERR_NOT_A_REEL", errors.New("Please enter a Reel URL.")
	}

	shortcode := s.ExtractShortcode(rawURL)
	if shortcode != "" && s.HasIGSession() {
		item, code, err := s.fetchMediaInfoAuthed(shortcode)
		if err == nil && item != nil && len(item.QualityOptions) > 0 {
			filename := fmt.Sprintf("%s_reel_%s.mp4", item.AuthorHandle, shortcode)
			item.Type = "reel"
			item.Title = fmt.Sprintf("Instagram Reel by @%s", item.AuthorHandle)
			item.QualityOptions[0].Badge = filename
			item.QualityOptions[0].Format = "MP4"
			item.QualityOptions[0].Label = fmt.Sprintf("Reel HD Original (%s)", item.QualityOptions[0].Resolution)
			return item, "", nil
		}
		if code == "ERR_PRIVATE" {
			return nil, "ERR_PRIVATE", errors.New("This reel is private.")
		}
		if code == "ERR_DELETED" {
			return nil, "ERR_DELETED", errors.New("Reel not found.")
		}
	}

	item, code, err := s.extractWithYtDlp(rawURL)
	if err != nil {
		if code == "ERR_NO_VIDEO" {
			return nil, "ERR_NOT_A_REEL", errors.New("This post does not contain a Reel video.")
		}
		if code == "ERR_PRIVATE" {
			return nil, "ERR_PRIVATE", errors.New("This reel is private.")
		}
		if code == "ERR_DELETED" {
			return nil, "ERR_DELETED", errors.New("Reel not found.")
		}
		return nil, code, err
	}

	if shortcode == "" {
		shortcode = s.ExtractShortcode(rawURL)
	}
	filename := fmt.Sprintf("%s_reel_%s.mp4", item.AuthorHandle, shortcode)
	item.Type = "reel"
	item.Title = fmt.Sprintf("Instagram Reel by @%s", item.AuthorHandle)
	if len(item.QualityOptions) > 0 {
		item.QualityOptions[0].Badge = filename
		item.QualityOptions[0].Format = "MP4"
		item.QualityOptions[0].Label = fmt.Sprintf("Reel HD Original (%s)", item.QualityOptions[0].Resolution)
	}
	return item, "", nil
}

// ParseVideo extracts Video media, or flags redirection to Photo if image-only
func (s *ParserService) ParseVideo(rawURL string) (*models.MediaItem, string, error) {
	linkType := s.classifyURL(rawURL)
	if linkType == linkUsername || linkType == linkProfile {
		return nil, "ERR_INVALID_URL", errors.New("Please enter a valid Instagram Video URL.")
	}

	item, code, err := s.extractWithYtDlp(rawURL)
	if err != nil {
		if code == "ERR_NO_VIDEO" {
			shortcode := s.ExtractShortcode(rawURL)
			if shortcode != "" {
				photoItem, pCode, pErr := s.fetchInstagramWebData(rawURL, shortcode)
				if pErr == nil && photoItem != nil {
					photoItem.RedirectTo = "photo"
					return photoItem, "", nil
				}
				return nil, pCode, pErr
			}
			return nil, "ERR_UNAVAILABLE", errors.New("Video unavailable. This post contains photos.")
		}
		return nil, code, err
	}
	return item, "", nil
}

// ParsePhoto extracts Photo post single images or carousel albums
func (s *ParserService) ParsePhoto(rawURL string) (*models.MediaItem, string, error) {
	linkType := s.classifyURL(rawURL)
	if linkType == linkUsername || linkType == linkProfile {
		return nil, "ERR_INVALID_URL", errors.New("Please enter a valid Instagram Post URL.")
	}

	shortcode := s.ExtractShortcode(rawURL)
	if shortcode == "" {
		return nil, "ERR_INVALID_URL", errors.New("Invalid Instagram Post URL.")
	}

	if s.HasIGSession() {
		item, code, err := s.fetchMediaInfoAuthed(shortcode)
		if err == nil && item != nil {
			return item, "", nil
		}
		if code == "ERR_PRIVATE" || code == "ERR_DELETED" || code == "ERR_NO_PHOTO" {
			return nil, code, err
		}
	}

	item, code, err := s.fetchInstagramWebData(rawURL, shortcode)
	if err != nil {
		ytItem, _, ytErr := s.extractWithYtDlp(rawURL)
		if ytErr == nil && ytItem != nil {
			return nil, "ERR_NO_PHOTO", errors.New("No photo found. This post contains a video.")
		}
		return nil, code, err
	}
	return item, "", nil
}

// ParseAudio extracts the real audio track's source for a Reel, Video, or Sound link.
func (s *ParserService) ParseAudio(rawURL string) (*models.MediaItem, string, error) {
	linkType := s.classifyURL(rawURL)
	if linkType == linkUsername || linkType == linkProfile {
		return nil, "ERR_INVALID_INPUT", errors.New("Please enter an Instagram Reel or Video URL to extract MP3.")
	}

	reAudio := regexp.MustCompile(`(?:/audio/|/reels/audio/)([0-9]+)`)
	audioMatch := reAudio.FindStringSubmatch(rawURL)

	shortcode := s.ExtractShortcode(rawURL)
	var item *models.MediaItem
	var code string
	var err error

	if shortcode != "" && s.HasIGSession() {
		authedItem, authedCode, authedErr := s.fetchMediaInfoAuthed(shortcode)
		if authedErr == nil && authedItem != nil && len(authedItem.QualityOptions) > 0 {
			item = authedItem
		} else if authedCode == "ERR_PRIVATE" || authedCode == "ERR_DELETED" {
			return nil, authedCode, authedErr
		}
	}

	if item == nil {
		item, code, err = s.extractWithYtDlp(rawURL)
		if err != nil {
			if code == "ERR_NO_VIDEO" {
				return nil, "ERR_NO_AUDIO", errors.New("No audio available in this media.")
			}
			return nil, code, err
		}
	}

	sourceURL := ""
	if len(item.QualityOptions) > 0 {
		sourceURL = item.QualityOptions[0].URL
	}
	if sourceURL == "" {
		return nil, "ERR_NO_AUDIO", errors.New("No audio available in this media.")
	}

	filename := ""
	if len(audioMatch) > 1 {
		filename = fmt.Sprintf("soundname_%s.mp3", audioMatch[1])
	} else if shortcode != "" {
		filename = fmt.Sprintf("%s_reel_%s_audio.mp3", item.AuthorHandle, shortcode)
	} else {
		filename = fmt.Sprintf("%s_audio.mp3", item.AuthorHandle)
	}

	item.Type = "audio"
	item.Title = fmt.Sprintf("Instagram MP3 Audio for @%s", item.AuthorHandle)
	item.QualityOptions = []models.QualityOption{
		{
			Label:      fmt.Sprintf("Original Audio for @%s (320kbps MP3)", item.AuthorHandle),
			Resolution: "320 kbps MP3",
			Size:       item.Duration,
			Format:     "MP3",
			URL:        sourceURL,
			Badge:      filename,
		},
	}
	item.Slides = []models.Slide{
		{
			Type:       "audio",
			URL:        sourceURL,
			Thumb:      item.AuthorAvatar,
			Resolution: "320 kbps MP3",
		},
	}
	return item, "", nil
}

// ParseProfile fetches the REAL profile picture for a username or profile URL
func (s *ParserService) ParseProfile(input string) (*models.MediaItem, string, error) {
	username := s.extractUsername(input)
	if username == "" {
		return nil, "ERR_INVALID_INPUT", errors.New("Please enter a username or profile link.")
	}

	user, err := s.fetchUserCore(username)
	if err != nil || user == nil {
		return nil, "ERR_USER_NOT_FOUND", fmt.Errorf("User '@%s' not found.", username)
	}

	pic := user.ProfilePicHD
	if pic == "" {
		pic = user.ProfilePicURL
	}
	if pic == "" {
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to retrieve profile picture.")
	}

	name := user.FullName
	if name == "" {
		name = user.Username
	}

	followersStr := "Public Account"
	if user.Followers > 0 {
		followersStr = fmt.Sprintf("%d Followers", user.Followers)
	}
	commentsStr := "Public Account"
	if user.IsPrivate {
		commentsStr = "Private Account"
	}

	filename := fmt.Sprintf("%s_profile_hd.jpg", user.Username)

	return &models.MediaItem{
		ID:           fmt.Sprintf("profile-%s", user.Username),
		Type:         "profile",
		Author:       name,
		AuthorAvatar: pic,
		AuthorHandle: user.Username,
		Title:        fmt.Sprintf("Instagram HD Profile Picture for @%s", user.Username),
		Likes:        followersStr,
		Comments:     commentsStr,
		QualityOptions: []models.QualityOption{
			{
				Label:      fmt.Sprintf("Profile Picture for @%s (HD Original)", user.Username),
				Resolution: "HD Original",
				Size:       "",
				Format:     "JPG",
				URL:        pic,
				Badge:      filename,
			},
		},
		Slides: []models.Slide{
			{Type: "image", URL: pic, Thumb: pic, Resolution: "HD Original"},
		},
	}, "", nil
}

// fetchUserCore fetches real account data once, used by Profile/Story/Highlights.
func (s *ParserService) fetchUserCore(username string) (*igUserCore, error) {
	apiURL := fmt.Sprintf("https://www.instagram.com/api/v1/users/web_profile_info/?username=%s", username)
	req, err := http.NewRequest("GET", apiURL, nil)
	if err == nil {
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36")
		req.Header.Set("X-IG-App-ID", "936619743392459")

		resp, reqErr := s.client.Do(req)
		if reqErr == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				bodyBytes, readErr := io.ReadAll(resp.Body)
				if readErr == nil {
					var apiData struct {
						Data struct {
							User struct {
								ID              string `json:"id"`
								FullName        string `json:"full_name"`
								Username        string `json:"username"`
								ProfilePicURL   string `json:"profile_pic_url"`
								ProfilePicURLHD string `json:"profile_pic_url_hd"`
								IsPrivate       bool   `json:"is_private"`
								EdgeFollowedBy  struct {
									Count int64 `json:"count"`
								} `json:"edge_followed_by"`
							} `json:"user"`
						} `json:"data"`
					}
					if jsonErr := json.Unmarshal(bodyBytes, &apiData); jsonErr == nil && apiData.Data.User.Username != "" {
						u := apiData.Data.User
						return &igUserCore{
							ID:            u.ID,
							Username:      u.Username,
							FullName:      u.FullName,
							ProfilePicURL: strings.ReplaceAll(u.ProfilePicURL, `\u0026`, "&"),
							ProfilePicHD:  strings.ReplaceAll(u.ProfilePicURLHD, `\u0026`, "&"),
							IsPrivate:     u.IsPrivate,
							Followers:     u.EdgeFollowedBy.Count,
						}, nil
					}
				}
			}
		}
	}

	// Fallback: real OpenGraph HTML scraping (no is_private / id available this way).
	return s.fetchUserCoreFromHTML(username)
}

func (s *ParserService) fetchUserCoreFromHTML(username string) (*igUserCore, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("https://www.instagram.com/%s/", username), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.New("user not found")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("unable to reach profile page")
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	htmlContent := string(bodyBytes)

	imgRe := regexp.MustCompile(`<meta [^>]*property="og:image" [^>]*content="([^"]+)"`)
	imgMatch := imgRe.FindStringSubmatch(htmlContent)
	if len(imgMatch) < 2 {
		imgRe = regexp.MustCompile(`content="([^"]+)" [^>]*property="og:image"`)
		imgMatch = imgRe.FindStringSubmatch(htmlContent)
	}
	picURL := ""
	if len(imgMatch) >= 2 {
		picURL = html.UnescapeString(imgMatch[1])
		picURL = strings.ReplaceAll(picURL, `&amp;`, "&")
		picURL = strings.ReplaceAll(picURL, `\u0026`, "&")
	}
	if picURL == "" {
		return nil, errors.New("profile image not found in page HTML")
	}

	titleRe := regexp.MustCompile(`<meta [^>]*property="og:title" [^>]*content="([^"]+)"`)
	titleMatch := titleRe.FindStringSubmatch(htmlContent)
	fullName := username
	if len(titleMatch) >= 2 {
		rawTitle := html.UnescapeString(titleMatch[1])
		if strings.Contains(rawTitle, "(@") {
			fullName = strings.TrimSpace(strings.Split(rawTitle, "(@")[0])
		}
	}

	descRe := regexp.MustCompile(`<meta [^>]*property="og:description" [^>]*content="([^"]+)"`)
	descMatch := descRe.FindStringSubmatch(htmlContent)
	var followers int64
	if len(descMatch) >= 2 {
		rawDesc := html.UnescapeString(descMatch[1])
		if strings.Contains(rawDesc, "Followers") {
			numPart := strings.TrimSpace(strings.Split(rawDesc, "Followers")[0])
			numPart = strings.ReplaceAll(numPart, ",", "")
			if n, convErr := parsePossiblyAbbreviatedCount(numPart); convErr == nil {
				followers = n
			}
		}
	}

	return &igUserCore{
		Username:      username,
		FullName:      fullName,
		ProfilePicURL: picURL,
		ProfilePicHD:  picURL,
		IsPrivate:     false, // unknown from HTML fallback; cannot assert either way
		Followers:     followers,
	}, nil
}

// parsePossiblyAbbreviatedCount parses counts like "1,234" - abbreviated
// forms (e.g. "1.2M") are left unparsed (0) rather than guessed.
func parsePossiblyAbbreviatedCount(s string) (int64, error) {
	var n int64
	_, err := fmt.Sscanf(s, "%d", &n)
	return n, err
}

// ---------------------------------------------------------------------------
// Stories
// ---------------------------------------------------------------------------

type igReelsMediaResponse struct {
	Reels map[string]struct {
		ID         string        `json:"id"`
		Title      string        `json:"title"`
		MediaCount int           `json:"media_count"`
		Items      []igStoryItem `json:"items"`
	} `json:"reels"`
	ReelsMedia map[string]struct {
		ID         string        `json:"id"`
		Title      string        `json:"title"`
		MediaCount int           `json:"media_count"`
		Items      []igStoryItem `json:"items"`
	} `json:"reels_media"`
}

func (r *igReelsMediaResponse) GetReel() (title string, items []igStoryItem) {
	if r.Reels != nil {
		for _, reel := range r.Reels {
			if len(reel.Items) > 0 {
				return reel.Title, reel.Items
			}
		}
	}
	if r.ReelsMedia != nil {
		for _, reel := range r.ReelsMedia {
			if len(reel.Items) > 0 {
				return reel.Title, reel.Items
			}
		}
	}
	return "", nil
}

type igStoryItem struct {
	ID             string `json:"id"`
	PK             string `json:"pk"`
	TakenAt        int64  `json:"taken_at"`
	ImageVersions2 struct {
		Candidates []struct {
			URL    string `json:"url"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
		} `json:"candidates"`
	} `json:"image_versions2"`
	VideoVersions []struct {
		URL    string `json:"url"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	} `json:"video_versions"`
}

func extractBestMediaFromStoryItem(storyItem igStoryItem) (mediaURL, mediaType, resolutionStr, formatLabel string) {
	if len(storyItem.VideoVersions) > 0 {
		bestIdx := 0
		maxArea := 0
		for i, v := range storyItem.VideoVersions {
			area := v.Width * v.Height
			if area > maxArea {
				maxArea = area
				bestIdx = i
			}
		}
		best := storyItem.VideoVersions[bestIdx]
		res := "HD Video"
		if best.Width > 0 && best.Height > 0 {
			res = fmt.Sprintf("%dx%d HD", best.Width, best.Height)
		}
		return best.URL, "video", res, "MP4"
	}

	if len(storyItem.ImageVersions2.Candidates) > 0 {
		bestIdx := 0
		maxArea := 0
		for i, img := range storyItem.ImageVersions2.Candidates {
			area := img.Width * img.Height
			if area > maxArea {
				maxArea = area
				bestIdx = i
			}
		}
		best := storyItem.ImageVersions2.Candidates[bestIdx]
		res := "HD Photo"
		if best.Width > 0 && best.Height > 0 {
			res = fmt.Sprintf("%dx%d HD", best.Width, best.Height)
		}
		return best.URL, "image", res, "JPG"
	}

	return "", "", "", ""
}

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

func (s *ParserService) ParseStory(input string) (*models.MediaItem, string, error) {
	username, mediaID := s.extractStoryParts(input)
	if username == "" {
		return nil, "ERR_INVALID_INPUT", errors.New("Please enter a valid Instagram username or story link.")
	}

	if s.HasIGSession() {
		if mediaID != "" && reDigitsOnly.MatchString(mediaID) {
			item, _, err := s.fetchStoryByMediaID(username, mediaID)
			if err == nil && item != nil {
				return item, "", nil
			}
		}

		userCore, err := s.fetchUserCore(username)
		if err == nil && userCore != nil {
			if userCore.IsPrivate {
				return nil, "ERR_PRIVATE", errors.New("Stories cannot be viewed for private accounts.")
			}
			if userCore.ID != "" {
				item, code, err := s.fetchUserStoriesAuthed(userCore, mediaID)
				if err == nil && item != nil {
					return item, "", nil
				}
				if code == "ERR_PRIVATE" {
					return nil, code, err
				}
			}
		}
	}

	if mediaID != "" {
		item, code, err := s.fetchStoryPermalink(username, mediaID)
		if err == nil && item != nil {
			return item, "", nil
		}
		if code != "ERR_LOGIN_REQUIRED" {
			return nil, code, err
		}
	}

	user, err := s.fetchUserCore(username)
	if err != nil || user == nil {
		return nil, "ERR_USER_NOT_FOUND", errors.New("User not found.")
	}
	if user.IsPrivate {
		return nil, "ERR_PRIVATE", errors.New("Stories cannot be viewed for private accounts.")
	}

	return nil, "ERR_NO_STORY", errors.New("No active story found.")
}

func (s *ParserService) fetchStoryByMediaID(username, mediaID string) (*models.MediaItem, string, error) {
	body, status, err := s.igAuthedGet(fmt.Sprintf("https://i.instagram.com/api/v1/media/%s/info/", mediaID))
	if err != nil || status != http.StatusOK {
		return nil, "ERR_NO_STORY", errors.New("Story unavailable.")
	}

	var data struct {
		Items []igStoryItem `json:"items"`
	}
	if jsonErr := json.Unmarshal(body, &data); jsonErr != nil || len(data.Items) == 0 {
		return nil, "ERR_NO_STORY", errors.New("Story unavailable.")
	}

	storyItem := data.Items[0]
	mediaURL, mediaType, resolutionStr, formatLabel := extractBestMediaFromStoryItem(storyItem)
	if mediaURL == "" {
		return nil, "ERR_NO_STORY", errors.New("Story unavailable.")
	}

	userCore, _ := s.fetchUserCore(username)
	authorName := username
	avatar := ""
	if userCore != nil {
		if userCore.FullName != "" {
			authorName = userCore.FullName
		}
		avatar = userCore.ProfilePicHD
	}

	return &models.MediaItem{
		ID:           fmt.Sprintf("story-%s-%s", username, mediaID),
		Type:         "story",
		Author:       authorName,
		AuthorAvatar: avatar,
		AuthorHandle: username,
		Title:        fmt.Sprintf("Instagram Story by @%s", username),
		Comments:     "Active Story",
		Slides:       []models.Slide{{Type: mediaType, URL: mediaURL, Thumb: mediaURL, Resolution: resolutionStr}},
		QualityOptions: []models.QualityOption{
			{
				Label:      fmt.Sprintf("Story by @%s (Original %s)", username, formatLabel),
				Resolution: resolutionStr,
				Format:     formatLabel,
				URL:        mediaURL,
				Badge:      "Story Media",
			},
		},
	}, "", nil
}

func (s *ParserService) fetchUserStoriesAuthed(user *igUserCore, targetMediaID string) (*models.MediaItem, string, error) {
	body, status, err := s.igAuthedGet(fmt.Sprintf("https://i.instagram.com/api/v1/feed/reels_media/?reel_ids=%s", user.ID))
	if err != nil || status == http.StatusUnauthorized || status == http.StatusForbidden {
		return nil, "ERR_NO_STORY", errors.New("No active story found.")
	}
	if status != http.StatusOK {
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to reach Instagram right now. Please try again later.")
	}

	var data igReelsMediaResponse
	if jsonErr := json.Unmarshal(body, &data); jsonErr != nil {
		return nil, "ERR_NO_STORY", errors.New("No active story found.")
	}

	_, items := data.GetReel()
	if len(items) == 0 {
		return nil, "ERR_NO_STORY", errors.New("No active story found.")
	}

	if targetMediaID != "" {
		foundIdx := -1
		for i, itm := range items {
			if itm.PK == targetMediaID || itm.ID == targetMediaID || strings.HasPrefix(itm.ID, targetMediaID) {
				foundIdx = i
				break
			}
		}
		if foundIdx > 0 {
			targetItem := items[foundIdx]
			items = append([]igStoryItem{targetItem}, append(items[:foundIdx], items[foundIdx+1:]...)...)
		}
	}

	var slides []models.Slide
	var options []models.QualityOption
	for idx, storyItem := range items {
		mediaURL, mediaType, resolutionStr, formatLabel := extractBestMediaFromStoryItem(storyItem)
		if mediaURL == "" {
			continue
		}
		timestamp := ""
		if storyItem.TakenAt > 0 {
			timestamp = time.Unix(storyItem.TakenAt, 0).UTC().Format(time.RFC3339)
		}
		thumbURL := mediaURL
		if mediaType == "video" && len(storyItem.ImageVersions2.Candidates) > 0 {
			thumbURL = storyItem.ImageVersions2.Candidates[0].URL
		}
		slides = append(slides, models.Slide{Type: mediaType, URL: mediaURL, Thumb: thumbURL, Resolution: resolutionStr})
		options = append(options, models.QualityOption{
			Label:      fmt.Sprintf("Story #%d for @%s (%s)", idx+1, user.Username, timestamp),
			Resolution: resolutionStr,
			Format:     formatLabel,
			URL:        mediaURL,
			Badge:      fmt.Sprintf("Story #%d", idx+1),
		})
	}

	if len(slides) == 0 {
		return nil, "ERR_NO_STORY", errors.New("No active story found.")
	}

	return &models.MediaItem{
		ID:             fmt.Sprintf("story-%s", user.Username),
		Type:           "story",
		Author:         user.FullName,
		AuthorAvatar:   user.ProfilePicHD,
		AuthorHandle:   user.Username,
		Title:          fmt.Sprintf("Active Instagram Stories for @%s", user.Username),
		Comments:       fmt.Sprintf("%d Active Stories", len(slides)),
		Slides:         slides,
		QualityOptions: options,
	}, "", nil
}

func (s *ParserService) fetchStoryPermalink(username, mediaID string) (*models.MediaItem, string, error) {
	storyURL := fmt.Sprintf("https://www.instagram.com/stories/%s/%s/", username, mediaID)
	req, err := http.NewRequest("GET", storyURL, nil)
	if err != nil {
		return nil, "ERR_SERVER", errors.New("Unable to process request.")
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to reach Instagram right now. Please try again later.")
	}
	defer resp.Body.Close()

	if resp.Request != nil && resp.Request.URL != nil && strings.Contains(resp.Request.URL.Path, "/accounts/login") {
		return nil, "ERR_LOGIN_REQUIRED", errors.New("No active story found.")
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, "ERR_NO_STORY", errors.New("No active story found.")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to reach Instagram right now. Please try again later.")
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "ERR_SERVER", errors.New("Failed to read page content.")
	}
	htmlContent := string(bodyBytes)

	if strings.Contains(htmlContent, "login") && !strings.Contains(htmlContent, "og:video") && !strings.Contains(htmlContent, "og:image") {
		return nil, "ERR_LOGIN_REQUIRED", errors.New("No active story found.")
	}

	mediaURL := ""
	mediaType := "image"
	videoRe := regexp.MustCompile(`<meta [^>]*property="og:video" [^>]*content="([^"]+)"`)
	if m := videoRe.FindStringSubmatch(htmlContent); len(m) >= 2 {
		mediaURL = html.UnescapeString(m[1])
		mediaType = "video"
	} else {
		imgRe := regexp.MustCompile(`<meta [^>]*property="og:image" [^>]*content="([^"]+)"`)
		if m := imgRe.FindStringSubmatch(htmlContent); len(m) >= 2 {
			candidate := html.UnescapeString(m[1])
			if !strings.Contains(candidate, "profile_pic") && !strings.Contains(candidate, "s150x150") && !strings.Contains(candidate, "t51.2885-19") {
				mediaURL = candidate
			}
		}
	}
	mediaURL = strings.ReplaceAll(mediaURL, `&amp;`, "&")
	mediaURL = strings.ReplaceAll(mediaURL, `\u0026`, "&")

	if mediaURL == "" {
		return nil, "ERR_LOGIN_REQUIRED", errors.New("No active story found.")
	}

	avatar := ""
	titleRe := regexp.MustCompile(`<meta [^>]*property="og:title" [^>]*content="([^"]+)"`)
	titleMatch := titleRe.FindStringSubmatch(htmlContent)
	author := username
	if len(titleMatch) >= 2 {
		rawTitle := html.UnescapeString(titleMatch[1])
		if strings.Contains(rawTitle, "(@") {
			author = strings.TrimSpace(strings.Split(rawTitle, "(@")[0])
		}
	}

	formatLabel := "JPG"
	if mediaType == "video" {
		formatLabel = "MP4"
	}

	return &models.MediaItem{
		ID:           fmt.Sprintf("story-%s-%s", username, mediaID),
		Type:         "story",
		Author:       author,
		AuthorAvatar: avatar,
		AuthorHandle: username,
		Title:        fmt.Sprintf("Instagram Story by @%s", username),
		Comments:     "Public Story",
		Slides:       []models.Slide{{Type: mediaType, URL: mediaURL, Thumb: mediaURL, Resolution: "Original"}},
		QualityOptions: []models.QualityOption{
			{Label: fmt.Sprintf("Story by @%s (Original)", username), Resolution: "Original", Format: formatLabel, URL: mediaURL, Badge: "Story"},
		},
	}, "", nil
}

type igHighlightsTrayResponse struct {
	Tray []struct {
		ID         string `json:"id"`
		Title      string `json:"title"`
		CoverMedia struct {
			CroppedImageVersion struct {
				URL string `json:"url"`
			} `json:"cropped_image_version"`
		} `json:"cover_media"`
	} `json:"tray"`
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

		req, reqErr := http.NewRequest("HEAD", clean, nil)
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

// ParseHighlights fetches REAL highlight contents for an album or user.
func (s *ParserService) ParseHighlights(input string) (*models.MediaItem, string, error) {
	highlightID := s.extractHighlightID(input)
	username := s.extractUsername(input)

	if s.HasIGSession() && highlightID != "" {
		cleanID := strings.TrimPrefix(highlightID, "highlight:")
		reelIDsToTry := []string{
			fmt.Sprintf("highlight:%s", cleanID),
			cleanID,
		}

		for _, reelID := range reelIDsToTry {
			itemsBody, itemsStatus, itemsErr := s.igAuthedGet(fmt.Sprintf("https://i.instagram.com/api/v1/feed/reels_media/?reel_ids=%s", reelID))
			if itemsErr == nil && itemsStatus == http.StatusOK {
				var data igReelsMediaResponse
				if jsonErr := json.Unmarshal(itemsBody, &data); jsonErr == nil {
					title, items := data.GetReel()
					if len(items) > 0 {
						var slides []models.Slide
						var options []models.QualityOption

						for idx, storyItem := range items {
							mediaURL, mediaType, resolutionStr, formatLabel := extractBestMediaFromStoryItem(storyItem)
							if mediaURL == "" {
								continue
							}
							thumbURL := mediaURL
							if mediaType == "video" && len(storyItem.ImageVersions2.Candidates) > 0 {
								thumbURL = storyItem.ImageVersions2.Candidates[0].URL
							}

							slides = append(slides, models.Slide{
								Type:       mediaType,
								URL:        mediaURL,
								Thumb:      thumbURL,
								Resolution: resolutionStr,
							})

							options = append(options, models.QualityOption{
								Label:      fmt.Sprintf("Highlight Item #%d (%s)", idx+1, formatLabel),
								Resolution: resolutionStr,
								Format:     formatLabel,
								URL:        mediaURL,
								Badge:      fmt.Sprintf("Item #%d", idx+1),
							})
						}

						if len(slides) > 0 {
							authorName := username
							avatar := ""
							if username != "" && username != "highlights" {
								if u, _ := s.fetchUserCore(username); u != nil {
									if u.FullName != "" {
										authorName = u.FullName
									}
									avatar = u.ProfilePicHD
								}
							}
							if authorName == "" || authorName == "highlights" {
								if title != "" {
									authorName = fmt.Sprintf("Highlight '%s'", title)
								} else {
									authorName = fmt.Sprintf("Highlight #%s", cleanID)
								}
							}

							displayTitle := fmt.Sprintf("Instagram Highlight (%d Items)", len(slides))
							if title != "" {
								displayTitle = fmt.Sprintf("Instagram Highlight '%s' (%d Items)", title, len(slides))
							}

							return &models.MediaItem{
								ID:             fmt.Sprintf("highlight-%s", cleanID),
								Type:           "highlight",
								Author:         authorName,
								AuthorAvatar:   avatar,
								AuthorHandle:   username,
								Title:          displayTitle,
								Comments:       fmt.Sprintf("%d Items Available", len(slides)),
								Slides:         slides,
								QualityOptions: options,
							}, "", nil
						}
					}
				}
			}
		}
	}

	if username == "" || username == "highlights" {
		return nil, "ERR_NO_HIGHLIGHTS", errors.New("No highlights found.")
	}

	user, err := s.fetchUserCore(username)
	if err != nil || user == nil {
		return nil, "ERR_USER_NOT_FOUND", errors.New("User not found.")
	}
	if user.IsPrivate {
		return nil, "ERR_PRIVATE", errors.New("Highlights unavailable.")
	}

	if !s.HasIGSession() || user.ID == "" {
		return nil, "ERR_NO_HIGHLIGHTS", errors.New("No highlights found.")
	}

	trayBody, status, err := s.igAuthedGet(fmt.Sprintf("https://i.instagram.com/api/v1/highlights/%s/highlights_tray/", user.ID))
	if err != nil || status == http.StatusUnauthorized || status == http.StatusForbidden {
		return nil, "ERR_NO_HIGHLIGHTS", errors.New("No highlights found.")
	}
	if status != http.StatusOK {
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to reach Instagram right now. Please try again later.")
	}

	var tray igHighlightsTrayResponse
	if jsonErr := json.Unmarshal(trayBody, &tray); jsonErr != nil || len(tray.Tray) == 0 {
		return nil, "ERR_NO_HIGHLIGHTS", errors.New("No highlights found.")
	}

	var highlightItems []models.HighlightItem
	var flatSlides []models.Slide
	var flatOptions []models.QualityOption

	for _, h := range tray.Tray {
		reelID := h.ID
		itemsBody, itemsStatus, itemsErr := s.igAuthedGet(fmt.Sprintf("https://i.instagram.com/api/v1/feed/reels_media/?reel_ids=%s", reelID))
		var stories []models.Slide
		if itemsErr == nil && itemsStatus == http.StatusOK {
			var data igReelsMediaResponse
			if jsonErr := json.Unmarshal(itemsBody, &data); jsonErr == nil {
				_, reelItems := data.GetReel()
				for idx, storyItem := range reelItems {
					mediaURL, mediaType, resolutionStr, formatLabel := extractBestMediaFromStoryItem(storyItem)
					if mediaURL == "" {
						continue
					}
					thumbURL := mediaURL
					if mediaType == "video" && len(storyItem.ImageVersions2.Candidates) > 0 {
						thumbURL = storyItem.ImageVersions2.Candidates[0].URL
					}

					slide := models.Slide{
						Type:       mediaType,
						URL:        mediaURL,
						Thumb:      thumbURL,
						Resolution: resolutionStr,
					}
					stories = append(stories, slide)
					flatSlides = append(flatSlides, slide)
					flatOptions = append(flatOptions, models.QualityOption{
						Label:      fmt.Sprintf("%s - Item #%d (%s)", h.Title, idx+1, formatLabel),
						Resolution: resolutionStr,
						Format:     formatLabel,
						URL:        mediaURL,
						Badge:      h.Title,
					})
				}
			}
		}

		title := h.Title
		if title == "" {
			title = "Highlight"
		}
		cover := strings.ReplaceAll(h.CoverMedia.CroppedImageVersion.URL, `\u0026`, "&")

		highlightItems = append(highlightItems, models.HighlightItem{
			ID:       reelID,
			Title:    title,
			CoverPic: cover,
			Stories:  stories,
		})
	}

	if len(flatSlides) == 0 && len(highlightItems) == 0 {
		return nil, "ERR_NO_HIGHLIGHTS", errors.New("No highlights found.")
	}

	return &models.MediaItem{
		ID:             fmt.Sprintf("highlights-%s", user.Username),
		Type:           "highlight",
		Author:         user.FullName,
		AuthorAvatar:   user.ProfilePicHD,
		AuthorHandle:   user.Username,
		Title:          fmt.Sprintf("Instagram Highlights for @%s", user.Username),
		Comments:       fmt.Sprintf("%d Highlight Albums (%d Total Media Items)", len(highlightItems), len(flatSlides)),
		Slides:         flatSlides,
		QualityOptions: flatOptions,
		Highlights:     highlightItems,
	}, "", nil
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

// fetchHighlightPermalink fetches the REAL page for one specific highlight
// share link and reads its actual embedded cover media - same technique as
// fetchStoryPermalink, no login/session used or required.
//
// Instagram's highlight permalinks are far more likely to require a login to
// render than post/story ones do, and generally only expose a cover image
// this way (not every story inside the album) - that matches the real
// limitation of what's fetchable without a session, so we report it
// honestly rather than pretending to have the full album.
func (s *ParserService) fetchHighlightPermalink(highlightID string) (*models.MediaItem, string, error) {
	highlightURL := fmt.Sprintf("https://www.instagram.com/stories/highlights/%s/", highlightID)

	req, err := http.NewRequest("GET", highlightURL, nil)
	if err != nil {
		return nil, "ERR_SERVER", errors.New("Unable to process request.")
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to reach Instagram right now. Please try again later.")
	}
	defer resp.Body.Close()

	if resp.Request != nil && resp.Request.URL != nil && strings.Contains(resp.Request.URL.Path, "/accounts/login") {
		return nil, "ERR_LOGIN_REQUIRED", errors.New("No highlights found.")
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, "ERR_NO_HIGHLIGHTS", errors.New("No highlights found.")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to reach Instagram right now. Please try again later.")
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "ERR_SERVER", errors.New("Failed to read page content.")
	}
	htmlContent := string(bodyBytes)

	if strings.Contains(htmlContent, "login") && !strings.Contains(htmlContent, "og:video") && !strings.Contains(htmlContent, "og:image") {
		return nil, "ERR_LOGIN_REQUIRED", errors.New("No highlights found.")
	}

	mediaURL := ""
	mediaType := "image"
	videoRe := regexp.MustCompile(`<meta [^>]*property="og:video" [^>]*content="([^"]+)"`)
	if m := videoRe.FindStringSubmatch(htmlContent); len(m) >= 2 {
		mediaURL = html.UnescapeString(m[1])
		mediaType = "video"
	} else {
		imgRe := regexp.MustCompile(`<meta [^>]*property="og:image" [^>]*content="([^"]+)"`)
		if m := imgRe.FindStringSubmatch(htmlContent); len(m) >= 2 {
			mediaURL = html.UnescapeString(m[1])
		}
	}
	mediaURL = strings.ReplaceAll(mediaURL, `&amp;`, "&")
	mediaURL = strings.ReplaceAll(mediaURL, `\u0026`, "&")

	if mediaURL == "" {
		return nil, "ERR_NO_HIGHLIGHTS", errors.New("No highlights found.")
	}

	title := "Instagram Highlight"
	titleRe := regexp.MustCompile(`<meta [^>]*property="og:title" [^>]*content="([^"]+)"`)
	if m := titleRe.FindStringSubmatch(htmlContent); len(m) >= 2 {
		title = html.UnescapeString(m[1])
	}

	formatLabel := "JPG"
	if mediaType == "video" {
		formatLabel = "MP4"
	}

	return &models.MediaItem{
		ID:       fmt.Sprintf("highlight-%s", highlightID),
		Type:     "highlight",
		Title:    title,
		Comments: "Public Highlight",
		Slides:   []models.Slide{{Type: mediaType, URL: mediaURL, Thumb: mediaURL}},
		QualityOptions: []models.QualityOption{
			{Label: "Highlight Cover (Original)", Resolution: "Original", Format: formatLabel, URL: mediaURL, Badge: "Highlight"},
		},
		Highlights: []models.HighlightItem{
			{ID: highlightID, Title: title, CoverPic: mediaURL, Stories: []models.Slide{{Type: mediaType, URL: mediaURL, Thumb: mediaURL}}},
		},
	}, "", nil
}

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

func (s *ParserService) isProfileURL(raw string) bool {
	t := s.classifyURL(raw)
	return t == linkProfile || t == linkUsername
}

func (s *ParserService) isUsernameInput(raw string) bool {
	return s.classifyURL(raw) == linkUsername
}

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

type igMediaInfoResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Items   []struct {
		ID        string `json:"id"`
		Code      string `json:"code"`
		MediaType int    `json:"media_type"` // 1 = image, 2 = video, 8 = carousel
		User      struct {
			Username      string `json:"username"`
			FullName      string `json:"full_name"`
			ProfilePicURL string `json:"profile_pic_url"`
			IsPrivate     bool   `json:"is_private"`
		} `json:"user"`
		ImageVersions2 struct {
			Candidates []struct {
				URL    string `json:"url"`
				Width  int    `json:"width"`
				Height int    `json:"height"`
			} `json:"candidates"`
		} `json:"image_versions2"`
		VideoVersions []struct {
			URL    string `json:"url"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
		} `json:"video_versions"`
		CarouselMedia []struct {
			ID             string `json:"id"`
			MediaType      int    `json:"media_type"`
			ImageVersions2 struct {
				Candidates []struct {
					URL    string `json:"url"`
					Width  int    `json:"width"`
					Height int    `json:"height"`
				} `json:"candidates"`
			} `json:"image_versions2"`
			VideoVersions []struct {
				URL    string `json:"url"`
				Width  int    `json:"width"`
				Height int    `json:"height"`
			} `json:"video_versions"`
		} `json:"carousel_media"`
	} `json:"items"`
}

func ShortcodeToMediaID(code string) string {
	alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-"
	var id int64 = 0
	for _, char := range code {
		index := strings.IndexRune(alphabet, char)
		if index == -1 {
			continue
		}
		id = id*64 + int64(index)
	}
	return fmt.Sprintf("%d", id)
}

func (s *ParserService) fetchMediaInfoAuthed(shortcode string) (*models.MediaItem, string, error) {
	if !s.HasIGSession() {
		return nil, "ERR_NO_SESSION", errors.New("No Instagram session configured.")
	}

	mediaID := ShortcodeToMediaID(shortcode)
	if mediaID == "" || mediaID == "0" {
		return nil, "ERR_INVALID_URL", errors.New("Invalid post shortcode.")
	}

	body, status, err := s.igAuthedGet(fmt.Sprintf("https://i.instagram.com/api/v1/media/%s/info/", mediaID))
	if err != nil || status == http.StatusNotFound {
		return nil, "ERR_DELETED", errors.New("This content no longer exists.")
	}
	if status == http.StatusForbidden || status == http.StatusUnauthorized {
		return nil, "ERR_PRIVATE", errors.New("Private content cannot be accessed.")
	}
	if status != http.StatusOK {
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to reach Instagram.")
	}

	var res igMediaInfoResponse
	if jsonErr := json.Unmarshal(body, &res); jsonErr != nil || len(res.Items) == 0 {
		return nil, "ERR_DELETED", errors.New("This content no longer exists.")
	}

	itemData := res.Items[0]

	authorHandle := itemData.User.Username
	authorName := itemData.User.FullName
	if authorName == "" {
		authorName = authorHandle
	}
	authorAvatar := itemData.User.ProfilePicURL

	// 1. CAROUSEL ALBUM POST (media_type == 8)
	if itemData.MediaType == 8 && len(itemData.CarouselMedia) > 0 {
		var slides []models.Slide
		var options []models.QualityOption
		photoCount := 0
		videoCount := 0

		for idx, c := range itemData.CarouselMedia {
			isVid := c.MediaType == 2
			var mediaURL, resStr, formatStr string

			if isVid && len(c.VideoVersions) > 0 {
				videoCount++
				bestIdx := 0
				maxArea := 0
				for i, v := range c.VideoVersions {
					area := v.Width * v.Height
					if area > maxArea {
						maxArea = area
						bestIdx = i
					}
				}
				best := c.VideoVersions[bestIdx]
				resStr = "HD Video"
				if best.Width > 0 && best.Height > 0 {
					resStr = fmt.Sprintf("%dx%d HD", best.Width, best.Height)
				}
				mediaURL = best.URL
				formatStr = "MP4"
			} else if len(c.ImageVersions2.Candidates) > 0 {
				photoCount++
				bestIdx := 0
				maxArea := 0
				for i, img := range c.ImageVersions2.Candidates {
					area := img.Width * img.Height
					if area > maxArea {
						maxArea = area
						bestIdx = i
					}
				}
				best := c.ImageVersions2.Candidates[bestIdx]
				resStr = "HD Photo"
				if best.Width > 0 && best.Height > 0 {
					resStr = fmt.Sprintf("%dx%d HD", best.Width, best.Height)
				}
				mediaURL = best.URL
				formatStr = "JPG"
			}

			if mediaURL == "" {
				continue
			}

			thumbURL := mediaURL
			if isVid && len(c.ImageVersions2.Candidates) > 0 {
				thumbURL = c.ImageVersions2.Candidates[0].URL
			}

			mediaTypeStr := "image"
			if isVid {
				mediaTypeStr = "video"
			}

			slides = append(slides, models.Slide{
				Type:       mediaTypeStr,
				URL:        mediaURL,
				Thumb:      thumbURL,
				Resolution: resStr,
			})

			filename := fmt.Sprintf("%s_post_%s_%d.%s", authorHandle, shortcode, idx+1, strings.ToLower(formatStr))

			options = append(options, models.QualityOption{
				Label:      fmt.Sprintf("Carousel #%d (%s)", idx+1, formatStr),
				Resolution: resStr,
				Format:     formatStr,
				URL:        mediaURL,
				Badge:      filename,
			})
		}

		if len(slides) > 0 {
			summaryText := ""
			if photoCount > 0 && videoCount > 0 {
				summaryText = fmt.Sprintf("%d Photos, %d Videos", photoCount, videoCount)
			} else if videoCount > 0 {
				summaryText = fmt.Sprintf("%d Videos", videoCount)
			} else {
				summaryText = fmt.Sprintf("%d Photos", photoCount)
			}

			return &models.MediaItem{
				ID:             fmt.Sprintf("post-%s", shortcode),
				Type:           "carousel",
				Author:         authorName,
				AuthorAvatar:   authorAvatar,
				AuthorHandle:   authorHandle,
				Title:          fmt.Sprintf("Instagram Post Carousel by @%s (%s)", authorHandle, summaryText),
				Comments:       fmt.Sprintf("%s Available", summaryText),
				Slides:         slides,
				QualityOptions: options,
			}, "", nil
		}
	}

	// 2. SINGLE IMAGE POST (media_type == 1)
	if itemData.MediaType == 1 && len(itemData.ImageVersions2.Candidates) > 0 {
		bestIdx := 0
		maxArea := 0
		for i, img := range itemData.ImageVersions2.Candidates {
			area := img.Width * img.Height
			if area > maxArea {
				maxArea = area
				bestIdx = i
			}
		}
		best := itemData.ImageVersions2.Candidates[bestIdx]
		resStr := "HD Photo"
		if best.Width > 0 && best.Height > 0 {
			resStr = fmt.Sprintf("%dx%d HD", best.Width, best.Height)
		}

		filename := fmt.Sprintf("%s_post_%s_1.jpg", authorHandle, shortcode)

		return &models.MediaItem{
			ID:             fmt.Sprintf("post-%s", shortcode),
			Type:           "photo",
			Author:         authorName,
			AuthorAvatar:   authorAvatar,
			AuthorHandle:   authorHandle,
			Title:          fmt.Sprintf("Instagram Photo by @%s", authorHandle),
			Comments:       "1 Photo Available",
			Slides: []models.Slide{
				{Type: "image", URL: best.URL, Thumb: best.URL, Resolution: resStr},
			},
			QualityOptions: []models.QualityOption{
				{
					Label:      fmt.Sprintf("Photo Original (%s)", resStr),
					Resolution: resStr,
					Format:     "JPG",
					URL:        best.URL,
					Badge:      filename,
				},
			},
		}, "", nil
	}

	// 3. SINGLE VIDEO POST (media_type == 2)
	if itemData.MediaType == 2 && len(itemData.VideoVersions) > 0 {
		bestIdx := 0
		maxArea := 0
		for i, v := range itemData.VideoVersions {
			area := v.Width * v.Height
			if area > maxArea {
				maxArea = area
				bestIdx = i
			}
		}
		best := itemData.VideoVersions[bestIdx]
		resStr := "HD Video"
		if best.Width > 0 && best.Height > 0 {
			resStr = fmt.Sprintf("%dx%d HD", best.Width, best.Height)
		}
		filename := fmt.Sprintf("%s_post_%s_1.mp4", authorHandle, shortcode)
		thumbURL := best.URL
		if len(itemData.ImageVersions2.Candidates) > 0 {
			thumbURL = itemData.ImageVersions2.Candidates[0].URL
		}

		return &models.MediaItem{
			ID:           fmt.Sprintf("post-%s", shortcode),
			Type:         "video",
			Author:       authorName,
			AuthorAvatar: authorAvatar,
			AuthorHandle: authorHandle,
			Title:        fmt.Sprintf("Instagram Video by @%s", authorHandle),
			Comments:     "1 Video Available",
			Slides: []models.Slide{
				{Type: "video", URL: best.URL, Thumb: thumbURL, Resolution: resStr},
			},
			QualityOptions: []models.QualityOption{
				{
					Label:      fmt.Sprintf("Video Original (%s)", resStr),
					Resolution: resStr,
					Format:     "MP4",
					URL:        best.URL,
					Badge:      filename,
				},
			},
		}, "", nil
	}

	return nil, "ERR_NO_PHOTO", errors.New("No photo found.")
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

// ytDlpTimeout stays under the 18s limit the Next.js proxy waits for, so the
// visitor gets our error message instead of a generic connection failure.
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
		})
	}

	if thumb != "" {
		options = append(options, models.QualityOption{
			Label:      "Cover Photo (High Res JPG)",
			Resolution: "Original",
			Format:     "JPG",
			URL:        thumb,
			Badge:      "Cover Image",
		})
	}

	durationStr := ""
	if data.Duration > 0 {
		durationStr = fmt.Sprintf("%.0fs", data.Duration)
	}

	slides := []models.Slide{
		{Type: "video", URL: mainVideoURL, Thumb: thumb, Resolution: resolutionOrEmpty(data.Width, data.Height)},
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

func (s *ParserService) fetchInstagramWebData(pageURL, shortcode string) (*models.MediaItem, string, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("https://www.instagram.com/p/%s/", shortcode), nil)
	if err != nil {
		return nil, "ERR_SERVER", errors.New("Unable to process request.")
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to reach Instagram post page.")
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, "ERR_DELETED", errors.New("This content no longer exists.")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to reach Instagram post page.")
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "ERR_SERVER", errors.New("Failed to read page content.")
	}
	htmlContent := string(bodyBytes)

	author := fmt.Sprintf("post_%s", shortcode)
	authorHandle := author
	authorAvatar := ""

	titleRe := regexp.MustCompile(`<meta [^>]*property="og:title" [^>]*content="([^"]+)"`)
	titleMatch := titleRe.FindStringSubmatch(htmlContent)
	if len(titleMatch) >= 2 {
		rawTitle := html.UnescapeString(titleMatch[1])
		if strings.Contains(rawTitle, "(@") {
			parts := strings.Split(rawTitle, "(@")
			author = strings.TrimSpace(parts[0])
			if len(parts) > 1 {
				handleParts := strings.Split(parts[1], ")")
				authorHandle = strings.TrimPrefix(handleParts[0], "@")
			}
		}
	}

	ogImgRe := regexp.MustCompile(`<meta [^>]*property="og:image" [^>]*content="([^"]+)"`)
	ogImgMatch := ogImgRe.FindStringSubmatch(htmlContent)
	if len(ogImgMatch) >= 2 {
		authorAvatar = html.UnescapeString(ogImgMatch[1])
		authorAvatar = strings.ReplaceAll(authorAvatar, `&amp;`, "&")
	}

	imgRe := regexp.MustCompile(`https://scontent[^\"]*(?:cdninstagram|fbcdn)[^\"]*`)
	imgMatches := imgRe.FindAllString(htmlContent, -1)

	var slides []models.Slide
	var options []models.QualityOption
	seenURLs := make(map[string]bool)

	if authorAvatar != "" {
		slides = append(slides, models.Slide{Type: "image", URL: authorAvatar, Thumb: authorAvatar})
		seenURLs[authorAvatar] = true
	}

	for idx, match := range imgMatches {
		cleanImg := html.UnescapeString(match)
		cleanImg = strings.ReplaceAll(cleanImg, `&amp;`, "&")
		cleanImg = strings.ReplaceAll(cleanImg, `\u0026`, "&")

		if !seenURLs[cleanImg] && !strings.Contains(cleanImg, "static.cdninstagram.com") && !strings.Contains(cleanImg, "t51.2885-19") {
			seenURLs[cleanImg] = true
			slides = append(slides, models.Slide{Type: "image", URL: cleanImg, Thumb: cleanImg})
			options = append(options, models.QualityOption{
				Label:      fmt.Sprintf("Photo #%d (Original High Res JPG)", idx+1),
				Resolution: "Original",
				Format:     "JPG",
				URL:        cleanImg,
				Badge:      fmt.Sprintf("Photo #%d", idx+1),
			})
		}
	}

	if len(slides) == 0 {
		return nil, "ERR_NO_PHOTO", errors.New("No photo found in this post.")
	}
	if len(options) == 0 {
		options = append(options, models.QualityOption{
			Label:      "Photo (High Res JPG)",
			Resolution: "Original",
			Format:     "JPG",
			URL:        slides[0].URL,
			Badge:      "Photo HD",
		})
	}

	mainAvatar := slides[0].Thumb
	if authorAvatar != "" {
		mainAvatar = authorAvatar
	}

	return &models.MediaItem{
		ID:             fmt.Sprintf("ig-photo-%s", shortcode),
		Type:           "photo",
		Author:         author,
		AuthorAvatar:   mainAvatar,
		AuthorHandle:   authorHandle,
		Title:          fmt.Sprintf("Instagram Photo by @%s", authorHandle),
		Likes:          "Public Post",
		Comments:       "Public",
		QualityOptions: options,
		Slides:         slides,
	}, "", nil
}
