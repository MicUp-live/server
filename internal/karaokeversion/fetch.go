package karaokeversion

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"micup.live/server/internal/karaokenerds"
)

const (
	DefaultWorkers   = 3
	DefaultPageDelay = 250 * time.Millisecond
)

// BackfillCheckpoint persists resumable progress across ~15,000 artist pages.
type BackfillCheckpoint struct {
	CompletedArtists map[string]bool  `json:"completed_artists"`
	Tracks           map[string]Track `json:"tracks"`
	UpdatedAt        string           `json:"updated_at"`
}

// FetchOptions configures both Backfill and IncrementalUpdate.
type FetchOptions struct {
	BaseURL         string
	UserAgent       string
	HTTPClient      *http.Client
	Workers         int
	Delay           time.Duration
	MaxArtists      int // 0 = all artists
	Now             func() time.Time
	Logf            func(format string, args ...any)
	Checkpoint      *BackfillCheckpoint
	SaveCheckpoint  func(ctx context.Context, cp *BackfillCheckpoint) error
	CheckpointEvery int // Save checkpoint every N completed artists (default 100)
}

func normalizeFetchOpts(opts FetchOptions) FetchOptions {
	if opts.BaseURL = strings.TrimRight(opts.BaseURL, "/"); opts.BaseURL == "" {
		opts.BaseURL = DefaultBaseURL
	}
	if opts.UserAgent == "" {
		opts.UserAgent = DefaultUserAgent
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = &http.Client{Timeout: 45 * time.Second}
	}
	if opts.Workers <= 0 {
		opts.Workers = DefaultWorkers
	}
	if opts.Delay == 0 {
		opts.Delay = DefaultPageDelay
	} else if opts.Delay < 0 {
		opts.Delay = 0
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Logf == nil {
		opts.Logf = func(string, ...any) {
			// No-op default logger when caller omits Logf.
		}
	}
	if opts.CheckpointEvery <= 0 {
		opts.CheckpointEvery = 100
	}
	return opts
}

// IncrementalUpdate fetches karaokenews.html and sitemap-kv-en-recent-karaoke.xml,
// fetches any recent song URL not already in existing, and returns the merged catalog.
func IncrementalUpdate(ctx context.Context, existing []Track, opts FetchOptions) (*ProviderCatalog, error) {
	cfg := normalizeFetchOpts(opts)

	newsBody, err := karaokenerds.HTTPGet(ctx, cfg.HTTPClient, cfg.UserAgent, cfg.BaseURL+"/karaoke/karaokenews.html")
	if err != nil {
		return nil, fmt.Errorf("fetch karaokenews.html: %w", err)
	}
	newsTracks := ParseTrackCards(string(newsBody))
	cfg.Logf("parsed %d tracks from karaokenews.html", len(newsTracks))

	knownURLs := make(map[string]struct{}, len(existing)+len(newsTracks))
	for _, t := range existing {
		knownURLs[t.URL] = struct{}{}
	}
	for _, t := range newsTracks {
		knownURLs[t.URL] = struct{}{}
	}

	recentTracks, err := fetchMissingRecentSongs(ctx, cfg, knownURLs)
	if err != nil {
		return nil, err
	}

	nowUTC := cfg.Now().UTC().Format(time.RFC3339)
	return MergeAndBuildCatalog([][]Track{existing, newsTracks, recentTracks}, nowUTC), nil
}

func fetchMissingRecentSongs(ctx context.Context, cfg FetchOptions, knownURLs map[string]struct{}) ([]Track, error) {
	xmlBody, err := karaokenerds.HTTPGet(ctx, cfg.HTTPClient, cfg.UserAgent, cfg.BaseURL+"/sitemap-kv-en-recent-karaoke.xml")
	if err != nil {
		return nil, fmt.Errorf("fetch recent sitemap: %w", err)
	}
	urls, err := ParseSitemapURLs(xmlBody, "/karaoke/")
	if err != nil {
		return nil, fmt.Errorf("parse recent sitemap: %w", err)
	}

	var missing []string
	for _, u := range urls {
		if !strings.HasSuffix(u, ".html") {
			continue
		}
		if _, seen := knownURLs[u]; !seen {
			missing = append(missing, u)
		}
	}
	cfg.Logf("recent sitemap: total=%d missing=%d", len(urls), len(missing))

	fetched := make([]Track, 0, len(missing))
	for i, path := range missing {
		if i > 0 && cfg.Delay > 0 {
			if err := sleepWithCtx(ctx, cfg.Delay); err != nil {
				return nil, err
			}
		}
		body, err := karaokenerds.HTTPGet(ctx, cfg.HTTPClient, cfg.UserAgent, cfg.BaseURL+path)
		if err != nil {
			if ctx.Err() != nil {
				return nil, err
			}
			cfg.Logf("warning: skip recent song %s: %v", path, err)
			continue
		}
		if t, ok := ParseSongDetailPage(string(body), path); ok {
			fetched = append(fetched, t)
		}
	}
	return fetched, nil
}

// Backfill crawls sitemap-kv-en-artists.xml and all /karaoke/<artist>/ pages with polite concurrency
// and resumable checkpointing.
func Backfill(ctx context.Context, opts FetchOptions) (*ProviderCatalog, error) {
	cfg := normalizeFetchOpts(opts)

	xmlBody, err := karaokenerds.HTTPGet(ctx, cfg.HTTPClient, cfg.UserAgent, cfg.BaseURL+"/sitemap-kv-en-artists.xml")
	if err != nil {
		return nil, fmt.Errorf("fetch artists sitemap: %w", err)
	}
	artistPaths, err := ParseSitemapURLs(xmlBody, "/karaoke/")
	if err != nil {
		return nil, fmt.Errorf("parse artists sitemap: %w", err)
	}
	if cfg.MaxArtists > 0 && len(artistPaths) > cfg.MaxArtists {
		artistPaths = artistPaths[:cfg.MaxArtists]
	}

	cp := initCheckpoint(cfg.Checkpoint)
	pending := filterPendingArtists(artistPaths, cp.CompletedArtists)
	cfg.Logf("artists sitemap=%d already_done=%d pending=%d workers=%d",
		len(artistPaths), len(cp.CompletedArtists), len(pending), cfg.Workers)

	runErr := runArtistWorkers(ctx, cfg, cp, pending)
	if cfg.SaveCheckpoint != nil && len(cp.CompletedArtists) > 0 {
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		cp.UpdatedAt = cfg.Now().UTC().Format(time.RFC3339)
		if saveErr := cfg.SaveCheckpoint(saveCtx, cp); saveErr != nil {
			if runErr != nil {
				return nil, fmt.Errorf("%w (also failed to save checkpoint: %v)", runErr, saveErr)
			}
			return nil, fmt.Errorf("save final checkpoint: %w", saveErr)
		}
	}
	if runErr != nil {
		return nil, runErr
	}

	tracks := make([]Track, 0, len(cp.Tracks))
	for _, t := range cp.Tracks {
		tracks = append(tracks, t)
	}
	return MergeAndBuildCatalog([][]Track{tracks}, cfg.Now().UTC().Format(time.RFC3339)), nil
}

func initCheckpoint(cp *BackfillCheckpoint) *BackfillCheckpoint {
	if cp == nil {
		return &BackfillCheckpoint{
			CompletedArtists: make(map[string]bool),
			Tracks:           make(map[string]Track),
		}
	}
	if cp.CompletedArtists == nil {
		cp.CompletedArtists = make(map[string]bool)
	}
	if cp.Tracks == nil {
		cp.Tracks = make(map[string]Track)
	}
	return cp
}

func filterPendingArtists(all []string, done map[string]bool) []string {
	pending := make([]string, 0, len(all))
	for _, p := range all {
		if !strings.HasSuffix(p, "/") || strings.Count(p, "/") != 3 {
			continue
		}
		if !done[p] {
			pending = append(pending, p)
		}
	}
	return pending
}

func runArtistWorkers(ctx context.Context, cfg FetchOptions, cp *BackfillCheckpoint, pending []string) error {
	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan string, len(pending))
	for _, p := range pending {
		jobs <- p
	}
	close(jobs)

	state := &workerState{
		cfg:     cfg,
		cp:      cp,
		total:   len(pending),
		cancel:  cancel,
		workCtx: workCtx,
	}

	var wg sync.WaitGroup
	for w := 0; w < cfg.Workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for path := range jobs {
				if workCtx.Err() != nil {
					return
				}
				state.processArtist(path)
			}
		}()
	}
	wg.Wait()
	return state.firstErr
}

