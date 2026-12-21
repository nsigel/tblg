package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	DefaultBaseURL = "https://api.tabelog.com"
	AppVersion     = "11.34.0"
)

type Client struct {
	baseURL   string
	http      *http.Client
	unique    string
	authToken string

	tokenOnce sync.Once
	token     string
	tokenErr  error
}

type Option func(*Client)

func WithAuthToken(token string) Option {
	return func(c *Client) { c.authToken = strings.TrimSpace(token) }
}

type Error struct {
	Status  int    `json:"status"`
	Type    string `json:"type,omitempty"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	if e.Type == "" {
		return fmt.Sprintf("tabelog API: %s (status %d)", e.Message, e.Status)
	}
	return fmt.Sprintf("tabelog API: %s: %s (status %d)", e.Type, e.Message, e.Status)
}

func NewClient(httpClient *http.Client, baseURL string, options ...Option) (*Client, error) {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	baseURL = strings.TrimRight(baseURL, "/")
	parsed, err := url.ParseRequestURI(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		if err == nil {
			err = errors.New("must be an absolute HTTP(S) URL")
		}
		return nil, fmt.Errorf("invalid base URL: %w", err)
	}
	client := &Client{baseURL: baseURL, http: httpClient, unique: newUUID()}
	for _, option := range options {
		option(client)
	}
	return client, nil
}

func (c *Client) Get(ctx context.Context, endpoint string, query url.Values) (json.RawMessage, error) {
	if err := c.ensureToken(ctx); err != nil {
		return nil, err
	}
	u := c.baseURL + "/tabelog_appli/" + strings.TrimLeft(endpoint, "/")
	if encoded := query.Encode(); encoded != "" {
		u += "?" + encoded
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	c.setHeaders(req)
	req.Header.Set("X-Tabelog-Secret-Token", c.token)
	return c.do(req)
}

func (c *Client) ensureToken(ctx context.Context) error {
	c.tokenOnce.Do(func() {
		form := url.Values{"code": {c.unique}}.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/tabelog_appli/secret_token/generate", strings.NewReader(form))
		if err != nil {
			c.tokenErr = err
			return
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		c.setHeaders(req)
		body, err := c.do(req)
		if err != nil {
			c.tokenErr = fmt.Errorf("create anonymous API session: %w", err)
			return
		}
		var response struct {
			Token string `json:"secret_token"`
		}
		if err := json.Unmarshal(body, &response); err != nil || response.Token == "" {
			c.tokenErr = errors.New("create anonymous API session: invalid response")
			return
		}
		c.token = response.Token
	})
	return c.tokenErr
}

func (c *Client) setHeaders(req *http.Request) {
	agent := "Tabelog Android/ver" + AppVersion
	req.Header.Set("User-Agent", agent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Tabelog-Appli-Version", agent)
	req.Header.Set("X-Tabelog-Appli-Unique-ID", c.unique)
	req.Header.Set("X-Tabelog-Locale", "ja_JP")
	req.Header.Set("X-Tabelog-OS-Version", "Android 16")
	req.Header.Set("X-Tabelog-Device-Model", "tblg-cli")
	req.Header.Set("X-Tabelog-Device-Size", "0 x 0")
	req.Header.Set("X-Tabelog-Device-Scale", "1")
	if c.authToken != "" {
		req.Header.Set("X-Tabelog-Auth-Token", c.authToken)
	} else {
		req.Header.Set("X-Tabelog-Logout-Status", "1")
	}
}

func (c *Client) do(req *http.Request) (json.RawMessage, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if !json.Valid(body) {
		return nil, fmt.Errorf("tabelog API returned HTTP %d with a non-JSON response", resp.StatusCode)
	}
	var envelope struct {
		Error *Error `json:"error"`
	}
	_ = json.Unmarshal(body, &envelope)
	if envelope.Error != nil {
		if envelope.Error.Status == 0 {
			envelope.Error.Status = resp.StatusCode
		}
		return nil, envelope.Error
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &Error{Status: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
	}
	return bytes.Clone(body), nil
}

func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}
