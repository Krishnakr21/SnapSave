package services

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"snapsave-backend/models"
)

// Everything in this file reads the pages Instagram shows to signed-out
// visitors. No account or session is used, so only public content is reachable.

const (
	publicUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"
	maxPageBytes    = 16 << 20
)

var (
	reEmbeddedJSON = regexp.MustCompile(`(?s)<script\b[^>]*\bdata-sjs>(\{.*?\})</script>`)
	reUsername     = regexp.MustCompile(`^[A-Za-z0-9_.]{1,30}$`)
)

type publicMedia struct {
	MediaType      int    `json:"media_type"` // 1 = photo, 2 = video, 8 = album
	OriginalWidth  int    `json:"original_width"`
	OriginalHeight int    `json:"original_height"`
	HasAudio       *bool  `json:"has_audio"`
	DashManifest   string `json:"video_dash_manifest"`
	DisplayURI     string `json:"display_uri"`
	ImageVersions2 struct {
		Candidates []struct {
			URL    string `json:"url"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
		} `json:"candidates"`
	} `json:"image_versions2"`
	VideoVersions []struct {
		URL string `json:"url"`
	} `json:"video_versions"`
}

type publicUser struct {
	PK              string `json:"pk"`
	Username        string `json:"username"`
	FullName        string `json:"full_name"`
	ProfilePicURL   string `json:"profile_pic_url"`
	IsPrivate       bool   `json:"is_private"`
	FollowerCount   int64  `json:"follower_count"`
	LatestReelMedia int64  `json:"latest_reel_media"`
	Highlights      struct {
		Edges []struct {
			Node struct {
				ID    string `json:"id"`
				Title string `json:"title"`
				Cover string `json:"cover_media_cropped_thumbnail_url"`
			} `json:"node"`
		} `json:"edges"`
	} `json:"lox_highlights_connection"`
}

type publicPost struct {
	publicMedia
	CarouselMedia []publicMedia `json:"carousel_media"`
	User          publicUser    `json:"user"`
	LikeCount     int64         `json:"like_count"`
	CommentCount  int64         `json:"comment_count"`
	TakenAt       int64         `json:"taken_at"`
	Caption       *struct {
		Text string `json:"text"`
	} `json:"caption"`
}

type publicHighlight struct {
	Edges []struct {
		Node struct {
			Title string        `json:"title"`
			User  publicUser    `json:"user"`
			Items []publicMedia `json:"items"`
		} `json:"node"`
	} `json:"edges"`
}

func (s *ParserService) fetchPublicPage(pageURL string) (string, string, error) {
	req, err := http.NewRequest("GET", pageURL, nil)
	if err != nil {
		return "", "ERR_SERVER", errors.New("Unable to process request.")
	}
	req.Header.Set("User-Agent", publicUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-us,en;q=0.5")
	req.Header.Set("Sec-Fetch-Mode", "navigate")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", "ERR_UNAVAILABLE", errors.New("Unable to reach Instagram right now. Please try again later.")
	}
	defer resp.Body.Close()

	// Instagram sends signed-out visitors to the login page once they have
	// made too many requests.
	if resp.StatusCode == http.StatusTooManyRequests || strings.HasPrefix(resp.Request.URL.Path, "/accounts/login") {
		return "", "ERR_RATE_LIMIT", errors.New("Instagram is limiting requests right now. Please try again in a few minutes.")
	}
	if resp.StatusCode == http.StatusNotFound {
		return "", "ERR_DELETED", errors.New("This content no longer exists.")
	}
	if resp.StatusCode != http.StatusOK {
		return "", "ERR_UNAVAILABLE", errors.New("Unable to reach Instagram right now. Please try again later.")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPageBytes))
	if err != nil {
		return "", "ERR_UNAVAILABLE", errors.New("Unable to read Instagram's reply. Please try again later.")
	}
	page := string(body)
	if isNotFoundPage(page) {
		return "", "ERR_DELETED", errors.New("This content is private or no longer exists.")
	}
	return page, "", nil
}

// isNotFoundPage spots Instagram's error page, which is sent with status 200.
func isNotFoundPage(page string) bool {
	return strings.Contains(page, `"pageID":"httpErrorPage"`)
}

// decodeEmbedded finds key anywhere in the page's embedded JSON and decodes
// it into out. seen reports that the key exists; ok that it also has a value.
func decodeEmbedded(page, key string, out any) (ok, seen bool) {
	for _, m := range reEmbeddedJSON.FindAllStringSubmatch(page, -1) {
		if !strings.Contains(m[1], `"`+key+`"`) {
			continue
		}
		var tree any
		if json.Unmarshal([]byte(m[1]), &tree) != nil {
			continue
		}
		value, found := findKey(tree, key)
		seen = seen || found
		if value == nil {
			continue
		}
		raw, err := json.Marshal(value)
		if err == nil && json.Unmarshal(raw, out) == nil {
			return true, true
		}
	}
	return false, seen
}

func findKey(node any, key string) (value any, found bool) {
	var children []any
	switch n := node.(type) {
	case map[string]any:
		if v, exists := n[key]; exists {
			if v != nil {
				return v, true
			}
			found = true
		}
		for _, child := range n {
			children = append(children, child)
		}
	case []any:
		children = n
	}
	for _, child := range children {
		v, childFound := findKey(child, key)
		if v != nil {
			return v, true
		}
		found = found || childFound
	}
	return nil, found
}

type dashTrack struct {
	URL    string
	Width  int
	Height int
}

// bestDashTracks returns the largest video track and the best audio track.
func bestDashTracks(manifest string) (video, audio dashTrack) {
	var mpd struct {
		Sets []struct {
			Type            string `xml:"contentType,attr"`
			Representations []struct {
				Width     int    `xml:"width,attr"`
				Height    int    `xml:"height,attr"`
				Bandwidth int    `xml:"bandwidth,attr"`
				BaseURL   string `xml:"BaseURL"`
			} `xml:"Representation"`
		} `xml:"Period>AdaptationSet"`
	}
	if manifest == "" || xml.Unmarshal([]byte(manifest), &mpd) != nil {
		return
	}
	videoRate, audioRate := 0, 0
	for _, set := range mpd.Sets {
		for _, r := range set.Representations {
			track := dashTrack{URL: strings.TrimSpace(r.BaseURL), Width: r.Width, Height: r.Height}
			if track.URL == "" {
				continue
			}
			if r.Width > 0 {
				area, best := r.Width*r.Height, video.Width*video.Height
				if area > best || (area == best && r.Bandwidth > videoRate) {
					video, videoRate = track, r.Bandwidth
				}
			} else if set.Type == "audio" && r.Bandwidth > audioRate {
				audio, audioRate = track, r.Bandwidth
			}
		}
	}
	return
}

func sizeLabel(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	return fmt.Sprintf("%d×%d", w, h)
}

// slide turns one photo or video into something the site can preview and
// download. filename has no extension: the same item can be MP4, MP3 or JPG.
func (m publicMedia) slide(filename string) (models.Slide, bool) {
	cover := ""
	if len(m.ImageVersions2.Candidates) > 0 {
		cover = m.ImageVersions2.Candidates[0].URL // listed largest first
	}

	if len(m.VideoVersions) > 0 {
		out := models.Slide{
			Type:     "video",
			URL:      m.VideoVersions[0].URL,
			Thumb:    cover,
			Filename: filename,
			HasAudio: m.HasAudio == nil || *m.HasAudio,
		}
		video, audio := bestDashTracks(m.DashManifest)
		out.Resolution = sizeLabel(video.Width, video.Height)
		// The ready-made file stops at 720p. Anything larger comes as separate
		// video and audio, which the download endpoint joins.
		if min(video.Width, video.Height) > 720 && (audio.URL != "" || !out.HasAudio) {
			out.BestVideo, out.BestAudio = video.URL, audio.URL
		}
		return out, out.URL != ""
	}

	if cover == "" {
		return models.Slide{}, false
	}
	best := m.ImageVersions2.Candidates[0]
	resolution := sizeLabel(best.Width, best.Height)
	if resolution == "" {
		resolution = sizeLabel(m.OriginalWidth, m.OriginalHeight)
	}
	preview := m.DisplayURI
	if preview == "" {
		preview = cover
	}
	return models.Slide{Type: "image", URL: cover, Thumb: preview, Resolution: resolution, Filename: filename}, true
}

// slideOptions lists every download offered for one item, best first.
func slideOptions(sl models.Slide) []models.QualityOption {
	if sl.Type != "video" {
		return []models.QualityOption{{
			Label: "Original photo", Resolution: sl.Resolution, Format: "JPG", URL: sl.URL, Filename: sl.Filename + ".jpg",
		}}
	}
	var options []models.QualityOption
	standard := models.QualityOption{Label: "Video", Resolution: sl.Resolution, Format: "MP4", URL: sl.URL, Filename: sl.Filename + ".mp4"}
	if sl.BestVideo != "" {
		options = append(options, models.QualityOption{
			Label: "Best quality video", Resolution: sl.Resolution, Format: "MP4",
			URL: sl.BestVideo, AudioURL: sl.BestAudio, Filename: sl.Filename + "_best.mp4",
		})
		standard.Label, standard.Resolution = "Standard video, plays on every device", "Up to 720p"
	}
	options = append(options, standard)
	if sl.HasAudio {
		options = append(options, models.QualityOption{Label: "Audio only", Resolution: "320 kbps", Format: "MP3", URL: sl.URL, Filename: sl.Filename + ".mp3"})
	}
	if sl.Thumb != "" {
		options = append(options, models.QualityOption{Label: "Cover photo", Resolution: "Original", Format: "JPG", URL: sl.Thumb, Filename: sl.Filename + "_cover.jpg"})
	}
	return options
}

func buildSlides(items []publicMedia, name string) (slides []models.Slide, options []models.QualityOption) {
	for i, media := range items {
		filename := name
		if len(items) > 1 {
			filename += "_" + strconv.Itoa(i+1)
		}
		if sl, ok := media.slide(filename); ok {
			slides = append(slides, sl)
			options = append(options, slideOptions(sl)...)
		}
	}
	return
}

func countLabel(slides []models.Slide) string {
	photos, videos := 0, 0
	for _, sl := range slides {
		if sl.Type == "video" {
			videos++
		} else {
			photos++
		}
	}
	plural := func(n int, word string) string {
		if n == 1 {
			return "1 " + word
		}
		return fmt.Sprintf("%d %ss", n, word)
	}
	switch {
	case photos == 0:
		return plural(videos, "video")
	case videos == 0:
		return plural(photos, "photo")
	}
	return plural(photos, "photo") + ", " + plural(videos, "video")
}

// fetchPublicPost returns every photo and video in a post, reel or album.
func (s *ParserService) fetchPublicPost(shortcode string) (*models.MediaItem, string, error) {
	page, code, err := s.fetchPublicPage(fmt.Sprintf("https://www.instagram.com/p/%s/", shortcode))
	if err != nil {
		return nil, code, err
	}
	return parsePublicPost(page, shortcode)
}

func parsePublicPost(page, shortcode string) (*models.MediaItem, string, error) {
	var media struct {
		Post *publicPost `json:"if_not_gated_logged_out"`
	}
	ok, seen := decodeEmbedded(page, "xig_polaris_media", &media)
	if !ok {
		if seen {
			return nil, "ERR_DELETED", errors.New("This post is private or no longer exists.")
		}
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to read this Instagram post. Please try again later.")
	}
	if media.Post == nil {
		return nil, "ERR_PRIVATE", errors.New("Instagram only shows this post to signed-in users.")
	}

	post := *media.Post
	items := post.CarouselMedia
	if len(items) == 0 {
		items = []publicMedia{post.publicMedia}
	}
	handle := post.User.Username
	slides, options := buildSlides(items, fmt.Sprintf("%s_%s", handle, shortcode))
	if len(slides) == 0 {
		return nil, "ERR_UNAVAILABLE", errors.New("No photo or video found in this post.")
	}

	author := post.User.FullName
	if author == "" {
		author = handle
	}
	item := &models.MediaItem{
		ID:             "post-" + shortcode,
		Author:         author,
		AuthorAvatar:   post.User.ProfilePicURL,
		AuthorHandle:   handle,
		Likes:          "Public Post",
		Comments:       countLabel(slides),
		Slides:         slides,
		QualityOptions: options,
	}
	if post.LikeCount > 0 {
		item.Likes = fmt.Sprintf("%d Likes", post.LikeCount)
	}
	if post.Caption != nil {
		item.Caption = post.Caption.Text
	}
	if post.TakenAt > 0 {
		item.Date = time.Unix(post.TakenAt, 0).UTC().Format("2006-01-02")
	}
	switch {
	case len(slides) > 1:
		item.Type = "carousel"
		item.Title = fmt.Sprintf("Instagram album by @%s (%s)", handle, countLabel(slides))
	case slides[0].Type == "video":
		item.Type = "reel"
		item.Title = fmt.Sprintf("Instagram Reel by @%s", handle)
	default:
		item.Type = "photo"
		item.Title = fmt.Sprintf("Instagram Photo by @%s", handle)
	}
	return item, "", nil
}

func (s *ParserService) fetchPublicProfile(username string) (*publicUser, string, error) {
	if !reUsername.MatchString(username) {
		return nil, "ERR_INVALID_INPUT", errors.New("Please enter a valid Instagram username.")
	}
	page, code, err := s.fetchPublicPage(fmt.Sprintf("https://www.instagram.com/%s/", username))
	if code == "ERR_DELETED" {
		return nil, "ERR_USER_NOT_FOUND", fmt.Errorf("User '@%s' not found.", username)
	}
	if err != nil {
		return nil, code, err
	}
	var user publicUser
	ok, seen := decodeEmbedded(page, "xig_user_by_username", &user)
	if ok && user.Username != "" {
		return &user, "", nil
	}
	if seen {
		return nil, "ERR_USER_NOT_FOUND", fmt.Errorf("User '@%s' not found.", username)
	}
	return nil, "ERR_UNAVAILABLE", errors.New("Unable to read this Instagram profile. Please try again later.")
}

func (u *publicUser) displayName() string {
	if u.FullName != "" {
		return u.FullName
	}
	return u.Username
}

var (
	reOgImage     = regexp.MustCompile(`<meta property="og:image" content="([^"]+)"`)
	reServedAtMax = regexp.MustCompile(`[?&]stp=[^&]*_s(\d+)x(\d+)`)
)

