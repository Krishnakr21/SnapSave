package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestDirectDownloadRejectsOtherHosts(t *testing.T) {
	reached := false
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true }))
	defer internal.Close()

	for _, target := range []string{
		internal.URL,
		"https://example.com/video.mp4",
		"http://scontent.cdninstagram.com/a.jpg",
		"https://cdninstagram.com.example.com/a.jpg",
		"https://scontent.cdninstagram.com@127.0.0.1/a.jpg",
		"https://scontent.cdninstagram.com:8443/a.jpg",
		"file:///etc/passwd",
	} {
		for _, name := range []string{"a.mp4", "a.mp3"} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest("GET", "/api/v1/download?filename="+name+"&url="+url.QueryEscape(target), nil)
			(&MediaHandler{}).DirectDownload(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("%s as %s: got status %d, want 400", target, name, rec.Code)
			}

			rec = httptest.NewRecorder()
			req = httptest.NewRequest("GET", "/api/v1/download?filename="+name+"&url="+url.QueryEscape("https://scontent.cdninstagram.com/a.mp4")+"&audio="+url.QueryEscape(target), nil)
			(&MediaHandler{}).DirectDownload(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("audio %s as %s: got status %d, want 400", target, name, rec.Code)
			}
		}
	}
	if reached {
		t.Error("the internal server was contacted")
	}
}

func TestIsAllowedMediaURL(t *testing.T) {
	for _, raw := range []string{
		"https://scontent.cdninstagram.com/v/a.jpg?x=1",
		"https://instagram.fpat3-3.fna.fbcdn.net/v/a.mp4",
	} {
		u, _ := url.Parse(raw)
		if !isAllowedMediaURL(u) {
			t.Errorf("%s should be allowed", raw)
		}
	}
}

func TestPreviewRejectsOtherHosts(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/download?inline=1&url="+url.QueryEscape("http://127.0.0.1:1/x"), nil)
	(&MediaHandler{}).DirectDownload(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want 400", rec.Code)
	}
}
