// Package karaokeversion fetches and compiles Karaoke Version (Recisio) track catalogs
// directly from karaoke-version.com, preserving authoritative KV<id> track codes.
package karaokeversion

import (
	"encoding/xml"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	DefaultBaseURL   = "https://www.karaoke-version.com"
	DefaultUserAgent = "MicUpCatalogBot/1.0 (+https://micup.live)"
	ProviderSlug     = "karaoke-version"
	ProviderName     = "Karaoke Version"
)

// Track represents one Karaoke Version catalog entry with its Recisio track code (KV<id>).
type Track struct {
	Code   string
	Artist string
	Title  string
	URL    string
}

// ProviderCatalog is the compact JSON payload stored at reference/catalogs/providers/karaoke-version.json.gz.
// Tracks are stored as positional tuples matching Fields: ["code", "artist", "title", "url"].
type ProviderCatalog struct {
	Slug      string   `json:"slug"`
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	UpdatedAt string   `json:"updated_at"`
	Source    string   `json:"source"`
	Fields    []string `json:"fields"`
	Tracks    [][]any  `json:"tracks"`
}

var (
	// Split on each song-view__infos block, which is shared by /karaoke/<artist>/ and /karaoke/karaokenews.html.
	songBlockSplitRe = regexp.MustCompile(`(?is)<div\s+class="song-view__infos[^"]*"[^>]*>`)
	// Match data-prodsongid="<id>-2" on /karaoke/ links (ignores data-prodsuggid /mp3-backingtrack/ suggestions).
	prodSongAnchorRe = regexp.MustCompile(`(?is)<a\b[^>]*data-prodsongid\s*=\s*["'](\d+)-2["'][^>]*>`)
	hrefRe           = regexp.MustCompile(`(?is)\bhref\s*=\s*["']([^"']+)["']`)
	anchorBodyRe     = regexp.MustCompile(`(?is)<a\b[^>]*data-prodsongid\s*=\s*["']\d+-2["'][^>]*>(.*?)</a>`)
	prodArtistRe     = regexp.MustCompile(`(?is)<(?:span|a)\b[^>]*data-prodartistid\s*=\s*["']\d+["'][^>]*>(.*?)</(?:span|a)>`)
	stripTagsRe      = regexp.MustCompile(`(?s)<[^>]+>`)
	pagTotalRe       = regexp.MustCompile(`(?is)\bdata-total\s*=\s*["'](\d+)["']`)
	pagPerPageRe     = regexp.MustCompile(`(?is)\bdata-per-page\s*=\s*["'](\d+)["']`)
	// Song detail page: <h1 class="song-details__title" data-prodsongid="114902-2">Orbit Karaoke - Miley Cyrus</h1>
	songDetailArtistRe = regexp.MustCompile(`(?is)<a\b[^>]*data-prodartistid\s*=\s*["']\d+["'][^>]*>(.*?)</a>`)
	songDetailH1Re     = regexp.MustCompile(`(?is)<h1\b[^>]*data-prodsongid\s*=\s*["'](\d+)-2["'][^>]*>(.*?)</h1>`)
	coverTitleRe       = regexp.MustCompile(`(?is)This title is a cover of\s*<b>(.*?)</b>`)
)

type sitemapURLSet struct {
	URLs []struct {
		Loc string `xml:"loc"`
	} `xml:"url"`
}

// ParseSitemapURLs extracts <loc> URLs from a sitemap XML whose path starts with pathPrefix
// (e.g., "/karaoke/"). Returned paths are normalized to relative paths starting with "/".
func ParseSitemapURLs(xmlBytes []byte, pathPrefix string) ([]string, error) {
	var set sitemapURLSet
	if err := xml.Unmarshal(xmlBytes, &set); err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(set.URLs))
	out := make([]string, 0, len(set.URLs))
	for _, u := range set.URLs {
		loc := strings.TrimSpace(u.Loc)
		if loc == "" {
			continue
		}
		path := stripOrigin(loc)
		if pathPrefix != "" && !strings.HasPrefix(path, pathPrefix) {
			continue
		}
		if _, dup := seen[path]; dup {
			continue
		}
		seen[path] = struct{}{}
		out = append(out, path)
	}
	return out, nil
}

// ParsePagination extracts data-total and data-per-page from an artist page.
func ParsePagination(rawHTML string) (total, perPage int) {
	if m := pagTotalRe.FindStringSubmatch(rawHTML); len(m) >= 2 {
		total, _ = strconv.Atoi(m[1])
	}
	if m := pagPerPageRe.FindStringSubmatch(rawHTML); len(m) >= 2 {
		perPage, _ = strconv.Atoi(m[1])
	}
	return total, perPage
}

// ParseTrackCards extracts karaoke tracks from /karaoke/<artist>/ or /karaoke/karaokenews.html HTML.
// Suggestions using data-prodsuggid or non-/karaoke/ URLs are ignored.
func ParseTrackCards(rawHTML string) []Track {
	parts := songBlockSplitRe.Split(rawHTML, -1)
	if len(parts) <= 1 {
		return nil
	}

	tracks := make([]Track, 0, len(parts)-1)
	for _, block := range parts[1:] {
		if t, ok := parseTrackBlock(block); ok {
			tracks = append(tracks, t)
		}
	}
	return tracks
}

