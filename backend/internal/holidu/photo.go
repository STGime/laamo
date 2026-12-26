package holidu

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"
)

// DefaultPhotoURL is where Holidu keeps the homes' photos.
const DefaultPhotoURL = "https://img.holidu.com"

// maxPhotoBytes: a photo in the size we ask for is far smaller.
const maxPhotoBytes = 4 << 20

// ErrNoPhoto: there is no such photo (any more).
var ErrNoPhoto = errors.New("holidu: no such photo")

var (
	photoIDRe  = regexp.MustCompile(`^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	photoURLRe = regexp.MustCompile(`^https://img\.holidu\.com/images/([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})/[a-z]+\.jpg$`)
)

// PhotoID is the id of the home's main photo, or "". Only the id travels
// through the app, so nobody can have our server fetch another address.
func (o Offer) PhotoID() string {
	if m := photoURLRe.FindStringSubmatch(o.Image); m != nil {
		return m[1]
	}
	return ""
}

// Photos fetches homes' photos (JPEG), so Holidu sees our server and not
// the people looking at them. The zero value is ready to use.
type Photos struct {
	URL  string
	HTTP *http.Client
}

var photoHTTP = &http.Client{
	Timeout: 15 * time.Second,
	// Stay on Holidu's image server.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Photo returns the photo with this id.
func (p Photos) Photo(ctx context.Context, id string) ([]byte, error) {
	if !photoIDRe.MatchString(id) {
		return nil, ErrNoPhoto
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cmp.Or(p.URL, DefaultPhotoURL)+"/images/"+id+"/l.jpg", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "image/jpeg")
	req.Header.Set("User-Agent", userAgent)
	res, err := cmp.Or(p.HTTP, photoHTTP).Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBusy, err)
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return nil, ErrNoPhoto
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%w: photo: %s", ErrBusy, res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxPhotoBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBusy, err)
	}
	if len(data) > maxPhotoBytes || !bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}) {
		return nil, ErrNoPhoto // too big, or not a JPEG
	}
	return data, nil
}
