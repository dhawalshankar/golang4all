package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testOpportunitiesDeps(baseURL, key string) opportunitiesDeps {
	return opportunitiesDeps{
		apiKey:     func() string { return key },
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: 2 * time.Second},
		now:        func() time.Time { return time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC) },
		cache:      newOpportunitiesCache(),
	}
}

func TestOpportunitiesRejectsUnsupportedMethod(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/opportunities", nil)
	rec := httptest.NewRecorder()

	opportunitiesHandlerWithDeps(rec, req, testOpportunitiesDeps("http://invalid.example", "secret"))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestOpportunitiesValidatesQueryParams(t *testing.T) {
	for _, raw := range []string{
		"type=unknown",
		"type=jobs&type=hackathons",
		"q=a&q=b",
		"q=%FF",
		"q=%00",
		"q=" + strings.Repeat("x", maxOpportunityQueryBytes+1),
	} {
		t.Run(raw, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/opportunities?"+raw, nil)
			rec := httptest.NewRecorder()

			opportunitiesHandlerWithDeps(rec, req, testOpportunitiesDeps("http://invalid.example", "secret"))

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
		})
	}
}

func TestParseOpportunitiesOptions(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    opportunitiesOptions
		wantErr bool
	}{
		{name: "defaults", want: opportunitiesOptions{kind: "all"}},
		{name: "empty defaults", raw: "type=&q=+++  ", want: opportunitiesOptions{kind: "all"}},
		{name: "normalized type and search", raw: "type=+JoBs+&q=+Go+developer+", want: opportunitiesOptions{kind: "jobs", query: "Go developer"}},
		{name: "hackathons", raw: "type=hackathons", want: opportunitiesOptions{kind: "hackathons"}},
		{name: "conferences and unicode", raw: "type=conferences&q=" + url.QueryEscape("दिल्ली"), want: opportunitiesOptions{kind: "conferences", query: "दिल्ली"}},
		{name: "explicit all", raw: "type=all&q=Go", want: opportunitiesOptions{kind: "all", query: "Go"}},
		{name: "byte limit", raw: "q=" + url.QueryEscape(strings.Repeat("é", 50)), want: opportunitiesOptions{kind: "all", query: strings.Repeat("é", 50)}},
		{name: "over byte limit", raw: "q=" + url.QueryEscape(strings.Repeat("é", 51)), wantErr: true},
		{name: "duplicate type", raw: "type=jobs&type=jobs", wantErr: true},
		{name: "duplicate empty query", raw: "q=&q=", wantErr: true},
		{name: "unknown type", raw: "type=jobs123", wantErr: true},
		{name: "unknown parameter", raw: "query=Go", wantErr: true},
		{name: "invalid escape", raw: "q=%zz", wantErr: true},
		{name: "invalid utf8", raw: "q=%FF", wantErr: true},
		{name: "nul", raw: "q=%00", wantErr: true},
		{name: "control in query", raw: "q=Go%0Adeveloper", wantErr: true},
		{name: "control in type", raw: "type=jobs%09", wantErr: true},
		{name: "raw query limit", raw: "q=" + strings.Repeat("+", maxOpportunityRawQueryBytes), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseOpportunitiesOptions(tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr = %v", err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Fatalf("options = %+v, want %+v", got, tt.want)
			}
			if tt.wantErr {
				req := httptest.NewRequest(http.MethodGet, "/api/opportunities", nil)
				req.URL.RawQuery = tt.raw
				rec := httptest.NewRecorder()
				deps := testOpportunitiesDeps("", "")
				deps.apiKey = func() string {
					t.Fatal("invalid query must be rejected before checking configuration")
					return ""
				}
				opportunitiesHandlerWithDeps(rec, req, deps)
				if rec.Code != http.StatusBadRequest {
					t.Fatalf("status = %d, want 400", rec.Code)
				}
			}
		})
	}
}

func TestOpportunitiesFailsClosedWithoutAPIKey(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/opportunities", nil)
	rec := httptest.NewRecorder()

	opportunitiesHandlerWithDeps(rec, req, testOpportunitiesDeps("http://invalid.example", ""))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	var payload OpportunitiesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if payload.Configured {
		t.Fatal("expected configured=false when SERPAPI_KEY is unset")
	}
	if payload.Jobs == nil || payload.Hackathons == nil || payload.Conferences == nil {
		t.Fatal("expected empty arrays instead of null")
	}
}

