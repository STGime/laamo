package holidu

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const photoID = "85f36b57-7d80-4433-9d92-67858cb55775"

func TestPhotoID(t *testing.T) {
	for link, want := range map[string]string{
		"https://img.holidu.com/images/" + photoID + "/l.jpg":              photoID,
		"https://img.holidu.com.evil.com/images/" + photoID + "/l.jpg":     "",
		"https://evil.com/?https://img.holidu.com/images/" + photoID + "/": "",
		"http://img.holidu.com/images/" + photoID + "/l.jpg":               "",
		"https://img.holidu.com/images/../secret/l.jpg":                    "",
		"": "",
	} {
		if got := (Offer{Image: link}).PhotoID(); got != want {
			t.Errorf("%q: %q", link, got)
		}
	}
}

func TestPhoto(t *testing.T) {
	status, body, asked := 200, "\xff\xd8\xff picture", ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path
		if status == http.StatusFound {
			w.Header().Set("Location", "/elsewhere")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	p, ctx := Photos{URL: srv.URL}, context.Background()
	if b, err := p.Photo(ctx, photoID); err != nil || string(b) != body || asked != "/images/"+photoID+"/l.jpg" {
		t.Fatalf("%q %v (%s)", b, err, asked)
	}
	asked = ""
	for _, id := range []string{"", "../x", photoID + "/../../x", strings.ToUpper(photoID)} {
		if _, err := p.Photo(ctx, id); !errors.Is(err, ErrNoPhoto) || asked != "" {
			t.Errorf("%q: %v (%s)", id, err, asked)
		}
	}
	for _, b := range []string{"<html>", "", "\xff\xd8\xff" + strings.Repeat("x", maxPhotoBytes)} {
		body = b
		if _, err := p.Photo(ctx, photoID); !errors.Is(err, ErrNoPhoto) {
			t.Errorf("%d bytes: %v", len(b), err)
		}
	}
	for s, want := range map[int]error{404: ErrNoPhoto, 500: ErrBusy, 302: ErrBusy} {
		status = s
		if _, err := p.Photo(ctx, photoID); !errors.Is(err, want) || asked == "/elsewhere" {
			t.Errorf("%d: %v (%s)", s, err, asked)
		}
	}
}
