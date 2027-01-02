// /api/opportunities — public, cached Go jobs, hackathons, and conferences across India via SerpApi.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	serpAPIBaseURL              = "https://serpapi.com/search.json"
	serpAPITimeout              = 8 * time.Second
	maxUpstreamResponseBytes    = 2 << 20 // 2 MiB
	maxOpportunityQueryBytes    = 100
	maxOpportunityRawQueryBytes = 1024
	maxItemsPerCategory         = 12
	maxDescriptionRunes         = 240
	opportunitiesCacheTTL       = 6 * time.Hour
	maxCacheEntries             = 64
)

type JobItem struct {
	Title    string `json:"title"`
	Company  string `json:"company"`
	Location string `json:"location"`
	PostedAt string `json:"postedAt,omitempty"`
	Source   string `json:"source,omitempty"`
	URL      string `json:"url"`
}

type EventItem struct {
	Title       string `json:"title"`
	Date        string `json:"date"`
	Location    string `json:"location"`
	Description string `json:"description,omitempty"`
	URL         string `json:"url"`
}

type OpportunitiesResponse struct {
	Configured  bool        `json:"configured"`
	Jobs        []JobItem   `json:"jobs"`
	Hackathons  []EventItem `json:"hackathons"`
	Conferences []EventItem `json:"conferences"`
	Warnings    []string    `json:"warnings,omitempty"`
	FetchedAt   time.Time   `json:"fetchedAt"`
	Cached      bool        `json:"cached"`
}

type opportunitiesOptions struct {
	kind  string
	query string
}

type cachedOpportunities struct {
	expiresAt time.Time
	payload   OpportunitiesResponse
}

type opportunitiesCache struct {
	mu      sync.Mutex
	entries map[string]cachedOpportunities
}

func newOpportunitiesCache() *opportunitiesCache {
	return &opportunitiesCache{entries: make(map[string]cachedOpportunities)}
}

func (c *opportunitiesCache) get(key string, now time.Time) (OpportunitiesResponse, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok || !now.Before(entry.expiresAt) {
		if ok {
			delete(c.entries, key)
		}
		return OpportunitiesResponse{}, false
	}
	resp := entry.payload
	resp.Cached = true
	return resp, true
}

func (c *opportunitiesCache) set(key string, resp OpportunitiesResponse, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= maxCacheEntries {
		for k, v := range c.entries {
			if !now.Before(v.expiresAt) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= maxCacheEntries {
			// Clear the small bounded map rather than letting it grow unboundedly.
			clear(c.entries)
		}
	}
	c.entries[key] = cachedOpportunities{
		expiresAt: now.Add(opportunitiesCacheTTL),
		payload:   resp,
	}
}

type opportunitiesDeps struct {
	apiKey     func() string
	baseURL    string
	httpClient *http.Client
	now        func() time.Time
	cache      *opportunitiesCache
}

var defaultOpportunitiesDeps = opportunitiesDeps{
	apiKey:     func() string { return strings.TrimSpace(os.Getenv("SERPAPI_KEY")) },
	baseURL:    serpAPIBaseURL,
	httpClient: &http.Client{Timeout: serpAPITimeout},
	now:        time.Now,
	cache:      newOpportunitiesCache(),
}

// OpportunitiesHandler is the Vercel serverless entry point for GET /api/opportunities.
func OpportunitiesHandler(w http.ResponseWriter, r *http.Request) {
	opportunitiesHandlerWithDeps(w, r, defaultOpportunitiesDeps)
}

func opportunitiesHandlerWithDeps(w http.ResponseWriter, r *http.Request, deps opportunitiesDeps) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(map[string]string{"error": "Method not allowed"})
		return
	}

	opts, err := parseOpportunitiesOptions(r.URL.RawQuery)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	apiKey := deps.apiKey()
	if apiKey == "" {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]any{
			"error":       "Live opportunities feed is not configured",
			"configured":  false,
			"jobs":        []JobItem{},
			"hackathons":  []EventItem{},
			"conferences": []EventItem{},
		})
		return
	}

	now := deps.now().UTC()
	cacheKey := opts.kind + "|" + strings.ToLower(opts.query)
	if cached, ok := deps.cache.get(cacheKey, now); ok {
		w.Header().Set("Cache-Control", "public, s-maxage=3600, stale-while-revalidate=86400")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(cached)
		return
	}

	resp := OpportunitiesResponse{
		Configured:  true,
		Jobs:        []JobItem{},
		Hackathons:  []EventItem{},
		Conferences: []EventItem{},
		FetchedAt:   now,
	}

	type fetchResult struct {
		name        string
		jobs        []JobItem
		hackathons  []EventItem
		conferences []EventItem
		err         error
	}

	wantJobs := opts.kind == "all" || opts.kind == "jobs"
	wantHackathons := opts.kind == "all" || opts.kind == "hackathons"
	wantConferences := opts.kind == "all" || opts.kind == "conferences"

	total := 0
	if wantJobs {
		total++
	}
	if wantHackathons {
		total++
	}
	if wantConferences {
		total++
	}

	results := make(chan fetchResult, total)
	var wg sync.WaitGroup

	if wantJobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, fetchErr := fetchSerpJobs(r.Context(), deps, apiKey, opts.query)
			results <- fetchResult{name: "jobs", jobs: items, err: fetchErr}
		}()
	}
	if wantHackathons {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, fetchErr := fetchSerpEvents(r.Context(), deps, apiKey, buildEventQuery("Golang hackathon", opts.query))
			results <- fetchResult{name: "hackathons", hackathons: items, err: fetchErr}
		}()
	}
	if wantConferences {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, fetchErr := fetchSerpEvents(r.Context(), deps, apiKey, buildEventQuery("Golang conference", opts.query))
			results <- fetchResult{name: "conferences", conferences: items, err: fetchErr}
		}()
	}

	wg.Wait()
	close(results)

	failed := 0
	for res := range results {
		if res.err != nil {
			failed++
			log.Printf("opportunities %s fetch failed: %v", res.name, res.err)
			resp.Warnings = append(resp.Warnings, "Could not refresh "+res.name+" right now.")
			continue
		}
		switch res.name {
		case "jobs":
			resp.Jobs = res.jobs
		case "hackathons":
			resp.Hackathons = res.hackathons
		case "conferences":
			resp.Conferences = res.conferences
		}
	}

	if failed == total {
		w.Header().Set("Cache-Control", "no-store")
		writeErr(w, http.StatusBadGateway, "Unable to fetch live opportunities right now")
		return
	}

	// Only cache complete responses so transient upstream failures retry cleanly.
	if len(resp.Warnings) == 0 {
		deps.cache.set(cacheKey, resp, now)
		w.Header().Set("Cache-Control", "public, s-maxage=3600, stale-while-revalidate=86400")
	} else {
		w.Header().Set("Cache-Control", "no-store")
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(resp)
}

