package services

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
)

// This file is the only place that uses the connected Instagram account. It
// reads stories and highlights, and callers must check that their owner is
// public before passing anything on.

var errAccount = errors.New("Stories and highlights are not working right now. Please try again later.")

type accountReel struct {
	Title string      `json:"title"`
	User  publicUser  `json:"user"`
	Items []storyItem `json:"items"`
}

type storyItem struct {
	publicMedia
	ID string `json:"id"` // "<media id>_<account id>"
}

// accountStories returns an account's current stories.
func (s *ParserService) accountStories(user *publicUser) (accountReel, error) {
	page := "https://www.instagram.com/stories/" + user.Username + "/"
	return s.accountReel(page, func(html string) accountReel {
		var data struct {
			Reels []accountReel `json:"reels_media"`
		}
		decodeEmbedded(html, "xdt_api__v1__feed__reels_media", &data)
		for _, reel := range data.Reels {
			if strings.EqualFold(reel.User.Username, user.Username) {
				return reel
			}
		}
		return accountReel{}
	})
}

func (s *ParserService) accountHighlight(id string) (accountReel, error) {
	page := "https://www.instagram.com/stories/highlights/" + id + "/"
	return s.accountReel(page, func(html string) accountReel {
		reel, _ := highlightOnPage(html)
		return reel
	})
}

// accountReel opens a page with the connected account and reads one reel from
// it. Results are kept for a while, so visitors opening the same story do not
// each cost the account a request.
func (s *ParserService) accountReel(pageURL string, read func(html string) accountReel) (accountReel, error) {
	if reel, ok := s.accountReels.get(pageURL); ok {
		return reel, nil
	}
	html, err := s.accountPage(pageURL)
	if err != nil {
		log.Printf("the connected Instagram account did not work: %v", err)
		return accountReel{}, err
	}
	reel := read(html)
	s.accountReels.put(pageURL, reel)
	return reel, nil
}

// AccountUsername asks Instagram which account is connected.
func (s *ParserService) AccountUsername() (string, error) {
	html, err := s.accountPage("https://www.instagram.com/accounts/edit/")
	return signedInAs(html), err
}

func (s *ParserService) accountPage(pageURL string) (string, error) {
	cookie := "sessionid=" + s.igSessionID
	if s.igCSRFToken != "" {
		cookie += "; csrftoken=" + s.igCSRFToken
	}
	if s.igDSUserID != "" {
		cookie += "; ds_user_id=" + s.igDSUserID
	}
	html, code, err := s.fetchPage(pageURL, cookie)
	if err != nil {
		return "", fmt.Errorf("%s: %w", code, err)
	}
	if signedInAs(html) == "" {
		return "", errors.New("Instagram no longer accepts this login, or wants the account to confirm itself")
	}
	return html, nil
}

// signedInAs returns the name of the account a page was opened with. Only the
// viewer's own details carry this larger picture field.
func signedInAs(html string) (username string) {
	visitEmbedded(html, "profile_pic_url_hd", func(viewer map[string]any) {
		if name, _ := viewer["username"].(string); name != "" {
			username = name
		}
	})
	return username
}

type reelCache struct {
	mu      sync.Mutex
	entries map[string]cachedReel
}

type cachedReel struct {
	reel    accountReel
	expires time.Time
}

const reelLifetime = 10 * time.Minute

func (c *reelCache) get(key string) (accountReel, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	return entry.reel, ok && time.Now().Before(entry.expires)
}

func (c *reelCache) put(key string, reel accountReel) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]cachedReel{}
	}
	now := time.Now()
	for k, entry := range c.entries {
		if now.After(entry.expires) {
			delete(c.entries, k)
		}
	}
	c.entries[key] = cachedReel{reel, now.Add(reelLifetime)}
}
