// Package karaokenerds fetches and compiles YouTube creator karaoke catalogs from karaokenerds.com.
package karaokenerds

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	DefaultBaseURL   = "https://karaokenerds.com"
	DefaultUserAgent = "MicUpCatalogBot/1.0 (+https://micup.live)"
	DefaultPageSize  = 5000
	DefaultPageDelay = 500 * time.Millisecond
	MaxResponseBytes = 64 << 20 // 64 MiB safety cap per response
)

// CreatorInfo describes a YouTube karaoke creator discovered on /Community/.
type CreatorInfo struct {
	BrandSlug   string `json:"brand_slug"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	ChannelURL  string `json:"channel_url,omitempty"`
	Views       string `json:"views,omitempty"`
	Subscribers string `json:"subscribers,omitempty"`
	TrackCount  int    `json:"track_count,omitempty"`
}

// CreatorCatalog is the compact per-creator JSON payload stored at reference/catalogs/creators/<slug>.json.gz.
// Tracks are stored as positional tuples matching Fields: ["id", "artist", "title", "date", "yt"].
type CreatorCatalog struct {
	Slug       string   `json:"slug"`
	BrandSlug  string   `json:"brand_slug"`
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`
	ChannelURL string   `json:"channel_url,omitempty"`
	UpdatedAt  string   `json:"updated_at"`
	Source     string   `json:"source"`
	Fields     []string `json:"fields"`
	Tracks     [][]any  `json:"tracks"`
}

// ManifestEntry summarizes one provider or creator catalog in reference/catalogs/manifest.json.
type ManifestEntry struct {
	Slug       string `json:"slug"`
	BrandSlug  string `json:"brand_slug,omitempty"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	TrackCount int    `json:"track_count"`
	ChannelURL string `json:"channel_url,omitempty"`
	UpdatedAt  string `json:"updated_at"`
	File       string `json:"file"`
}

// CatalogManifest is the top-level index at reference/catalogs/manifest.json.
type CatalogManifest struct {
	Version     int             `json:"version"`
	GeneratedAt string          `json:"generated_at"`
	Attribution string          `json:"attribution"`
	Creators    []ManifestEntry `json:"creators"`
	Providers   []ManifestEntry `json:"providers"`
}

// FetchOptions configures how the KaraokeNerds Community scraper runs.
type FetchOptions struct {
	BaseURL    string
	UserAgent  string
	HTTPClient *http.Client
	PageSize   int
	PageDelay  time.Duration
	MaxPages   int // 0 = fetch all pages
	Now        func() time.Time
	Logf       func(format string, args ...any)
}

type browseJSONResponse struct {
	RecordsTotal    int        `json:"recordsTotal"`
	RecordsFiltered int        `json:"recordsFiltered"`
	Data            [][]string `json:"data"`
}

type parsedRow struct {
	ID        int64
	Artist    string
	Title     string
	Date      string
	BrandSlug string
	BrandName string
	YouTubeID string
}

var (
	tbodyRe       = regexp.MustCompile(`(?is)<tbody[^>]*>(.*?)</tbody>`)
	trRe          = regexp.MustCompile(`(?is)<tr[^>]*>(.*?)</tr>`)
	tdRe          = regexp.MustCompile(`(?is)<td[^>]*>(.*?)</td>`)
	anchorRe      = regexp.MustCompile(`(?is)<a[^>]*href\s*=\s*["']([^"']+)["'][^>]*>(.*?)</a>`)
	brandHrefRe   = regexp.MustCompile(`(?i)/Brand/([^/?#"]+)/?`)
	stripTagsRe   = regexp.MustCompile(`(?s)<[^>]+>`)
	dateOrdinalRe = regexp.MustCompile(`(\d+)(?:st|nd|rd|th),`)
	youtubeIDRe   = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	intDigitsRe   = regexp.MustCompile(`\d+`)
	multiHyphenRe = regexp.MustCompile(`-+`)
)

// Slugify converts a KaraokeNerds BrandSlug (e.g. "LemmyCaution", "32assassin") into a kebab-case file slug.
func Slugify(s string) string {
	var b strings.Builder
	runes := []rune(strings.TrimSpace(s))
	prevHyphen := false
	for i, r := range runes {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if shouldInsertHyphen(runes, i, prevHyphen) {
				b.WriteByte('-')
			}
			b.WriteRune(unicode.ToLower(r))
			prevHyphen = false
			continue
		}
		if !prevHyphen && b.Len() > 0 {
			b.WriteByte('-')
			prevHyphen = true
		}
	}
	out := multiHyphenRe.ReplaceAllString(strings.Trim(b.String(), "-"), "-")
	if out == "" {
		return "unknown"
	}
	return out
}

func shouldInsertHyphen(runes []rune, i int, prevHyphen bool) bool {
	if i == 0 || prevHyphen || !unicode.IsUpper(runes[i]) {
		return false
	}
	prev := runes[i-1]
	nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
	return unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower)
}

