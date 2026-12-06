package karaokenerds

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const sampleCommunityHTML = `<!DOCTYPE html><html><body><table><tbody>
<tr scope="col">
  <td>Lemmy Caution</td>
  <td><a href="/Brand/LemmyCaution/">1,234 Tracks</a></td>
  <td><small>45.6k</small></td>
  <td><small>890</small></td>
  <td><a class="btn btn-primary btn-sm" href="https://www.youtube.com/channel/UC1234567890abcdef12345/" target="_blank">YT</a></td>
</tr>
<tr scope="col">
  <td>32assassin</td>
  <td><a href="/Brand/32assassin/">11 Tracks</a></td>
  <td><small>2.11k</small></td>
  <td><small>170</small></td>
  <td><a class="btn btn-primary btn-sm" href="https://www.youtube.com/channel/UCOQfsGa5Iw3AqiTUsFuyK6Q/" target="_blank">YT</a></td>
</tr>
</tbody></table></body></html>`

func TestParseCommunityHTML(t *testing.T) {
	creators, err := ParseCommunityHTML(sampleCommunityHTML)
	if err != nil {
		t.Fatalf("ParseCommunityHTML: %v", err)
	}
	if len(creators) != 2 {
		t.Fatalf("got %d creators, want 2", len(creators))
	}
	lc, ok := creators["LemmyCaution"]
	if !ok {
		t.Fatalf("missing LemmyCaution")
	}
	if lc.Slug != "lemmy-caution" || lc.Name != "Lemmy Caution" || lc.TrackCount != 1234 {
		t.Fatalf("unexpected LemmyCaution metadata: %+v", lc)
	}
	if lc.ChannelURL != "https://www.youtube.com/channel/UC1234567890abcdef12345/" {
		t.Fatalf("unexpected channel URL: %q", lc.ChannelURL)
	}
	a32 := creators["32assassin"]
	if a32.Slug != "32assassin" || a32.TrackCount != 11 {
		t.Fatalf("unexpected 32assassin metadata: %+v", a32)
	}
}

func TestParseBrowseJsonResponse(t *testing.T) {
	payload := `{
		"draw": null,
		"recordsTotal": 3,
		"recordsFiltered": 3,
		"data": [
			["false|306969", "<a href=\"/Artist/chk/\">!!! (chk chk chk)</a>", "<a href=\"/Song/A/\">Me &amp; Giuliani</a>", "January 31st, 2021", "<a href=\"/Brand/LemmyCaution/\">Lemmy Caution</a>", "https://www.youtube.com/watch?v=8VXBpRiL7sY|false"],
			["false|306970", "<a href=\"/Artist/chk/\">!!! (chk chk chk)</a>", "<a href=\"/Song/B/\">Offline Track</a>", "April 2nd, 2024", "<a href=\"/Brand/LemmyCaution/\">Lemmy Caution</a>", "https://www.youtube.com/watch?v=XQLKZl_txOA|true"],
			["false|106804", "<a href=\"/Artist/A/\">Artist A</a>", "<a href=\"/Song/C/\">Song C</a>", "March 3rd, 2024", "<a href=\"/Brand/32assassin/\">32assassin</a>", "https://youtu.be/CFfHUhte_y0|false"]
		]
	}`

	total, rows, err := ParseBrowseJsonResponse([]byte(payload))
	if err != nil {
		t.Fatalf("ParseBrowseJsonResponse: %v", err)
	}
	if total != 3 {
		t.Fatalf("recordsTotal = %d, want 3", total)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d kept rows, want 2 (expected |true row filtered)", len(rows))
	}
	if rows[0].ID != 306969 || rows[0].Title != "Me & Giuliani" || rows[0].Date != "2021-01-31" || rows[0].YouTubeID != "8VXBpRiL7sY" {
		t.Fatalf("unexpected row[0]: %+v", rows[0])
	}
	if rows[1].ID != 106804 || rows[1].BrandSlug != "32assassin" || rows[1].Date != "2024-03-03" || rows[1].YouTubeID != "CFfHUhte_y0" {
		t.Fatalf("unexpected row[1]: %+v", rows[1])
	}
}

