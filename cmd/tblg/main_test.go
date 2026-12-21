package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/nsigel/tblg/internal/api"
)

func TestOneID(t *testing.T) {
	for input, want := range map[string]string{
		"13182612": "13182612",
		"https://tabelog.com/tokyo/A1314/A131403/13182612/":           "13182612",
		"https://s.tabelog.com/tokyo/A1314/A131403/13182612/dtlmenu/": "13182612",
	} {
		got, err := oneID([]string{input})
		if err != nil || got != want {
			t.Errorf("oneID(%q) = %q, %v", input, got, err)
		}
	}
}

func TestBudgetValue(t *testing.T) {
	if got, err := budgetValue(8000); err != nil || got != "yen8000" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := budgetValue(7500); err == nil {
		t.Fatal("expected invalid budget")
	}
}

func TestSubcommandHelpSucceeds(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run(context.Background(), []string{"search", "-h"}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if stderr.Len() == 0 {
		t.Fatal("expected flag help")
	}
}

func TestSearchAcceptsZeroCoordinates(t *testing.T) {
	var query url.Values
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tabelog_appli/secret_token/generate" {
			_, _ = io.WriteString(w, `{"secret_token":"test"}`)
			return
		}
		query = r.URL.Query()
		_, _ = io.WriteString(w, `{"restaurant_list":[]}`)
	})

	if _, err := search(context.Background(), client, []string{"--lat", "0", "--lon", "0", "--radius", "3", "寿司"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if query.Get("latitude") != "0" || query.Get("longitude") != "0" || query.Get("range") != "3" {
		t.Fatalf("coordinate query = %v", query)
	}
}

func TestSearchRejectsUnsupportedAndInvalidOptions(t *testing.T) {
	client, err := api.NewClient(nil, "http://127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{
		"unsupported sort":    {"--sort", "bogus", "寿司"},
		"partial coordinates": {"--lat", "35", "寿司"},
		"invalid latitude":    {"--lat", "91", "--lon", "0", "--radius", "3", "寿司"},
		"mixed locations":     {"--area", "東京", "--lat", "35", "--lon", "139", "--radius", "3", "寿司"},
		"reversed budget":     {"--meal", "dinner", "--min-budget", "8000", "--max-budget", "3000", "寿司"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := search(context.Background(), client, args, io.Discard); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestSearchScoreSortUsesAndVerifiesServerRanking(t *testing.T) {
	var query url.Values
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tabelog_appli/secret_token/generate" {
			_, _ = io.WriteString(w, `{"secret_token":"test"}`)
			return
		}
		query = r.URL.Query()
		_, _ = io.WriteString(w, `{"searched_condition":{"sort_mode":"totalRanking"},"restaurant_list":[{"total_score":4.5},{"total_score":4.4}]}`)
	})

	if _, err := search(context.Background(), client, []string{"--sort", "score", "寿司"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if query.Get("sort_mode") != "totalRanking" || query.Get("change_sort_flg") != "1" {
		t.Fatalf("score sort query = %v", query)
	}
}

func TestSearchScoreSortRejectsSilentFallback(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tabelog_appli/secret_token/generate" {
			_, _ = io.WriteString(w, `{"secret_token":"test"}`)
			return
		}
		_, _ = io.WriteString(w, `{"searched_condition":{"sort_mode":"defaultMode"},"restaurant_list":[]}`)
	})

	if _, err := search(context.Background(), client, []string{"--sort", "score", "寿司"}, io.Discard); err == nil {
		t.Fatal("expected fallback rejection")
	}
}

func TestItemTypeFiltersTheRelevantCollection(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tabelog_appli/secret_token/generate" {
			_, _ = io.WriteString(w, `{"secret_token":"test"}`)
			return
		}
		_, _ = io.WriteString(w, `{
			"menu_list":[{"menu_type":"food","name":"rice"},{"menu_type":"drink","name":"tea"},{"menu_type":"lunch","name":"set"}],
			"plan_list":[{"name":"course"}]
		}`)
	})

	for typeName, want := range map[string]struct{ menus, plans int }{
		"food":   {1, 0},
		"lunch":  {1, 0},
		"course": {0, 1},
	} {
		t.Run(typeName, func(t *testing.T) {
			raw, err := items(context.Background(), client, []string{"--type", typeName, "13182612"}, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Menus []any `json:"menu_list"`
				Plans []any `json:"plan_list"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if len(got.Menus) != want.menus || len(got.Plans) != want.plans {
				t.Fatalf("menus=%d plans=%d, want %d and %d", len(got.Menus), len(got.Plans), want.menus, want.plans)
			}
		})
	}
}

func testClient(t *testing.T, handler http.HandlerFunc) *api.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := api.NewClient(server.Client(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return client
}