func parseOpportunitiesOptions(rawQuery string) (opportunitiesOptions, error) {
	opts := opportunitiesOptions{kind: "all"}
	if len(rawQuery) > maxOpportunityRawQueryBytes {
		return opts, errors.New("query string must be at most 1024 bytes")
	}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return opts, errors.New("invalid query parameters")
	}
	for key := range values {
		if key != "type" && key != "q" {
			return opts, errors.New("unsupported query parameter")
		}
	}

	if types, present := values["type"]; present {
		if len(types) != 1 || !validOpportunityValue(types[0]) {
			return opts, errors.New("type must be one of all, jobs, hackathons, or conferences")
		}
		kind := strings.ToLower(strings.TrimSpace(types[0]))
		switch kind {
		case "", "all":
			opts.kind = "all"
		case "jobs", "hackathons", "conferences":
			opts.kind = kind
		default:
			return opts, errors.New("type must be one of all, jobs, hackathons, or conferences")
		}
	}

	if queries, present := values["q"]; present {
		if len(queries) != 1 || !validOpportunityValue(queries[0]) {
			return opts, errors.New("q must be a single UTF-8 string without control characters")
		}
		opts.query = strings.TrimSpace(queries[0])
		if len(opts.query) > maxOpportunityQueryBytes {
			return opts, errors.New("q must be at most 100 bytes")
		}
	}

	return opts, nil
}

func validOpportunityValue(value string) bool {
	return utf8.ValidString(value) && strings.IndexFunc(value, unicode.IsControl) == -1
}

func buildJobQuery(extra string) string {
	if extra == "" {
		return "Golang developer jobs India"
	}
	return "Golang " + extra + " jobs India"
}

func buildEventQuery(base, extra string) string {
	if extra == "" {
		return base + " India"
	}
	return base + " " + extra + " India"
}

func doSerpRequest(ctx context.Context, deps opportunitiesDeps, params url.Values, out any) error {
	reqURL, err := url.Parse(deps.baseURL)
	if err != nil {
		return err
	}
	reqURL.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL.String(), nil)
	if err != nil {
		return err
	}

	resp, err := deps.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return errors.New("upstream status " + http.StatusText(resp.StatusCode))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamResponseBytes+1))
	if err != nil {
		return err
	}
	if len(body) > maxUpstreamResponseBytes {
		return errors.New("upstream response too large")
	}

	if err := json.Unmarshal(body, out); err != nil {
		return err
	}
	return nil
}

type serpJobsResponse struct {
	Error       string `json:"error"`
	JobsResults []struct {
		Title              string `json:"title"`
		CompanyName        string `json:"company_name"`
		Location           string `json:"location"`
		Via                string `json:"via"`
		ShareLink          string `json:"share_link"`
		DetectedExtensions struct {
			PostedAt string `json:"posted_at"`
		} `json:"detected_extensions"`
		ApplyOptions []struct {
			Title string `json:"title"`
			Link  string `json:"link"`
		} `json:"apply_options"`
	} `json:"jobs_results"`
}