// largestProfilePicture returns the biggest picture signed-out visitors are
// given. The account's story page shares a larger one than its profile page.
func (s *ParserService) largestProfilePicture(user *publicUser) (picture, resolution string) {
	picture = user.ProfilePicURL
	if page, _, err := s.fetchPublicPage(fmt.Sprintf("https://www.instagram.com/stories/%s/", user.Username)); err == nil {
		// "-19/" marks profile pictures, so a story cover is never used by mistake
		if m := reOgImage.FindStringSubmatch(page); m != nil && strings.Contains(m[1], "-19/") {
			picture = html.UnescapeString(m[1])
		}
	}
	if m := reServedAtMax.FindStringSubmatch(picture); m != nil {
		resolution = m[1] + "×" + m[2]
	}
	return picture, resolution
}

// hasActiveStory is true when the newest story is under 24 hours old.
func (u *publicUser) hasActiveStory() bool {
	return u.LatestReelMedia > 0 && time.Since(time.Unix(u.LatestReelMedia, 0)) < 24*time.Hour
}

// fetchPublicHighlight returns every photo and video in one highlight album.
func (s *ParserService) fetchPublicHighlight(id string) (*models.MediaItem, string, error) {
	page, code, err := s.fetchPublicPage(fmt.Sprintf("https://www.instagram.com/stories/highlights/%s/", id))
	if err != nil {
		return nil, code, err
	}
	return parsePublicHighlight(page, id)
}

func parsePublicHighlight(page, id string) (*models.MediaItem, string, error) {
	var data publicHighlight
	ok, seen := decodeEmbedded(page, "xdt_api__v1__feed__reels_media__connection", &data)
	if !ok && !seen {
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to read this highlight. Please try again later.")
	}
	if len(data.Edges) == 0 {
		return nil, "ERR_NO_HIGHLIGHTS", errors.New("This highlight is private or no longer exists.")
	}
	node := data.Edges[0].Node
	slides, options := buildSlides(node.Items, fmt.Sprintf("%s_highlight_%s", node.User.Username, id))
	if len(slides) == 0 {
		return nil, "ERR_NO_HIGHLIGHTS", errors.New("This highlight has no photos or videos.")
	}
	return &models.MediaItem{
		ID:             "highlight-" + id,
		Type:           "highlight",
		Author:         node.User.displayName(),
		AuthorAvatar:   node.User.ProfilePicURL,
		AuthorHandle:   node.User.Username,
		Title:          fmt.Sprintf("Highlight: %s (%s)", node.Title, countLabel(slides)),
		Likes:          "Highlight",
		Comments:       countLabel(slides),
		Slides:         slides,
		QualityOptions: options,
	}, "", nil
}
