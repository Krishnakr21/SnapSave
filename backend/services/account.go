package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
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

// accountReel returns one account's stories (its number) or one highlight
// ("highlight:<id>").
func (s *ParserService) accountReel(reelID string) (accountReel, error) {
	body, err := s.accountGet("https://i.instagram.com/api/v1/feed/reels_media/?reel_ids=" + reelID)
	if err != nil {
		return accountReel{}, err
	}
	var reply struct {
		Reels map[string]accountReel `json:"reels"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		log.Printf("unexpected reply for a story or highlight: %v", err)
		return accountReel{}, err
	}
	return reply.Reels[reelID], nil
}

// AccountUsername asks Instagram which account is connected.
func (s *ParserService) AccountUsername() (string, error) {
	id, _, _ := strings.Cut(strings.ReplaceAll(s.igSessionID, "%3A", ":"), ":")
	if !reDigitsOnly.MatchString(id) {
		return "", errors.New("this does not look like an Instagram sessionid")
	}
	body, err := s.accountGet("https://i.instagram.com/api/v1/users/" + id + "/info/")
	if err != nil {
		return "", err
	}
	var reply struct {
		User publicUser `json:"user"`
	}
	if err := json.Unmarshal(body, &reply); err != nil || reply.User.Username == "" {
		return "", errors.New("Instagram did not say which account this is")
	}
	return reply.User.Username, nil
}

func (s *ParserService) accountGet(url string) ([]byte, error) {
	if body, ok := s.accountReplies.get(url); ok {
		return body, nil
	}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", publicUserAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Origin", "https://www.instagram.com")
	req.Header.Set("X-IG-App-ID", "936619743392459")
	cookie := "sessionid=" + s.igSessionID
	if s.igCSRFToken != "" {
		req.Header.Set("X-CSRFToken", s.igCSRFToken)
		cookie += "; csrftoken=" + s.igCSRFToken
	}
	if s.igDSUserID != "" {
		cookie += "; ds_user_id=" + s.igDSUserID
	}
	req.Header.Set("Cookie", cookie)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPageBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK || !json.Valid(body) {
		// Usually means the account was signed out, blocked or asked to confirm itself
		log.Printf("the connected Instagram account was refused: status %d", resp.StatusCode)
		return nil, fmt.Errorf("Instagram refused the connected account (status %d)", resp.StatusCode)
	}
	s.accountReplies.put(url, body)
	return body, nil
}

// replyCache keeps replies for a few minutes, so visitors opening the same
// story do not each cost the account a request.
type replyCache struct {
	mu      sync.Mutex
	entries map[string]cachedReply
}

type cachedReply struct {
	body    []byte
	expires time.Time
}

const replyLifetime = 10 * time.Minute

func (c *replyCache) get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	return entry.body, ok && time.Now().Before(entry.expires)
}

func (c *replyCache) put(key string, body []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]cachedReply{}
	}
	now := time.Now()
	for k, entry := range c.entries {
		if now.After(entry.expires) {
			delete(c.entries, k)
		}
	}
	c.entries[key] = cachedReply{body, now.Add(replyLifetime)}
}
