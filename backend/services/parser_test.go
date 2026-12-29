package services

import "testing"

func TestNormalizeInstagramURL(t *testing.T) {
	allowed := map[string]string{
		"https://www.instagram.com/reel/CDUMkliABpa/": "https://www.instagram.com/reel/CDUMkliABpa/",
		"http://instagram.com/p/aye83DjauH/":          "https://instagram.com/p/aye83DjauH/",
		"  www.instagram.com/tv/abc/  ":               "https://www.instagram.com/tv/abc/",
	}
	for in, want := range allowed {
		if got, ok := normalizeInstagramURL(in); !ok || got != want {
			t.Errorf("normalizeInstagramURL(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}

	rejected := []string{
		"",
		"--batch-file=/etc/passwd",
		"--config-locations=/tmp/instagram.com/reel/abc",
		"https://example.com/instagram.com/reel/abc",
		"https://instagram.com.example.com/reel/abc",
		"https://notinstagram.com/reel/abc",
		"https://instagram.com@example.com/reel/abc",
		"https://www.instagram.com:8080/reel/abc",
		"file:///instagram.com/reel/abc",
	}
	for _, in := range rejected {
		if got, ok := normalizeInstagramURL(in); ok {
			t.Errorf("normalizeInstagramURL(%q) = %q; want it rejected", in, got)
		}
	}
}