// ParseCommunityHTML extracts creator metadata from https://karaokenerds.com/Community/.
func ParseCommunityHTML(rawHTML string) (map[string]CreatorInfo, error) {
	tbodyMatch := tbodyRe.FindStringSubmatch(rawHTML)
	if len(tbodyMatch) < 2 {
		return nil, fmt.Errorf("community HTML missing <tbody>")
	}

	creators := make(map[string]CreatorInfo)
	rows := trRe.FindAllStringSubmatch(tbodyMatch[1], -1)
	for _, row := range rows {
		cells := tdRe.FindAllStringSubmatch(row[1], -1)
		if len(cells) < 5 {
			continue
		}
		name := cleanText(cells[0][1])
		brandMatch := anchorRe.FindStringSubmatch(cells[1][1])
		if len(brandMatch) < 3 {
			continue
		}
		brandSlug := extractBrandSlugFromHref(brandMatch[1])
		if brandSlug == "" {
			continue
		}
		trackCount := 0
		if numStr := intDigitsRe.FindString(strings.ReplaceAll(cleanText(brandMatch[2]), ",", "")); numStr != "" {
			trackCount, _ = strconv.Atoi(numStr)
		}

		channelURL := ""
		if chMatch := anchorRe.FindStringSubmatch(cells[4][1]); len(chMatch) >= 2 {
			channelURL = strings.TrimSpace(html.UnescapeString(chMatch[1]))
		}

		creators[brandSlug] = CreatorInfo{
			BrandSlug:   brandSlug,
			Slug:        Slugify(brandSlug),
			Name:        name,
			ChannelURL:  channelURL,
			Views:       cleanText(cells[2][1]),
			Subscribers: cleanText(cells[3][1]),
			TrackCount:  trackCount,
		}
	}
	if len(creators) == 0 {
		return nil, fmt.Errorf("community HTML parsed 0 creators (markup may have changed)")
	}
	return creators, nil
}

// ParseBrowseJsonResponse parses one page from /Community/BrowseJson/, filtering out offline ("|true") tracks.
func ParseBrowseJsonResponse(body []byte) (recordsTotal int, rows []parsedRow, err error) {
	total, _, parsed, err := parseBrowseJsonPage(body)
	return total, parsed, err
}

func parseBrowseJsonPage(body []byte) (recordsTotal, rawCount int, rows []parsedRow, err error) {
	var resp browseJSONResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return 0, 0, nil, fmt.Errorf("decode BrowseJson: %w", err)
	}

	rows = make([]parsedRow, 0, len(resp.Data))
	for _, item := range resp.Data {
		if len(item) < 6 {
			continue
		}
		// item[5] ends in "|true" when the track/video is offline or removed.
		if strings.HasSuffix(strings.TrimSpace(item[5]), "|true") {
			continue
		}
		ytID := extractYouTubeID(item[5])
		if ytID == "" {
			continue
		}
		trackID := parseTrackID(item[0])
		if trackID == 0 {
			continue
		}

		brandAnchor := anchorRe.FindStringSubmatch(item[4])
		if len(brandAnchor) < 3 {
			continue
		}
		brandSlug := extractBrandSlugFromHref(brandAnchor[1])
		if brandSlug == "" {
			continue
		}

		rows = append(rows, parsedRow{
			ID:        trackID,
			Artist:    cleanText(item[1]),
			Title:     cleanText(item[2]),
			Date:      normalizeOrdinalDate(item[3]),
			BrandSlug: brandSlug,
			BrandName: cleanText(brandAnchor[2]),
			YouTubeID: ytID,
		})
	}
	return resp.RecordsTotal, len(resp.Data), rows, nil
}

// FetchCreatorCatalogs fetches /Community/ and pages through /Community/BrowseJson/ to build
// per-creator catalogs and a manifest.
func FetchCreatorCatalogs(ctx context.Context, opts FetchOptions) (*CatalogManifest, map[string]*CreatorCatalog, error) {
	cfg := normalizeFetchOptions(opts)

	communityBody, err := HTTPGet(ctx, cfg.HTTPClient, cfg.UserAgent, cfg.BaseURL+"/Community/")
	if err != nil {
		return nil, nil, fmt.Errorf("fetch /Community/: %w", err)
	}
	creatorsMeta, err := ParseCommunityHTML(string(communityBody))
	if err != nil {
		return nil, nil, err
	}
	cfg.Logf("discovered %d creators on /Community/", len(creatorsMeta))

	allRows, err := fetchAllBrowsePages(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}

	nowUTC := cfg.Now().UTC().Format(time.RFC3339)
	manifest, catalogs := buildCreatorOutputs(creatorsMeta, allRows, nowUTC)
	return manifest, catalogs, nil
}

