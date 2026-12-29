package services

import (
	"encoding/json"
	"strings"
	"testing"
)

func page(t *testing.T, data string) string {
	t.Helper()
	if !json.Valid([]byte(data)) {
		t.Fatal("test data is not valid JSON")
	}
	return `<html><script type="application/json" data-sjs>{"other":1}</script><script type="application/json"  data-content-len="9" data-sjs>{"require":[[{"__bbox":{"result":{"data":` + data + `}}}]]}</script></html>`
}

const dash1080 = `<MPD xmlns=\"urn:mpeg:dash:schema:mpd:2011\"><Period><AdaptationSet contentType=\"video\"><Representation width=\"720\" height=\"1280\" bandwidth=\"9\"><BaseURL>https://v/720?a=1&amp;b=2</BaseURL></Representation><Representation width=\"1080\" height=\"1920\" bandwidth=\"5\"><BaseURL>https://v/1080?a=1&amp;b=2</BaseURL></Representation></AdaptationSet><AdaptationSet contentType=\"audio\"><Representation bandwidth=\"1\"><BaseURL>https://v/sound</BaseURL></Representation></AdaptationSet></Period></MPD>`

func TestAlbumReturnsEveryItemAtFullSize(t *testing.T) {
	item, _, err := parsePublicPost(page(t, `{"xig_polaris_media":{"if_not_gated_logged_out":{"media_type":8,"user":{"username":"nasa","full_name":"NASA"},"carousel_media":[
		{"media_type":1,"original_width":1440,"original_height":1770,"display_uri":"https://i/small","image_versions2":{"candidates":[{"url":"https://i/full"},{"url":"https://i/mid"}]}},
		{"media_type":2,"has_audio":true,"video_dash_manifest":"`+dash1080+`","image_versions2":{"candidates":[{"url":"https://i/cover","width":1080,"height":1920}]},"video_versions":[{"url":"https://v/standard"}]},
		{"media_type":2,"has_audio":false,"image_versions2":{"candidates":[]},"video_versions":[{"url":"https://v/silent"}]}
	]}}}`), "ABC")
	if err != nil {
		t.Fatal(err)
	}
	if item.Type != "carousel" || len(item.Slides) != 3 || item.Comments != "1 photo, 2 videos" {
		t.Fatalf("got type %q, %d slides, %q", item.Type, len(item.Slides), item.Comments)
	}
	photo, video, silent := item.Slides[0], item.Slides[1], item.Slides[2]
	if photo.URL != "https://i/full" || photo.Thumb != "https://i/small" || photo.Resolution != "1440×1770" || photo.Filename != "nasa_ABC_1" {
		t.Errorf("photo: %+v", photo)
	}
	if video.BestVideo != "https://v/1080?a=1&b=2" || video.BestAudio != "https://v/sound" || video.URL != "https://v/standard" || !video.HasAudio || video.Resolution != "1080×1920" {
		t.Errorf("video: %+v", video)
	}
	if silent.HasAudio || silent.BestVideo != "" {
		t.Errorf("silent video: %+v", silent)
	}
	mp3 := 0
	for _, o := range item.QualityOptions {
		if o.Format == "MP3" {
			mp3++
		}
	}
	if mp3 != 1 {
		t.Errorf("got %d MP3 options, want 1", mp3)
	}
}

func TestPostErrors(t *testing.T) {
	for name, tc := range map[string]struct{ page, code string }{
		"deleted or private": {page(t, `{"xig_polaris_media":null}`), "ERR_DELETED"},
		"signed-in only":     {page(t, `{"xig_polaris_media":{"if_not_gated_logged_out":null}}`), "ERR_PRIVATE"},
		"page changed":       {page(t, `{"something_else":{}}`), "ERR_UNAVAILABLE"},
	} {
		if item, code, err := parsePublicPost(tc.page, "ABC"); item != nil || err == nil || code != tc.code {
			t.Errorf("%s: got %v, %q, %v; want %s", name, item, code, err, tc.code)
		}
	}
}

func TestHighlight(t *testing.T) {
	item, _, err := parsePublicHighlight(page(t, `{"xdt_api__v1__feed__reels_media__connection":{"edges":[{"node":{"title":"Moon","user":{"username":"nasa"},"items":[
		{"media_type":1,"image_versions2":{"candidates":[{"url":"https://i/1","width":1024,"height":1820}]}},
		{"media_type":2,"has_audio":true,"image_versions2":{"candidates":[{"url":"https://i/2"}]},"video_versions":[{"url":"https://v/2"}]}]}}]}}`), "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(item.Slides) != 2 || item.Slides[0].Resolution != "1024×1820" || !strings.Contains(item.Title, "Moon") {
		t.Errorf("got %+v", item)
	}
	if _, code, err := parsePublicHighlight(page(t, `{"xdt_api__v1__feed__reels_media__connection":{"edges":[]}}`), "123"); err == nil || code != "ERR_NO_HIGHLIGHTS" {
		t.Errorf("empty highlight: got %q, %v", code, err)
	}
}

func TestRejectsBadInputWithoutARequest(t *testing.T) {
	s := &ParserService{} // no HTTP client: any request would panic
	for _, in := range []string{"http://127.0.0.1/?instagram.com/s/!!", "https://evil.example/instagram.com/stories/highlights/123x/"} {
		if _, code, err := s.ParseHighlights(in); err == nil || code == "" {
			t.Errorf("ParseHighlights(%q) was accepted", in)
		}
	}
	if _, code, _ := s.fetchPublicProfile("../accounts/login"); code != "ERR_INVALID_INPUT" {
		t.Errorf("bad username: got %q", code)
	}
}

func TestNotFoundPage(t *testing.T) {
	if !isNotFoundPage(`{"pageID":"httpErrorPage"}`) || isNotFoundPage(`{"pageID":"postPage","x":"httpErrorPage"}`) {
		t.Error("missing pages are not told apart from real ones")
	}
}
