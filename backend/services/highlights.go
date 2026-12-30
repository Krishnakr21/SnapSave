package services

import (
	"errors"
	"fmt"

	"snapsave-backend/models"
)

// fetchHighlight returns every photo and video in one highlight album.
// Instagram's public page has them for verified accounts only; the rest need
// the server's connected account.
func (s *ParserService) fetchHighlight(id string) (*models.MediaItem, string, error) {
	page, code, err := s.fetchPublicPage(fmt.Sprintf("https://www.instagram.com/stories/highlights/%s/", id))
	if err != nil {
		return nil, code, err
	}

	reel, seen := publicHighlight(page)
	if len(reel.Items) > 0 {
		return buildHighlight(reel, id)
	}
	if !seen {
		return nil, "ERR_UNAVAILABLE", errors.New("Unable to read this highlight. Please try again later.")
	}
	if !s.HasIGSession() {
		return nil, "ERR_UNAVAILABLE", errors.New("Instagram only shows this highlight to signed-in accounts, so this site cannot open it yet.")
	}

	reel, err = s.accountReel("highlight:" + id)
	if err != nil {
		return nil, "ERR_UNAVAILABLE", errAccount
	}
	if len(reel.Items) == 0 {
		return nil, "ERR_NO_HIGHLIGHTS", errors.New("This highlight is private or no longer exists.")
	}
	// The connected account may follow private accounts. Their highlights must
	// never be passed on, so the owner has to be public to everyone.
	owner, code, err := s.fetchPublicProfile(reel.User.Username)
	if err != nil {
		return nil, code, err
	}
	if owner.IsPrivate {
		return nil, "ERR_PRIVATE", errors.New("Highlights cannot be viewed for private accounts.")
	}
	reel.User = *owner
	return buildHighlight(reel, id)
}

// publicHighlight reads an album from Instagram's page. seen is true when the
// page is a highlight page, even if its contents were held back.
func publicHighlight(page string) (reel accountReel, seen bool) {
	var data struct {
		Edges []struct {
			Node accountReel `json:"node"`
		} `json:"edges"`
	}
	_, seen = decodeEmbedded(page, "xdt_api__v1__feed__reels_media__connection", &data)
	if len(data.Edges) > 0 {
		reel = data.Edges[0].Node
	}
	return reel, seen
}

func buildHighlight(reel accountReel, id string) (*models.MediaItem, string, error) {
	items := make([]publicMedia, len(reel.Items))
	for i, item := range reel.Items {
		items[i] = item.publicMedia
	}
	slides, options := buildSlides(items, fmt.Sprintf("%s_highlight_%s", reel.User.Username, id))
	if len(slides) == 0 {
		return nil, "ERR_NO_HIGHLIGHTS", errors.New("This highlight has no photos or videos.")
	}
	return &models.MediaItem{
		ID:             "highlight-" + id,
		Type:           "highlight",
		Author:         reel.User.displayName(),
		AuthorAvatar:   reel.User.ProfilePicURL,
		AuthorHandle:   reel.User.Username,
		Title:          fmt.Sprintf("Highlight: %s (%s)", reel.Title, countLabel(slides)),
		Likes:          "Highlight",
		Comments:       countLabel(slides),
		Slides:         slides,
		QualityOptions: options,
	}, "", nil
}