func normalizeFetchOptions(opts FetchOptions) FetchOptions {
	if opts.BaseURL = strings.TrimRight(opts.BaseURL, "/"); opts.BaseURL == "" {
		opts.BaseURL = DefaultBaseURL
	}
	if opts.UserAgent == "" {
		opts.UserAgent = DefaultUserAgent
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = &http.Client{Timeout: 75 * time.Second}
	}
	if opts.PageSize <= 0 {
		opts.PageSize = DefaultPageSize
	}
	if opts.PageDelay == 0 {
		opts.PageDelay = DefaultPageDelay
	} else if opts.PageDelay < 0 {
		opts.PageDelay = 0
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Logf == nil {
		opts.Logf = func(string, ...any) {
			// No-op default logger when caller omits Logf.
		}
	}
	return opts
}

func fetchAllBrowsePages(ctx context.Context, cfg FetchOptions) ([]parsedRow, error) {
	allRows := make([]parsedRow, 0, 65000)
	start := 0
	for page := 0; cfg.MaxPages <= 0 || page < cfg.MaxPages; page++ {
		if page > 0 && cfg.PageDelay > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(cfg.PageDelay):
			}
		}

		endpoint := fmt.Sprintf("%s/Community/BrowseJson/?length=%d&start=%d", cfg.BaseURL, cfg.PageSize, start)
		body, err := HTTPGet(ctx, cfg.HTTPClient, cfg.UserAgent, endpoint)
		if err != nil {
			return nil, fmt.Errorf("fetch BrowseJson start=%d: %w", start, err)
		}

		recordsTotal, rawCount, parsed, err := parseBrowseJsonPage(body)
		if err != nil {
			return nil, err
		}

		allRows = append(allRows, parsed...)
		cfg.Logf("fetched BrowseJson page=%d start=%d raw=%d kept=%d total=%d", page+1, start, rawCount, len(parsed), recordsTotal)

		if rawCount == 0 {
			break
		}
		start += rawCount
		if recordsTotal > 0 && start >= recordsTotal {
			break
		}
	}
	return allRows, nil
}

