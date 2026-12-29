package services

import (
	"errors"
	"fmt"

	"snapsave-backend/models"
)

// ParseAllInOne detects what was pasted and says which tool it belongs to.
func (s *ParserService) ParseAllInOne(input string) (*models.MediaItem, string, error) {
	switch s.classifyURL(input) {
	case linkUsername, linkProfile:
		return withRedirect("profile")(s.ParseProfile(input))
	case linkStory:
		return withRedirect("story")(s.ParseStory(input))
	case linkHighlight:
		return withRedirect("highlights")(s.ParseHighlights(input))
	case linkReel, linkTV, linkPost:
		item, code, err := s.lookupPost(input)
		if item != nil {
			item.RedirectTo = postTool(item)
		}
		return item, code, err
	default:
		return nil, "ERR_INVALID_URL", errors.New("Invalid Instagram URL.")
	}
}

func withRedirect(tool string) func(*models.MediaItem, string, error) (*models.MediaItem, string, error) {
	return func(item *models.MediaItem, code string, err error) (*models.MediaItem, string, error) {
		if item != nil {
			item.RedirectTo = tool
		}
		return item, code, err
	}
}

func postTool(item *models.MediaItem) string {
	if item.Type == "reel" {
		return "reels"
	}
	return "photo"
}

// lookupPost returns everything in a post, whichever tool it was pasted into.
func (s *ParserService) lookupPost(rawURL string) (*models.MediaItem, string, error) {
	link, ok := normalizeInstagramURL(rawURL)
	if !ok {
		return nil, "ERR_INVALID_URL", errors.New("Invalid Instagram URL.")
	}
	if reAudioPage.MatchString(link) {
		return nil, "ERR_INVALID_URL", errors.New("Sound pages are not supported. Paste the link of a reel that uses the sound.")
	}
	shortcode := s.ExtractShortcode(link)
	if shortcode == "" {
		return nil, "ERR_INVALID_URL", errors.New("Please paste the link of an Instagram post or reel.")
	}

	item, code, err := s.fetchPublicPost(shortcode)
	if code == "ERR_UNAVAILABLE" {
		// Instagram may have changed its page. yt-dlp is updated often and
		// can still get single videos.
		if backup, _, backupErr := s.extractWithYtDlp(link); backupErr == nil {
			return backup, "", nil
		}
	}
	return item, code, err
}

// ParseVideoPost serves the Reels and Video tools. A post without a video is
// still shown, under the Post tool.
func (s *ParserService) ParseVideoPost(rawURL string) (*models.MediaItem, string, error) {
	item, code, err := s.lookupPost(rawURL)
	if item != nil && item.Type != "reel" {
		item.RedirectTo = "photo"
	}
	return item, code, err
}

func (s *ParserService) ParsePhoto(rawURL string) (*models.MediaItem, string, error) {
	item, code, err := s.lookupPost(rawURL)
	if item != nil && item.Type == "reel" {
		item.RedirectTo = "reels"
	}
	return item, code, err
}

// ParseAudio keeps only the parts of a post that have sound.
func (s *ParserService) ParseAudio(rawURL string) (*models.MediaItem, string, error) {
	item, code, err := s.lookupPost(rawURL)
	if err != nil {
		return nil, code, err
	}

	var slides []models.Slide
	for _, sl := range item.Slides {
		if sl.Type == "video" && sl.HasAudio {
			slides = append(slides, sl)
		}
	}
	var options []models.QualityOption
	for _, option := range item.QualityOptions {
		if option.Format == "MP3" {
			options = append(options, option)
		}
	}
	if len(slides) == 0 || len(options) == 0 {
		return nil, "ERR_NO_AUDIO", errors.New("This post has no sound to download.")
	}
	item.Slides, item.QualityOptions = slides, options
	if len(slides) == 1 {
		item.Type = "audio"
	}
	item.Title = fmt.Sprintf("Instagram MP3 Audio by @%s", item.AuthorHandle)
	return item, "", nil
}