func fetchSerpJobs(ctx context.Context, deps opportunitiesDeps, apiKey, extraQuery string) ([]JobItem, error) {
	params := url.Values{
		"engine":   {"google_jobs"},
		"q":        {buildJobQuery(extraQuery)},
		"location": {"India"},
		"gl":       {"in"},
		"hl":       {"en"},
		"api_key":  {apiKey},
	}

	var payload serpJobsResponse
	if err := doSerpRequest(ctx, deps, params, &payload); err != nil {
		return nil, err
	}
	if payload.Error != "" {
		// SerpApi uses an error message when no results match; treat only real failures carefully.
		if strings.Contains(strings.ToLower(payload.Error), "hasn't returned any results") {
			return []JobItem{}, nil
		}
		return nil, errors.New("upstream query failed")
	}

	items := make([]JobItem, 0, min(len(payload.JobsResults), maxItemsPerCategory))
	seen := make(map[string]struct{}, len(payload.JobsResults))

	for _, raw := range payload.JobsResults {
		if len(items) >= maxItemsPerCategory {
			break
		}
		title := strings.TrimSpace(raw.Title)
		company := strings.TrimSpace(raw.CompanyName)
		if title == "" {
			continue
		}

		link := ""
		source := strings.TrimSpace(raw.Via)
		for _, opt := range raw.ApplyOptions {
			if safe := sanitizeExternalURL(opt.Link); safe != "" {
				link = safe
				if strings.TrimSpace(opt.Title) != "" {
					source = strings.TrimSpace(opt.Title)
				}
				break
			}
		}
		if link == "" {
			link = sanitizeExternalURL(raw.ShareLink)
		}
		if link == "" {
			continue
		}

		dedupeKey := strings.ToLower(title + "|" + company + "|" + link)
		if _, exists := seen[dedupeKey]; exists {
			continue
		}
		seen[dedupeKey] = struct{}{}

		items = append(items, JobItem{
			Title:    title,
			Company:  company,
			Location: strings.TrimSpace(raw.Location),
			PostedAt: strings.TrimSpace(raw.DetectedExtensions.PostedAt),
			Source:   source,
			URL:      link,
		})
	}

	return items, nil
}

type serpEventsResponse struct {
	Error         string `json:"error"`
	EventsResults []struct {
		Title       string   `json:"title"`
		Address     []string `json:"address"`
		Link        string   `json:"link"`
		Description string   `json:"description"`
		Date        struct {
			StartDate string `json:"start_date"`
			When      string `json:"when"`
		} `json:"date"`
	} `json:"events_results"`
}

func fetchSerpEvents(ctx context.Context, deps opportunitiesDeps, apiKey, query string) ([]EventItem, error) {
	params := url.Values{
		"engine":  {"google_events"},
		"q":       {query},
		"gl":      {"in"},
		"hl":      {"en"},
		"api_key": {apiKey},
	}

	var payload serpEventsResponse
	if err := doSerpRequest(ctx, deps, params, &payload); err != nil {
		return nil, err
	}
	if payload.Error != "" {
		if strings.Contains(strings.ToLower(payload.Error), "hasn't returned any results") {
			return []EventItem{}, nil
		}
		return nil, errors.New("upstream query failed")
	}

	items := make([]EventItem, 0, min(len(payload.EventsResults), maxItemsPerCategory))
	seen := make(map[string]struct{}, len(payload.EventsResults))

	for _, raw := range payload.EventsResults {
		if len(items) >= maxItemsPerCategory {
			break
		}
		title := strings.TrimSpace(raw.Title)
		link := sanitizeExternalURL(raw.Link)
		if title == "" || link == "" {
			continue
		}

		dedupeKey := strings.ToLower(title + "|" + link)
		if _, exists := seen[dedupeKey]; exists {
			continue
		}
		seen[dedupeKey] = struct{}{}

		date := strings.TrimSpace(raw.Date.When)
		if date == "" {
			date = strings.TrimSpace(raw.Date.StartDate)
		}

		locationParts := make([]string, 0, len(raw.Address))
		for _, part := range raw.Address {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				locationParts = append(locationParts, trimmed)
			}
		}

		items = append(items, EventItem{
			Title:       title,
			Date:        date,
			Location:    strings.Join(locationParts, ", "),
			Description: truncateRunes(strings.TrimSpace(raw.Description), maxDescriptionRunes),
			URL:         link,
		})
	}

	return items, nil
}

func sanitizeExternalURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return ""
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	return parsed.String()
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return strings.TrimSpace(string(runes[:maxRunes-1])) + "…"
}