func buildCreatorOutputs(creatorsMeta map[string]CreatorInfo, rows []parsedRow, nowUTC string) (*CatalogManifest, map[string]*CreatorCatalog) {
	byBrand, brandNames := groupRowsByBrand(rows)

	brandSlugs := make([]string, 0, len(byBrand))
	for bs := range byBrand {
		brandSlugs = append(brandSlugs, bs)
	}
	sort.Strings(brandSlugs)

	usedSlugs := make(map[string]string, len(brandSlugs))
	catalogs := make(map[string]*CreatorCatalog, len(brandSlugs))
	entries := make([]ManifestEntry, 0, len(brandSlugs))

	for _, bs := range brandSlugs {
		meta := creatorsMeta[bs]
		slug := allocateCreatorSlug(bs, meta.Slug, usedSlugs)
		name := firstNonEmpty(meta.Name, brandNames[bs], bs)

		cat := buildSingleCreatorCatalog(slug, bs, name, meta.ChannelURL, nowUTC, byBrand[bs])
		catalogs[slug] = cat
		entries = append(entries, ManifestEntry{
			Slug:       slug,
			BrandSlug:  bs,
			Name:       name,
			Kind:       "youtube_creator",
			TrackCount: len(cat.Tracks),
			ChannelURL: meta.ChannelURL,
			UpdatedAt:  nowUTC,
			File:       "creators/" + slug + ".json.gz",
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})

	manifest := &CatalogManifest{
		Version:     1,
		GeneratedAt: nowUTC,
		Attribution: "Community catalog metadata and links courtesy of KaraokeNerds (https://karaokenerds.com)",
		Creators:    entries,
		Providers:   []ManifestEntry{},
	}
	return manifest, catalogs
}

func groupRowsByBrand(rows []parsedRow) (map[string][]parsedRow, map[string]string) {
	byBrand := make(map[string][]parsedRow)
	brandNames := make(map[string]string)
	seenByBrand := make(map[string]map[int64]struct{})

	for _, r := range rows {
		if _, ok := seenByBrand[r.BrandSlug]; !ok {
			seenByBrand[r.BrandSlug] = make(map[int64]struct{})
		}
		if _, dup := seenByBrand[r.BrandSlug][r.ID]; dup {
			continue
		}
		seenByBrand[r.BrandSlug][r.ID] = struct{}{}
		byBrand[r.BrandSlug] = append(byBrand[r.BrandSlug], r)
		if r.BrandName != "" {
			brandNames[r.BrandSlug] = r.BrandName
		}
	}
	return byBrand, brandNames
}

func allocateCreatorSlug(brandSlug, metaSlug string, used map[string]string) string {
	slug := metaSlug
	if slug == "" {
		slug = Slugify(brandSlug)
	}
	if existing, taken := used[slug]; taken && existing != brandSlug {
		base := fmt.Sprintf("%s-%s", slug, sanitizeCollisionSuffix(brandSlug))
		slug = base
		for n := 2; ; n++ {
			if prev, stillTaken := used[slug]; !stillTaken || prev == brandSlug {
				break
			}
			slug = fmt.Sprintf("%s-%d", base, n)
		}
	}
	used[slug] = brandSlug
	return slug
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func buildSingleCreatorCatalog(slug, brandSlug, name, channelURL, nowUTC string, brandRows []parsedRow) *CreatorCatalog {
	sort.Slice(brandRows, func(i, j int) bool {
		if brandRows[i].Date != brandRows[j].Date {
			return brandRows[i].Date > brandRows[j].Date
		}
		return brandRows[i].ID > brandRows[j].ID
	})

	tuples := make([][]any, len(brandRows))
	for i, tr := range brandRows {
		tuples[i] = []any{tr.ID, tr.Artist, tr.Title, tr.Date, tr.YouTubeID}
	}

	return &CreatorCatalog{
		Slug:       slug,
		BrandSlug:  brandSlug,
		Name:       name,
		Kind:       "youtube_creator",
		ChannelURL: channelURL,
		UpdatedAt:  nowUTC,
		Source:     "karaokenerds.com",
		Fields:     []string{"id", "artist", "title", "date", "yt"},
		Tracks:     tuples,
	}
}

func extractBrandSlugFromHref(rawHref string) string {
	unescaped := html.UnescapeString(strings.TrimSpace(rawHref))
	m := brandHrefRe.FindStringSubmatch(unescaped)
	if len(m) < 2 {
		return ""
	}
	slug := m[1]
	if decoded, err := url.PathUnescape(slug); err == nil {
		slug = decoded
	}
	return strings.TrimSpace(slug)
}

// HTTPGet fetches targetURL with retries and exponential backoff on transient errors (429, 5xx, network).
func HTTPGet(ctx context.Context, client *http.Client, ua, targetURL string) ([]byte, error) {
	const maxAttempts = 3
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<(attempt-1)) * time.Second
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}
		body, retryable, err := httpGetOnce(ctx, client, ua, targetURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retryable {
			return nil, err
		}
	}
	return nil, lastErr
}

func httpGetOnce(ctx context.Context, client *http.Client, ua, targetURL string) ([]byte, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/html,application/json;q=0.9,*/*;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		return nil, ctx.Err() == nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		retryable := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return nil, retryable, fmt.Errorf("HTTP %d from %s", resp.StatusCode, targetURL)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes))
	return body, err != nil && ctx.Err() == nil, err
}

func cleanText(s string) string {
	noTags := stripTagsRe.ReplaceAllString(s, "")
	return strings.TrimSpace(html.UnescapeString(noTags))
}

func parseTrackID(raw string) int64 {
	parts := strings.Split(strings.TrimSpace(raw), "|")
	idStr := parts[len(parts)-1]
	id, err := strconv.ParseInt(strings.TrimSpace(idStr), 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

func extractYouTubeID(raw string) string {
	val := strings.TrimSpace(strings.Split(raw, "|")[0])
	if val == "" {
		return ""
	}
	if youtubeIDRe.MatchString(val) {
		return val
	}
	u, err := url.Parse(val)
	if err != nil {
		return ""
	}
	if v := u.Query().Get("v"); youtubeIDRe.MatchString(v) {
		return v
	}
	if strings.Contains(strings.ToLower(u.Host), "youtu.be") {
		id := strings.Trim(u.Path, "/")
		if youtubeIDRe.MatchString(id) {
			return id
		}
	}
	return ""
}

func normalizeOrdinalDate(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	clean := dateOrdinalRe.ReplaceAllString(s, "$1,")
	for _, layout := range []string{"January 2, 2006", "Jan 2, 2006", "2006-01-02"} {
		if t, err := time.Parse(layout, clean); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return s
}

func sanitizeCollisionSuffix(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "alt"
	}
	return b.String()
}
