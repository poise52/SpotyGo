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
	if service.OpenExternalURL("") == nil || opened != "" {
		t.Fatal("an empty link was opened")
	}
}