func TestOpportunitiesFetchesFiltersUnsafeURLsAndCaches(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if got := r.URL.Query().Get("api_key"); got != "test-serp-key" {
			t.Errorf("unexpected api_key: %q", got)
		}
		if got := r.URL.Query().Get("gl"); got != "in" {
			t.Errorf("expected gl=in, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("engine") {
		case "google_jobs":
			json.NewEncoder(w).Encode(map[string]any{
				"jobs_results": []map[string]any{
					{
						"title":        "Backend Go Engineer",
						"company_name": "Acme India",
						"location":     "Bengaluru, India",
						"via":          "via LinkedIn",
						"detected_extensions": map[string]any{
							"posted_at": "2 days ago",
						},
						"apply_options": []map[string]string{
							{"title": "LinkedIn", "link": "javascript:alert(1)"},
							{"title": "Company Site", "link": "https://careers.example.com/go-engineer"},
						},
					},
					{
						"title":        "Unsafe Job",
						"company_name": "Bad Corp",
						"apply_options": []map[string]string{
							{"title": "Bad", "link": "data:text/html,hi"},
						},
					},
				},
			})
		case "google_events":
			q := r.URL.Query().Get("q")
			if strings.Contains(q, "hackathon") {
				json.NewEncoder(w).Encode(map[string]any{
					"events_results": []map[string]any{
						{
							"title":       "India Go Hackathon",
							"date":        map[string]string{"when": "Sat, Jan 24"},
							"address":     []string{"New Delhi", "India"},
							"description": "Build Go systems in 24 hours.",
							"link":        "https://events.example.com/go-hack",
						},
					},
				})
			} else {
				json.NewEncoder(w).Encode(map[string]any{
					"events_results": []map[string]any{
						{
							"title":       "GopherConf India",
							"date":        map[string]string{"start_date": "Mar 14"},
							"address":     []string{"Bengaluru", "India"},
							"description": "Annual Go conference.",
							"link":        "https://conf.example.com/gopherconf",
						},
					},
				})
			}
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	deps := testOpportunitiesDeps(server.URL, "test-serp-key")

	// First request hits upstream 3 times (jobs + hackathons + conferences).
	req := httptest.NewRequest(http.MethodGet, "/api/opportunities?q=Delhi", nil)
	rec := httptest.NewRecorder()
	opportunitiesHandlerWithDeps(rec, req, deps)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "test-serp-key") {
		t.Fatal("API key must never appear in response")
	}
	const wantCacheControl = "public, s-maxage=3600, stale-while-revalidate=86400"
	if got := rec.Header().Get("Cache-Control"); got != wantCacheControl {
		t.Fatalf("Cache-Control = %q, want %q for a complete response", got, wantCacheControl)
	}

	var payload OpportunitiesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if !payload.Configured || payload.Cached {
		t.Fatalf("unexpected flags: configured=%v cached=%v", payload.Configured, payload.Cached)
	}
	if len(payload.Jobs) != 1 || payload.Jobs[0].URL != "https://careers.example.com/go-engineer" {
		t.Fatalf("unexpected jobs: %+v", payload.Jobs)
	}
	if len(payload.Hackathons) != 1 || payload.Hackathons[0].Title != "India Go Hackathon" {
		t.Fatalf("unexpected hackathons: %+v", payload.Hackathons)
	}
	if len(payload.Conferences) != 1 || payload.Conferences[0].Title != "GopherConf India" {
		t.Fatalf("unexpected conferences: %+v", payload.Conferences)
	}
	if got := calls.Load(); got != 3 {
		t.Fatalf("expected 3 upstream calls, got %d", got)
	}

	// Second request with different case should hit the cache.
	req2 := httptest.NewRequest(http.MethodGet, "/api/opportunities?q=delhi", nil)
	rec2 := httptest.NewRecorder()
	opportunitiesHandlerWithDeps(rec2, req2, deps)

	if rec2.Code != http.StatusOK {
		t.Fatalf("cached status = %d, want 200", rec2.Code)
	}
	var cachedPayload OpportunitiesResponse
	if err := json.Unmarshal(rec2.Body.Bytes(), &cachedPayload); err != nil {
		t.Fatalf("invalid cached JSON: %v", err)
	}
	if !cachedPayload.Cached {
		t.Fatal("expected second request to return cached=true")
	}
	if got := calls.Load(); got != 3 {
		t.Fatalf("expected cache hit without new upstream calls, got %d", got)
	}
}

func TestOpportunitiesPartialFailureAndNoKeyLeak(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("engine") == "google_jobs" {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte("raw upstream secret error test-serp-key"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"events_results": []map[string]any{
				{
					"title":   "Go Meetup & Conf",
					"date":    map[string]string{"when": "Next Saturday"},
					"address": []string{"Kanpur", "India"},
					"link":    "https://example.com/go-event",
				},
			},
		})
	}))
	defer server.Close()

	req := httptest.NewRequest(http.MethodGet, "/api/opportunities", nil)
	rec := httptest.NewRecorder()
	opportunitiesHandlerWithDeps(rec, req, testOpportunitiesDeps(server.URL, "test-serp-key"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 for partial success; body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want %q for a partial response", got, "no-store")
	}
	if strings.Contains(rec.Body.String(), "test-serp-key") || strings.Contains(rec.Body.String(), "raw upstream") {
		t.Fatalf("response leaked internal error: %s", rec.Body.String())
	}
	var payload OpportunitiesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(payload.Warnings) != 1 {
		t.Fatalf("expected 1 warning, got %+v", payload.Warnings)
	}
	if len(payload.Hackathons) != 1 || len(payload.Conferences) != 1 {
		t.Fatalf("expected events to succeed, got hackathons=%d conferences=%d", len(payload.Hackathons), len(payload.Conferences))
	}
}

func TestOpportunitiesAllUpstreamFailureReturns502(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("boom secret-key"))
	}))
	defer server.Close()

	req := httptest.NewRequest(http.MethodGet, "/api/opportunities?type=jobs", nil)
	rec := httptest.NewRecorder()
	opportunitiesHandlerWithDeps(rec, req, testOpportunitiesDeps(server.URL, "secret-key"))

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadGateway)
	}
	if strings.Contains(rec.Body.String(), "secret-key") || strings.Contains(rec.Body.String(), "boom") {
		t.Fatalf("response leaked internal error: %s", rec.Body.String())
	}
}
