package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

// Client talks to a Reframe server with an API key.
type Client struct {
	base *url.URL
	key  string
	// HTTP never follows redirects, so the key only goes to the address that was given.
	HTTP *http.Client
}

// StatusError is an answer from the server that was not a success.
type StatusError struct {
	Code    int
	Message string
}

func (e *StatusError) Error() string {
	if e.Code >= 300 && e.Code < 400 {
		return "the server redirected the request; give its final address"
	}
	return fmt.Sprintf("the server answered %d: %s", e.Code, e.Message)
}

// Status is the HTTP status behind an error, or 0 when there was no answer.
func Status(err error) int {
	var e *StatusError
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}

// NewClient checks the address. A path is kept, for a server behind a proxy on a sub-path.
func NewClient(server, key string) (*Client, error) {
	u, err := url.Parse(server)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("the server address must look like https://reframe.example.com")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("the server address cannot contain a user name, query or fragment")
	}
	if key == "" {
		return nil, errors.New("no API key")
	}
	return &Client{base: u, key: key, HTTP: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// Insecure reports plain HTTP to another machine, where the key can be read on the way.
func (c *Client) Insecure() bool {
	if c.base.Scheme != "http" {
		return false
	}
	host := c.base.Hostname()
	ip := net.ParseIP(host)
	return !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback())
}

// Request builds a request for a path under /api/v1.
func (c *Client) Request(ctx context.Context, method, path string, query url.Values, body io.Reader) (*http.Request, error) {
	u := c.base.JoinPath("api/v1", path)
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	return req, nil
}

// Send performs a request. Anything but a 2xx answer is a *StatusError.
func (c *Client) Send(req *http.Request) (*http.Response, error) {
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return res, nil
	}
	defer res.Body.Close()
	var body struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&body)
	if body.Error == "" {
		body.Error = http.StatusText(res.StatusCode)
	}
	return nil, &StatusError{Code: res.StatusCode, Message: Printable(body.Error)}
}

// JSON sends and receives JSON, and gives up after a minute. into is left alone on a 204.
func (c *Client) JSON(ctx context.Context, method, path string, query url.Values, body, into any) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		r = bytes.NewReader(b)
	}
	req, err := c.Request(ctx, method, path, query, r)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.Send(req)
	if err != nil {
		return Status(err), err
	}
	defer res.Body.Close()
	if into != nil && res.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(into); err != nil {
			return res.StatusCode, fmt.Errorf("unexpected answer from the server: %w", err)
		}
	}
	return res.StatusCode, nil
}

// Printable strips control characters, so text from elsewhere cannot drive a terminal.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s)
}