type workerState struct {
	mu        sync.Mutex
	cfg       FetchOptions
	cp        *BackfillCheckpoint
	completed int
	total     int
	firstErr  error
	cancel    context.CancelFunc
	workCtx   context.Context
}

func (s *workerState) recordError(err error) {
	s.mu.Lock()
	if s.firstErr == nil {
		s.firstErr = err
		s.cancel()
	}
	s.mu.Unlock()
}

func (s *workerState) processArtist(path string) {
	tracks, err := fetchArtistAllPages(s.workCtx, s.cfg, path)
	if err != nil {
		if karaokenerds.IsHTTPNotFound(err) {
			s.cfg.Logf("warning: skipping missing artist %s (%v)", path, err)
			tracks = nil
		} else {
			s.recordError(fmt.Errorf("artist %s: %w", path, err))
			return
		}
	}

	var snap *BackfillCheckpoint
	s.mu.Lock()
	for _, t := range tracks {
		s.cp.Tracks[t.Code] = t
	}
	s.cp.CompletedArtists[path] = true
	s.completed++
	if s.completed%250 == 0 || s.completed == s.total {
		s.cfg.Logf("backfill progress: %d/%d artists, %d tracks", s.completed, s.total, len(s.cp.Tracks))
	}
	if s.cfg.SaveCheckpoint != nil && s.completed%s.cfg.CheckpointEvery == 0 {
		snap = cloneCheckpoint(s.cp, s.cfg.Now().UTC().Format(time.RFC3339))
	}
	s.mu.Unlock()

	if snap != nil {
		if err := s.cfg.SaveCheckpoint(s.workCtx, snap); err != nil {
			s.recordError(fmt.Errorf("save checkpoint: %w", err))
		}
	}
}

