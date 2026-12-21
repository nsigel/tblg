package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
)

func TestGetCreatesOneSessionAndSendsHeaders(t *testing.T) {
	var tokens atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Tabelog-Appli-Version") != "Tabelog Android/ver"+AppVersion {
			t.Errorf("missing app version header")
		}
		if got := r.Header.Get("X-Tabelog-Logout-Status"); got != "1" {
			t.Errorf("logout status header = %q", got)
		}
		switch r.URL.Path {
		case "/tabelog_appli/secret_token/generate":
			tokens.Add(1)
			if r.Method != http.MethodPost {
				t.Errorf("token method = %s", r.Method)
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"secret_token": "test-token"})
		case "/tabelog_appli/restaurant/search":
			if got := r.Header.Get("X-Tabelog-Secret-Token"); got != "test-token" {
				t.Errorf("token header = %q", got)
			}
			if got := r.URL.Query().Get("free_keyword"); got != "寿司" {
				t.Errorf("free_keyword = %q", got)
			}
			_, _ = w.Write([]byte(`{"restaurant_list":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.Client(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := client.Get(context.Background(), "restaurant/search", url.Values{"free_keyword": {"寿司"}}); err != nil {
			t.Fatal(err)
		}
	}
	if got := tokens.Load(); got != 1 {
		t.Fatalf("token requests = %d, want 1", got)
	}
}

func TestGetSendsAuthTokenWithoutLogoutStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Tabelog-Auth-Token"); got != "account-token" {
			t.Errorf("auth token header = %q", got)
		}
		if got := r.Header.Get("X-Tabelog-Logout-Status"); got != "" {
			t.Errorf("logout status header = %q", got)
		}
		if r.URL.Path == "/tabelog_appli/secret_token/generate" {
			_, _ = w.Write([]byte(`{"secret_token":"session-token"}`))
			return
		}
		_, _ = w.Write([]byte(`{"restaurant_list":[]}`))
	}))
	defer server.Close()
	client, err := NewClient(server.Client(), server.URL, WithAuthToken(" account-token "))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Get(context.Background(), "restaurant/search", nil); err != nil {
		t.Fatal(err)
	}
}

func TestAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tabelog_appli/secret_token/generate" {
			_, _ = w.Write([]byte(`{"secret_token":"x"}`))
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"status":400,"type":"common","message":"bad"}}`))
	}))
	defer server.Close()
	client, _ := NewClient(server.Client(), server.URL)
	_, err := client.Get(context.Background(), "bad", nil)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Status != 400 || apiErr.Message != "bad" {
		t.Fatalf("error = %#v", err)
	}
}

func TestNewClientRejectsNonAbsoluteHTTPURL(t *testing.T) {
	for _, baseURL := range []string{"/relative", "http://", "ftp://example.com"} {
		if _, err := NewClient(nil, baseURL); err == nil {
			t.Errorf("NewClient(%q) succeeded", baseURL)
		}
	}
}