func TestFetchCreatorCatalogsAndPublishLocal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Community/":
			_, _ = w.Write([]byte(sampleCommunityHTML))
		case "/Community/BrowseJson/":
			start := r.URL.Query().Get("start")
			w.Header().Set("Content-Type", "application/json")
			if start == "0" {
				_, _ = w.Write([]byte(`{
					"recordsTotal": 3,
					"data": [
						["false|1", "<a href=\"/Artist/A/\">Artist A</a>", "<a href=\"/Song/1/\">Old Song</a>", "January 1st, 2020", "<a href=\"/Brand/LemmyCaution/\">Lemmy Caution</a>", "https://www.youtube.com/watch?v=aaaaaaaaaaa|false"],
						["false|2", "<a href=\"/Artist/B/\">Artist B</a>", "<a href=\"/Song/2/\">New Song</a>", "May 22nd, 2024", "<a href=\"/Brand/LemmyCaution/\">Lemmy Caution</a>", "https://www.youtube.com/watch?v=bbbbbbbbbbb|false"]
					]
				}`))
				return
			}
			_, _ = w.Write([]byte(`{
				"recordsTotal": 3,
				"data": [
					["false|2", "<a href=\"/Artist/B/\">Artist B</a>", "<a href=\"/Song/2/\">New Song</a>", "May 22nd, 2024", "<a href=\"/Brand/LemmyCaution/\">Lemmy Caution</a>", "https://www.youtube.com/watch?v=bbbbbbbbbbb|false"]
				]
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	fixedNow := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	manifest, catalogs, err := FetchCreatorCatalogs(context.Background(), FetchOptions{
		BaseURL:   srv.URL,
		PageSize:  2,
		PageDelay: -1,
		Now:       func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("FetchCreatorCatalogs: %v", err)
	}
	if len(manifest.Creators) != 1 {
		t.Fatalf("got %d manifest creators, want 1", len(manifest.Creators))
	}
	cat := catalogs["lemmy-caution"]
	if cat == nil || len(cat.Tracks) != 2 {
		t.Fatalf("expected 2 deduplicated tracks for lemmy-caution, got %+v", cat)
	}
	// Newest track first
	if cat.Tracks[0][0].(int64) != 2 || cat.Tracks[0][3].(string) != "2024-05-22" {
		t.Fatalf("unexpected first track ordering: %+v", cat.Tracks[0])
	}

	outDir := t.TempDir()
	if err := PublishCreatorCatalogs(context.Background(), manifest, catalogs, PublishOptions{OutDir: outDir}); err != nil {
		t.Fatalf("PublishCreatorCatalogs: %v", err)
	}

	gzFile, err := os.Open(filepath.Join(outDir, "creators", "lemmy-caution.json.gz"))
	if err != nil {
		t.Fatalf("open creator gz: %v", err)
	}
	defer gzFile.Close()
	gr, err := gzip.NewReader(gzFile)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	defer gr.Close()

	var decoded CreatorCatalog
	if err := json.NewDecoder(gr).Decode(&decoded); err != nil {
		t.Fatalf("decode creator gz: %v", err)
	}
	if decoded.Kind != "youtube_creator" || len(decoded.Tracks) != 2 {
		t.Fatalf("unexpected decoded catalog: %+v", decoded)
	}
}

func TestBuildCreatorOutputsSlugCollision(t *testing.T) {
	rows := []parsedRow{
		{ID: 1, Artist: "A", Title: "T1", Date: "2024-01-01", BrandSlug: "FooBar", BrandName: "Foo Bar", YouTubeID: "aaaaaaaaaaa"},
		{ID: 2, Artist: "B", Title: "T2", Date: "2024-01-02", BrandSlug: "Foo-Bar", BrandName: "Foo-Bar", YouTubeID: "bbbbbbbbbbb"},
	}
	manifest, catalogs := buildCreatorOutputs(map[string]CreatorInfo{}, rows, "2026-12-06T12:00:00Z")
	if len(manifest.Creators) != 2 || len(catalogs) != 2 {
		t.Fatalf("expected 2 distinct creator catalogs on slug collision, got %d / %d", len(manifest.Creators), len(catalogs))
	}
}