func (s *ParserService) ParseProfile(input string) (*models.MediaItem, string, error) {
	user, code, err := s.fetchPublicProfile(s.extractUsername(input))
	if err != nil {
		return nil, code, err
	}
	if user.ProfilePicURL == "" {
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to retrieve profile picture.")
	}

	followers, visibility := "Public Account", "Public Account"
	if user.FollowerCount > 0 {
		followers = fmt.Sprintf("%d Followers", user.FollowerCount)
	}
	if user.IsPrivate {
		visibility = "Private Account"
	}
	picture, resolution := s.largestProfilePicture(user)
	return &models.MediaItem{
		ID:           "profile-" + user.Username,
		Type:         "profile",
		Author:       user.displayName(),
		AuthorAvatar: user.ProfilePicURL,
		AuthorHandle: user.Username,
		Title:        fmt.Sprintf("Instagram Profile Picture for @%s", user.Username),
		Likes:        followers,
		Comments:     visibility,
		QualityOptions: []models.QualityOption{{
			Label: "Profile picture", Resolution: resolution, Format: "JPG",
			URL: picture, Filename: user.Username + "_profile.jpg",
		}},
		Slides: []models.Slide{{Type: "image", URL: picture, Thumb: picture, Resolution: resolution}},
	}, "", nil
}

// ParseStory needs a session on the server: Instagram shows signed-out
// visitors a sign-up page in place of the story. Visitors never sign in.
func (s *ParserService) ParseStory(input string) (*models.MediaItem, string, error) {
	username, mediaID := s.extractStoryParts(input)
	user, code, err := s.fetchPublicProfile(username)
	if err != nil {
		return nil, code, err
	}
	// Checked first so the server's account can never expose a private story
	// that it happens to be allowed to see.
	if user.IsPrivate {
		return nil, "ERR_PRIVATE", errors.New("Stories cannot be viewed for private accounts.")
	}
	if mediaID == "" && !user.hasActiveStory() {
		return nil, "ERR_NO_STORY", fmt.Errorf("@%s has no active story right now.", user.Username)
	}
	if !s.HasIGSession() {
		return nil, "ERR_UNAVAILABLE", errors.New("Story downloads are not available yet. Highlights from this account can be downloaded.")
	}
	if reDigitsOnly.MatchString(mediaID) {
		if item, _, err := s.fetchStoryByMediaID(user, mediaID); err == nil {
			return item, "", nil
		}
	}
	return s.fetchUserStoriesAuthed(user, mediaID)
}

// ParseHighlights opens one album from its link, or lists an account's albums.
func (s *ParserService) ParseHighlights(input string) (*models.MediaItem, string, error) {
	if s.classifyURL(input) == linkHighlight {
		id := s.extractHighlightID(input)
		if !reDigitsOnly.MatchString(id) {
			return nil, "ERR_INVALID_URL", errors.New("Invalid Instagram highlight link.")
		}
		return s.fetchPublicHighlight(id)
	}

	user, code, err := s.fetchPublicProfile(s.extractUsername(input))
	if err != nil {
		return nil, code, err
	}
	if user.IsPrivate {
		return nil, "ERR_PRIVATE", errors.New("Highlights cannot be viewed for private accounts.")
	}
	var albums []models.HighlightItem
	for _, edge := range user.Highlights.Edges {
		if reDigitsOnly.MatchString(edge.Node.ID) {
			albums = append(albums, models.HighlightItem{ID: edge.Node.ID, Title: edge.Node.Title, CoverPic: edge.Node.Cover})
		}
	}
	if len(albums) == 0 {
		return nil, "ERR_NO_HIGHLIGHTS", fmt.Errorf("@%s has no public highlights.", user.Username)
	}
	return &models.MediaItem{
		ID:             "highlights-" + user.Username,
		Type:           "highlight",
		Author:         user.displayName(),
		AuthorAvatar:   user.ProfilePicURL,
		AuthorHandle:   user.Username,
		Title:          fmt.Sprintf("Instagram Highlights by @%s", user.Username),
		Likes:          "Highlights",
		Comments:       fmt.Sprintf("%d albums", len(albums)),
		QualityOptions: []models.QualityOption{},
		Highlights:     albums,
	}, "", nil
}
