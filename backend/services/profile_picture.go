package services

import (
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
)

var reOgImage = regexp.MustCompile(`<meta property="og:image" content="([^"]+)"`)

type picture struct {
	URL   string
	Image image.Image
}

// largestProfilePicture returns the biggest copy of an account's picture that
// signed-out visitors can get. Instagram itself stops at 240px. Threads, which
// shares accounts with Instagram, shows up to 640px, but people can use a
// different picture there, so it is only used when both show the same image.
func (s *ParserService) largestProfilePicture(user *publicUser) (pictureURL, resolution string) {
	var instagram, threads picture
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); instagram, _ = s.instagramPicture(user) }()
	go func() { defer wg.Done(); threads, _ = s.threadsPicture(user.Username) }()
	wg.Wait()

	best := instagram
	if instagram.Image == nil {
		return user.ProfilePicURL, ""
	}
	if threads.Image != nil && threads.Image.Bounds().Dx() > instagram.Image.Bounds().Dx() && samePicture(instagram.Image, threads.Image) {
		best = threads
	}
	size := best.Image.Bounds()
	return best.URL, sizeLabel(size.Dx(), size.Dy())
}

// instagramPicture uses the account's story page, which shares a larger copy
// than the profile page does.
func (s *ParserService) instagramPicture(user *publicUser) (picture, error) {
	page, _, err := s.fetchPublicPage(fmt.Sprintf("https://www.instagram.com/stories/%s/", user.Username))
	if err == nil {
		// "-19/" marks profile pictures, so a story cover is never used by mistake
		if m := reOgImage.FindStringSubmatch(page); m != nil && strings.Contains(m[1], "-19/") {
			if p, err := s.loadPicture(html.UnescapeString(m[1])); err == nil {
				return p, nil
			}
		}
	}
	return s.loadPicture(user.ProfilePicURL)
}

func (s *ParserService) threadsPicture(username string) (picture, error) {
	page, _, err := s.fetchPublicPage("https://www.threads.com/@" + username)
	if err != nil {
		return picture{}, err
	}
	pictureURL := threadsPictureURL(page, username)
	if pictureURL == "" {
		return picture{}, errors.New("no Threads picture")
	}
	return s.loadPicture(pictureURL)
}

// threadsPictureURL finds the largest picture belonging to username. Other
// people can appear on the same page, so the name must match.
func threadsPictureURL(page, username string) string {
	best, bestWidth := "", 0.0
	visitEmbedded(page, "hd_profile_pic_versions", func(node map[string]any) {
		name, _ := node["username"].(string)
		versions, _ := node["hd_profile_pic_versions"].([]any)
		if !strings.EqualFold(name, username) {
			return
		}
		for _, v := range versions {
			version, _ := v.(map[string]any)
			link, _ := version["url"].(string)
			width, _ := version["width"].(float64)
			if link != "" && width > bestWidth {
				best, bestWidth = link, width
			}
		}
	})
	return best
}

func (s *ParserService) loadPicture(pictureURL string) (picture, error) {
	resp, err := s.client.Get(pictureURL)
	if err != nil {
		return picture{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return picture{}, fmt.Errorf("picture returned status %d", resp.StatusCode)
	}
	decoded, _, err := image.Decode(io.LimitReader(resp.Body, maxPageBytes))
	if err != nil {
		return picture{}, err
	}
	return picture{URL: pictureURL, Image: decoded}, nil
}

// samePicture compares small grey copies of two images. Across 12 accounts,
// two sizes of one picture differed by under 0.2 out of 255, and pictures of
// different people by 31 or more.
func samePicture(a, b image.Image) bool {
	const maxDifference = 4.0
	x, y := greyThumbnail(a), greyThumbnail(b)
	total := 0.0
	for i := range x {
		total += max(x[i]-y[i], y[i]-x[i])
	}
	return total/float64(len(x)) <= maxDifference
}

func greyThumbnail(img image.Image) (out [256]float64) {
	const side = 16
	var count [side * side]float64
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			cell := (y-bounds.Min.Y)*side/bounds.Dy()*side + (x-bounds.Min.X)*side/bounds.Dx()
			out[cell] += (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 257
			count[cell]++
		}
	}
	for i := range out {
		if count[i] > 0 {
			out[i] /= count[i]
		}
	}
	return out
}