func cloneCheckpoint(cp *BackfillCheckpoint, updatedAt string) *BackfillCheckpoint {
	completed := make(map[string]bool, len(cp.CompletedArtists))
	for k, v := range cp.CompletedArtists {
		completed[k] = v
	}
	tracks := make(map[string]Track, len(cp.Tracks))
	for k, v := range cp.Tracks {
		tracks[k] = v
	}
	return &BackfillCheckpoint{
		CompletedArtists: completed,
		Tracks:           tracks,
		UpdatedAt:        updatedAt,
	}
}

func fetchArtistAllPages(ctx context.Context, cfg FetchOptions, artistPath string) ([]Track, error) {
	if cfg.Delay > 0 {
		if err := sleepWithCtx(ctx, cfg.Delay); err != nil {
			return nil, err
		}
	}
	body, err := karaokenerds.HTTPGet(ctx, cfg.HTTPClient, cfg.UserAgent, cfg.BaseURL+artistPath)
	if err != nil {
		return nil, err
	}
	htmlStr := string(body)
	all := ParseTrackCards(htmlStr)

	total, perPage := ParsePagination(htmlStr)
	if perPage <= 0 || total <= perPage {
		return all, nil
	}

	totalPages := (total + perPage - 1) / perPage
	for page := 2; page <= totalPages; page++ {
		if cfg.Delay > 0 {
			if err := sleepWithCtx(ctx, cfg.Delay); err != nil {
				return nil, err
			}
		}
		pageURL := fmt.Sprintf("%s%s?page=%d", cfg.BaseURL, artistPath, page)
		pageBody, err := karaokenerds.HTTPGet(ctx, cfg.HTTPClient, cfg.UserAgent, pageURL)
		if err != nil {
			return nil, err
		}
		all = append(all, ParseTrackCards(string(pageBody))...)
	}
	return all, nil
}

func sleepWithCtx(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
