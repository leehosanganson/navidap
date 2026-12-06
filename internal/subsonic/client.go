package subsonic

import (
	"bufio"
	"bytes"
	"context"
	"crypto/md5" // Required by Subsonic token authentication, not used for file integrity.
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/leehosanganson/navidap/internal/syncer"
)

type Client struct {
	base               *url.URL
	username, password string
	http               *http.Client
}
type Playlist struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Count  int            `json:"songCount"`
	Tracks []syncer.Track `json:"entry"`
}
type envelope struct {
	Response struct {
		Status string `json:"status"`
		Error  struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Playlists *struct {
			Items []Playlist `json:"playlist"`
		} `json:"playlists"`
		Playlist *Playlist `json:"playlist"`
	} `json:"subsonic-response"`
}

func New(server, username, password string) (*Client, error) {
	base, err := url.Parse(server)
	if err != nil || base.Host == "" || (base.Scheme != "https" && base.Scheme != "http") || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return nil, errors.New("server must be an HTTP(S) URL without credentials, query, or fragment")
	}
	if username == "" || password == "" {
		return nil, errors.New("username and password are required")
	}
	return &Client{base: base, username: username, password: password, http: &http.Client{Timeout: 30 * time.Minute, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return errors.New("redirect refused; configure the final server URL")
	}}}, nil
}
func (c *Client) Source(playlistID string) string {
	return c.base.String() + "|" + url.QueryEscape(c.username) + "|" + url.QueryEscape(playlistID)
}
func (c *Client) request(ctx context.Context, endpoint, id string) (*http.Response, error) {
	var salt [16]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return nil, err
	}
	s := hex.EncodeToString(salt[:])
	token := md5.Sum([]byte(c.password + s))
	u := *c.base
	u.Path = strings.TrimRight(u.Path, "/") + "/rest/" + endpoint + ".view"
	u.RawPath = ""
	q := url.Values{"u": {c.username}, "t": {hex.EncodeToString(token[:])}, "s": {s}, "v": {"1.16.1"}, "c": {"navidap"}, "f": {"json"}}
	if id != "" {
		q.Set("id", id)
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errors.New("cannot construct API request")
	}
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s request failed (check server URL, network, and TLS)", endpoint)
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%s returned HTTP %d", endpoint, res.StatusCode)
	}
	return res, nil
}
func (c *Client) api(ctx context.Context, endpoint, id string) (envelope, error) {
	var e envelope
	res, err := c.request(ctx, endpoint, id)
	if err != nil {
		return e, err
	}
	defer res.Body.Close()
	if err = json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(&e); err != nil {
		return e, fmt.Errorf("%s returned invalid JSON", endpoint)
	}
	if e.Response.Status != "ok" {
		return e, fmt.Errorf("%s failed (Subsonic error %d); check credentials and permissions", endpoint, e.Response.Error.Code)
	}
	return e, nil
}
func (c *Client) Playlist(ctx context.Context, name, id string) (Playlist, error) {
	if id == "" {
		e, err := c.api(ctx, "getPlaylists", "")
		if err != nil {
			return Playlist{}, err
		}
		if e.Response.Playlists == nil {
			return Playlist{}, errors.New("server omitted playlists")
		}
		for _, p := range e.Response.Playlists.Items {
			if p.Name == name {
				if id != "" {
					return Playlist{}, errors.New("multiple playlists have this name; use --playlist-id")
				}
				id = p.ID
			}
		}
		if id == "" {
			return Playlist{}, fmt.Errorf("playlist %q not found", name)
		}
	}
	e, err := c.api(ctx, "getPlaylist", id)
	if err != nil {
		return Playlist{}, err
	}
	p := e.Response.Playlist
	if p == nil || p.ID != id || p.Count != len(p.Tracks) {
		return Playlist{}, errors.New("server returned an incomplete or mismatched playlist; refusing to sync")
	}
	return *p, nil
}
func (c *Client) Download(ctx context.Context, id string, w io.Writer) error {
	res, err := c.request(ctx, "download", id)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	media, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if strings.Contains(media, "xml") || strings.Contains(media, "json") || strings.HasPrefix(media, "text/") {
		return errors.New("server returned an error document instead of audio")
	}
	// Some proxies and servers label API error documents as binary data.
	body := bufio.NewReader(res.Body)
	prefix, peekErr := body.Peek(512)
	if peekErr != nil && peekErr != io.EOF && peekErr != bufio.ErrBufferFull {
		return errors.New("cannot inspect audio response")
	}
	prefix = bytes.TrimSpace(bytes.TrimPrefix(prefix, []byte{0xef, 0xbb, 0xbf}))
	if len(prefix) > 0 && (prefix[0] == '<' || prefix[0] == '{' || prefix[0] == '[') {
		return errors.New("server returned an error document instead of audio")
	}
	_, err = io.Copy(w, body)
	return err
}