func parseTrackBlock(block string) (Track, bool) {
	// Limit search window so one malformed block never bleeds into the next card.
	if len(block) > 4096 {
		block = block[:4096]
	}
	tagMatch := prodSongAnchorRe.FindStringSubmatch(block)
	if len(tagMatch) < 2 {
		return Track{}, false
	}
	id := tagMatch[1]

	hrefMatch := hrefRe.FindStringSubmatch(tagMatch[0])
	if len(hrefMatch) < 2 {
		return Track{}, false
	}
	songURL := normalizeKaraokeURL(hrefMatch[1])
	if songURL == "" {
		return Track{}, false
	}

	bodyMatch := anchorBodyRe.FindStringSubmatch(block)
	if len(bodyMatch) < 2 {
		return Track{}, false
	}
	title := cleanHTMLText(bodyMatch[1])
	if title == "" {
		return Track{}, false
	}

	artistMatch := prodArtistRe.FindStringSubmatch(block)
	if len(artistMatch) < 2 {
		return Track{}, false
	}
	artist := cleanHTMLText(artistMatch[1])
	if artist == "" {
		return Track{}, false
	}

	return Track{
		Code:   "KV" + id,
		Artist: artist,
		Title:  title,
		URL:    songURL,
	}, true
}

// ParseSongDetailPage extracts a single Track from an individual /karaoke/<artist>/<song>.html page.
// Does not fall back to ParseTrackCards so related-song cards further down the page are never picked.
func ParseSongDetailPage(rawHTML, fallbackPath string) (Track, bool) {
	songURL := normalizeKaraokeURL(fallbackPath)
	if songURL == "" {
		return Track{}, false
	}

	h1Match := songDetailH1Re.FindStringSubmatch(rawHTML)
	if len(h1Match) < 3 {
		return Track{}, false
	}
	id := h1Match[1]

	artistMatch := songDetailArtistRe.FindStringSubmatch(rawHTML)
	if len(artistMatch) < 2 {
		return Track{}, false
	}
	artist := cleanHTMLText(artistMatch[1])
	if artist == "" {
		return Track{}, false
	}

	title := cleanHTMLText(h1Match[2])
	title = strings.TrimSuffix(title, " Karaoke - "+artist)
	title = strings.TrimSuffix(title, " Karaoke")
	title = strings.TrimSpace(title)
	if title == "" {
		if cm := coverTitleRe.FindStringSubmatch(rawHTML); len(cm) >= 2 {
			title = cleanHTMLText(cm[1])
		}
	}
	if title == "" {
		return Track{}, false
	}

	return Track{
		Code:   "KV" + id,
		Artist: artist,
		Title:  title,
		URL:    songURL,
	}, true
}

// MergeAndBuildCatalog merges tracks (later entries win on duplicate Code), sorts by numeric KV ID descending,
// and builds a ProviderCatalog.
func MergeAndBuildCatalog(groups [][]Track, nowUTC string) *ProviderCatalog {
	byCode := make(map[string]Track)
	for _, g := range groups {
		for _, t := range g {
			if t.Code == "" || t.Artist == "" || t.Title == "" || t.URL == "" {
				continue
			}
			byCode[t.Code] = t
		}
	}

	merged := make([]Track, 0, len(byCode))
	for _, t := range byCode {
		merged = append(merged, t)
	}
	sort.Slice(merged, func(i, j int) bool {
		ni, nj := numericCode(merged[i].Code), numericCode(merged[j].Code)
		if ni != nj {
			return ni > nj
		}
		return merged[i].Code > merged[j].Code
	})

	tuples := make([][]any, len(merged))
	for i, t := range merged {
		tuples[i] = []any{t.Code, t.Artist, t.Title, t.URL}
	}

	return &ProviderCatalog{
		Slug:      ProviderSlug,
		Name:      ProviderName,
		Kind:      "provider",
		UpdatedAt: nowUTC,
		Source:    "karaoke-version.com",
		Fields:    []string{"code", "artist", "title", "url"},
		Tracks:    tuples,
	}
}

func numericCode(code string) int64 {
	n, _ := strconv.ParseInt(strings.TrimPrefix(code, "KV"), 10, 64)
	return n
}

func stripOrigin(raw string) string {
	if idx := strings.Index(raw, "://"); idx != -1 {
		rest := raw[idx+3:]
		if slash := strings.IndexByte(rest, '/'); slash != -1 {
			return rest[slash:]
		}
		return "/"
	}
	return raw
}

func normalizeKaraokeURL(raw string) string {
	u := stripOrigin(strings.TrimSpace(html.UnescapeString(raw)))
	if q := strings.IndexAny(u, "?#"); q != -1 {
		u = u[:q]
	}
	if !strings.HasPrefix(u, "/karaoke/") || !strings.HasSuffix(u, ".html") {
		return ""
	}
	return u
}

func cleanHTMLText(s string) string {
	noTags := stripTagsRe.ReplaceAllString(s, "")
	return strings.TrimSpace(html.UnescapeString(noTags))
}
