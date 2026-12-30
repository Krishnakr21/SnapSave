package services

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"snapsave-backend/models"
)

type fakeInstagram func(*http.Request) (status int, body string)

func (f fakeInstagram) RoundTrip(r *http.Request) (*http.Response, error) {
	status, body := f(r)
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
}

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
	item, _, err := openHighlight(t, "", false, page(t, `{"xdt_api__v1__feed__reels_media__connection":{"edges":[{"node":{"title":"Moon","user":{"username":"nasa"},"items":[
		{"media_type":1,"image_versions2":{"candidates":[{"url":"https://i/1","width":1024,"height":1820}]}},
		{"media_type":2,"has_audio":true,"image_versions2":{"candidates":[{"url":"https://i/2"}]},"video_versions":[{"url":"https://v/2"}]}]}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(item.Slides) != 2 || item.Slides[0].Resolution != "1024×1820" || !strings.Contains(item.Title, "Moon") {
		t.Errorf("got %+v", item)
	}
}

// openHighlight fetches highlight 123, whose owner is private when private is set.
func openHighlight(t *testing.T, session string, private bool, publicPage string) (*models.MediaItem, string, error) {
	t.Helper()
	full := page(t, `{`+viewer+`,"xdt_api__v1__feed__reels_media__connection":{"edges":[{"node":{"title":"Trip","user":{"pk":42,"username":"nasa"},"items":[
		{"id":"1_42","media_type":1,"image_versions2":{"candidates":[{"url":"https://i/1","width":1080,"height":1920}]}}]}}]}}`)
	s := &ParserService{igSessionID: session, client: &http.Client{Transport: fakeInstagram(func(r *http.Request) (int, string) {
		highlight := strings.Contains(r.URL.Path, "/highlights/")
		switch {
		case r.Header.Get("Cookie") != "":
			if session == "" || !highlight {
				t.Errorf("the account was used to open %s", r.URL)
			}
			return 200, full
		case highlight:
			return 200, publicPage
		}
		return 200, profilePage(t, private, time.Now())
	})}}
	return s.fetchHighlight("123")
}

func TestHighlightHeldBackByInstagram(t *testing.T) {
	heldBack := page(t, `{"xdt_api__v1__feed__reels_media__connection":{"edges":[]}}`)

	if _, code, err := openHighlight(t, "", false, heldBack); code != "ERR_UNAVAILABLE" || !strings.Contains(err.Error(), "signed-in") {
		t.Errorf("without an account: got %q, %v", code, err)
	}
	item, _, err := openHighlight(t, "test", false, heldBack)
	if err != nil {
		t.Fatal(err)
	}
	if len(item.Slides) != 1 || !strings.Contains(item.Title, "Trip") || item.AuthorHandle != "nasa" {
		t.Errorf("with an account: got %+v", item)
	}
	if _, code, _ := openHighlight(t, "test", true, heldBack); code != "ERR_PRIVATE" {
		t.Errorf("private owner: got %q, want ERR_PRIVATE", code)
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

func profilePage(t *testing.T, private bool, newest time.Time) string {
	return page(t, fmt.Sprintf(`{"xig_user_by_username":{"pk":"42","username":"nasa","is_private":%t,"latest_reel_media":%d}}`, private, newest.Unix()))
}

const viewer = `"viewer":{"data":{"username":"site_account","profile_pic_url_hd":"https://i/me"}}`

func TestStories(t *testing.T) {
	stories := page(t, `{`+viewer+`,"xdt_api__v1__feed__reels_media":{"reels_media":[{"user":{"pk":"42","username":"nasa"},"items":[
		{"id":"1_42","media_type":1,"original_width":1080,"original_height":1920,"image_versions2":{"candidates":[{"url":"https://i/1","width":1080,"height":1920}]}},
		{"id":"2_42","media_type":2,"has_audio":true,"image_versions2":{"candidates":[{"url":"https://i/2"}]},"video_versions":[{"url":"https://v/2"}]}]}]}}`)
	signedOut := page(t, `{"viewer":null}`)

	accountUses := 0
	service := func(session string, private bool, newest time.Time, accountPage string) *ParserService {
		return &ParserService{igSessionID: session, client: &http.Client{Transport: fakeInstagram(func(r *http.Request) (int, string) {
			if r.Header.Get("Cookie") != "" {
				accountUses++
				if r.URL.Path != "/stories/nasa/" {
					t.Errorf("the account was used to open %s", r.URL)
				}
				return 200, accountPage
			}
			return 200, profilePage(t, private, newest)
		})}}
	}
	now := time.Now()

	s := service("test", false, now, stories)
	for range 2 {
		item, _, err := s.ParseStory("https://www.instagram.com/stories/nasa/2/")
		if err != nil {
			t.Fatal(err)
		}
		if len(item.Slides) != 2 || item.Slides[0].URL != "https://v/2" || !item.Slides[0].HasAudio || item.Slides[1].Resolution != "1080×1920" {
			t.Errorf("linked story should come first: %+v", item.Slides)
		}
	}
	if accountUses != 1 {
		t.Errorf("opening one story twice used the account %d times, want 1", accountUses)
	}

	accountUses = 0
	for name, tc := range map[string]struct {
		s    *ParserService
		code string
	}{
		"private account": {service("test", true, now, stories), "ERR_PRIVATE"},
		"nothing active":  {service("test", false, now.Add(-25*time.Hour), stories), "ERR_NO_STORY"},
		"no account":      {service("", false, now, stories), "ERR_UNAVAILABLE"},
	} {
		if _, code, err := tc.s.ParseStory("nasa"); err == nil || code != tc.code {
			t.Errorf("%s: got %q, %v; want %s", name, code, err, tc.code)
		}
	}
	if accountUses != 0 {
		t.Errorf("the account was used %d times when it should not be", accountUses)
	}
	if _, code, _ := service("test", false, now, signedOut).ParseStory("nasa"); code != "ERR_UNAVAILABLE" {
		t.Errorf("signed-out account: got %q", code)
	}
}

func TestSamePicture(t *testing.T) {
	draw := func(size int, value func(x, y float64) uint8) image.Image {
		img := image.NewGray(image.Rect(0, 0, size, size))
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				img.SetGray(x, y, color.Gray{Y: value(float64(x)/float64(size), float64(y)/float64(size))})
			}
		}
		return img
	}
	across := func(x, y float64) uint8 { return uint8(x * 255) }
	down := func(x, y float64) uint8 { return uint8(y * 255) }
	if !samePicture(draw(240, across), draw(640, across)) {
		t.Error("two sizes of one picture should match")
	}
	if samePicture(draw(240, across), draw(640, down)) {
		t.Error("different pictures should not match")
	}
}

func TestThreadsPictureBelongsToTheUser(t *testing.T) {
	got := threadsPictureURL(page(t, `{"users":[
		{"username":"someone","hd_profile_pic_versions":[{"width":1080,"url":"https://i/wrong"}]},
		{"username":"NASA","hd_profile_pic_versions":[{"width":320,"url":"https://i/320"},{"width":640,"url":"https://i/640"}]},
		{"username":"nasa","hd_profile_pic_versions":null}]}`), "nasa")
	if got != "https://i/640" {
		t.Errorf("got %q", got)
	}
}
