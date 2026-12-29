// Package models defines data structures for media items
package models

type ExtractRequest struct {
	URL      string `json:"url"`
	Tool     string `json:"tool,omitempty"` // "all", "reels", "video", "photo", "story", "audio", "profile", "highlights"
	Username string `json:"username,omitempty"`
}

type Slide struct {
	Type       string `json:"type"` // "image" or "video"
	URL        string `json:"url"`
	Thumb      string `json:"thumb"`
	Resolution string `json:"resolution,omitempty"`
	Filename   string `json:"filename,omitempty"` // without extension
	HasAudio   bool   `json:"hasAudio,omitempty"`
	BestVideo  string `json:"bestVideo,omitempty"` // larger video without sound, joined with BestAudio on download
	BestAudio  string `json:"bestAudio,omitempty"`
}

type QualityOption struct {
	Label      string `json:"label"`
	Resolution string `json:"resolution"`
	Size       string `json:"size"`
	Format     string `json:"format"`
	URL        string `json:"url"`
	Badge      string `json:"badge,omitempty"`
	AudioURL   string `json:"audioUrl,omitempty"` // separate sound to join with URL
	Filename   string `json:"filename,omitempty"`
}

type HighlightItem struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	CoverPic string  `json:"coverPic"`
	Stories  []Slide `json:"stories,omitempty"`
}

type MediaItem struct {
	ID             string          `json:"id"`
	Type           string          `json:"type"` // "video", "reel", "photo", "story", "carousel", "audio", "profile", "highlight"
	Author         string          `json:"author"`
	AuthorAvatar   string          `json:"authorAvatar"`
	AuthorHandle   string          `json:"authorHandle"`
	Title          string          `json:"title"`
	Caption        string          `json:"caption,omitempty"`
	Likes          string          `json:"likes,omitempty"`
	Comments       string          `json:"comments,omitempty"`
	Duration       string          `json:"duration,omitempty"`
	Date           string          `json:"date,omitempty"`
	RedirectTo     string          `json:"redirectTo,omitempty"` // For auto-redirection e.g. "photo" or "reels"
	Slides         []Slide         `json:"slides,omitempty"`
	QualityOptions []QualityOption `json:"qualityOptions"`
	Highlights     []HighlightItem `json:"highlights,omitempty"`
}

type ExtractResponse struct {
	Success   bool       `json:"success"`
	ErrorCode string     `json:"errorCode,omitempty"` // "ERR_INVALID_URL", "ERR_PRIVATE", "ERR_DELETED", "ERR_RATE_LIMIT", "ERR_NO_STORY", "ERR_USER_NOT_FOUND", "ERR_UNSUPPORTED"
	Message   string     `json:"message,omitempty"`
	Media     *MediaItem `json:"media,omitempty"`
}

type HealthResponse struct {
	Status              string `json:"status"`
	Version             string `json:"version"`
	Service             string `json:"service"`
	Timestamp           string `json:"timestamp"`
	IGSessionConfigured bool   `json:"igSessionConfigured"` // true if Story/Highlights can use the session-based tray fetch, not just permalink scraping
}
