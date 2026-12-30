package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"snapsave-backend/models"
)

type storyReply struct {
	Reels map[string]struct {
		Items []storyItem `json:"items"`
	} `json:"reels"`
}

type storyItem struct {
	publicMedia
	ID string `json:"id"` // "<media id>_<account id>"
}

// ParseStory needs a session on the server: Instagram shows signed-out
// visitors a sign-up page in place of the story. Visitors never sign in.
func (s *ParserService) ParseStory(input string) (*models.MediaItem, string, error) {
	if s.classifyURL(input) == linkHighlight {
		return withRedirect("highlights")(s.ParseHighlights(input))
	}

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
	if !user.hasActiveStory() {
		return nil, "ERR_NO_STORY", fmt.Errorf("@%s has no active story right now.", user.Username)
	}
	if !s.HasIGSession() {
		message := fmt.Sprintf("@%s has a story right now, but story downloads are not available yet.", user.Username)
		if len(user.Highlights.Edges) > 0 {
			message += " You can download this account's highlights from the Highlights tab."
		}
		return nil, "ERR_UNAVAILABLE", errors.New(message)
	}

	body, status, err := s.igAuthedGet("https://i.instagram.com/api/v1/feed/reels_media/?reel_ids=" + user.PK)
	if err != nil || status != http.StatusOK {
		// Usually means the server's account was signed out or blocked
		log.Printf("story request failed: status %d, error %v", status, err)
		return nil, "ERR_UNAVAILABLE", errors.New("Story downloads are not working right now. Please try again later.")
	}
	return parseStories(body, user, mediaID)
}

// parseStories puts the linked story first when mediaID is set.
func parseStories(body []byte, user *publicUser, mediaID string) (*models.MediaItem, string, error) {
	var reply storyReply
	if err := json.Unmarshal(body, &reply); err != nil {
		log.Printf("unexpected story reply: %v", err)
		return nil, "ERR_UNAVAILABLE", errors.New("Story downloads are not working right now. Please try again later.")
	}
	var first, rest []publicMedia
	for _, item := range reply.Reels[user.PK].Items {
		if id, _, _ := strings.Cut(item.ID, "_"); mediaID != "" && id == mediaID {
			first = append(first, item.publicMedia)
		} else {
			rest = append(rest, item.publicMedia)
		}
	}
	slides, options := buildSlides(append(first, rest...), user.Username+"_story")
	if len(slides) == 0 {
		return nil, "ERR_NO_STORY", fmt.Errorf("@%s has no active story right now.", user.Username)
	}
	return &models.MediaItem{
		ID:             "story-" + user.Username,
		Type:           "story",
		Author:         user.displayName(),
		AuthorAvatar:   user.ProfilePicURL,
		AuthorHandle:   user.Username,
		Title:          fmt.Sprintf("Stories by @%s (%s)", user.Username, countLabel(slides)),
		Likes:          "Story",
		Comments:       countLabel(slides),
		Slides:         slides,
		QualityOptions: options,
	}, "", nil
}
