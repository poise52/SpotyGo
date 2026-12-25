package service

import (
	"errors"
	"testing"
)

func TestLinksOpenThroughTheSystem(t *testing.T) {
	service := NewAuthService(nil)
	if service.OpenExternalURL("https://spotify.com") == nil {
		t.Fatal("a link was opened by nobody")
	}

	refused := errors.New("no browser")
	opened := ""
	service.SetURLOpener(func(url string) error { opened = url; return refused })
	if err := service.OpenExternalURL("https://spotify.com"); !errors.Is(err, refused) || opened != "https://spotify.com" {
		t.Fatalf("opened %q, %v", opened, err)
	}
	opened = ""
	for _, link := range []string{"", "file:///etc/passwd", "javascript:alert(1)", "spotify:track:a", "https:", "/Applications", "ht tp://a", "-a"} {
		if service.OpenExternalURL(link) == nil || opened != "" {
			t.Fatalf("%q was opened", link)
		}
	}
}
