package karaokenerds

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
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
  <td>April's Choice Karaoke</td>
  <td><a href="/Brand/April&#39;sChoiceKaraoke/">153 Tracks</a></td>
  <td><small>9.1k</small></td>
  <td><small>420</small></td>
  <td><a class="btn btn-primary btn-sm" href="https://www.youtube.com/channel/UCapril12345/" target="_blank">YT</a></td>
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
	if len(creators) != 3 {
		t.Fatalf("got %d creators, want 3", len(creators))
	}
	lc, ok := creators["LemmyCaution"]
	if !ok {
		t.Fatalf("missing LemmyCaution")
	}
	if lc.Slug != "lemmy-caution" || lc.Name != "Lemmy Caution" || lc.TrackCount != 1234 {
		t.Fatalf("unexpected LemmyCaution metadata: %+v", lc)
	}
	ap, ok := creators["April'sChoiceKaraoke"]
	if !ok {
		t.Fatalf("missing HTML-unescaped April'sChoiceKaraoke; got keys %v", creators)
	}
	if ap.ChannelURL != "https://www.youtube.com/channel/UCapril12345/" {
		t.Fatalf("unexpected channel URL for April'sChoiceKaraoke: %q", ap.ChannelURL)
	}
}

func TestParseCommunityHTMLEmptyFailsFast(t *testing.T) {
	_, err := ParseCommunityHTML("<html><body><table><tbody><tr><td>broken</td></tr></tbody></table></body></html>")
	if err == nil {
		t.Fatalf("expected error when 0 creators parsed, got nil")
	}
}

func TestParseBrowseJsonResponse(t *testing.T) {
	payload := `{
		"draw": null,
		"recordsTotal": 3,
		"recordsFiltered": 3,
		"data": [
			["false|306969", "<a href=\"/Artist/chk/\">!!! (chk chk chk)</a>", "<a href=\"/Song/A/\">Me &amp; Giuliani</a>", "January 31st, 2021", "<a href=\"/Brand/April&#39;sChoiceKaraoke/\">April&#39;s Choice Karaoke</a>", "https://www.youtube.com/watch?v=8VXBpRiL7sY|false"],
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
	if rows[0].BrandSlug != "April'sChoiceKaraoke" || rows[0].Title != "Me & Giuliani" || rows[0].Date != "2021-01-31" {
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
		{ID: 3, Artist: "C", Title: "T3", Date: "2024-01-03", BrandSlug: "Foo_Bar", BrandName: "Foo_Bar", YouTubeID: "ccccccccccc"},
	}
	manifest, catalogs := buildCreatorOutputs(map[string]CreatorInfo{}, rows, "2026-12-06T12:00:00Z")
	if len(manifest.Creators) != 3 || len(catalogs) != 3 {
		t.Fatalf("expected 3 distinct creator catalogs on slug collision, got %d / %d", len(manifest.Creators), len(catalogs))
	}
}

type mockS3 struct {
	objects map[string][]byte
	getErr  error
	deleted []string
}

func (m *mockS3) GetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	key := aws.ToString(in.Key)
	b, ok := m.objects[key]
	if !ok {
		return nil, &s3types.NoSuchKey{Message: aws.String("not found")}
	}
	return &s3.GetObjectOutput{Body: io.NopCloser(bytes.NewReader(b))}, nil
}

func (m *mockS3) PutObject(_ context.Context, in *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	b, err := io.ReadAll(in.Body)
	if err != nil {
		return nil, err
	}
	m.objects[aws.ToString(in.Key)] = b
	return &s3.PutObjectOutput{}, nil
}

func (m *mockS3) ListObjectsV2(_ context.Context, in *s3.ListObjectsV2Input, _ ...func(*s3.Options)) (*s3.ListObjectsV2Output, error) {
	prefix := aws.ToString(in.Prefix)
	var contents []s3types.Object
	for k := range m.objects {
		if strings.HasPrefix(k, prefix) {
			contents = append(contents, s3types.Object{Key: aws.String(k)})
		}
	}
	return &s3.ListObjectsV2Output{Contents: contents}, nil
}

func (m *mockS3) DeleteObjects(_ context.Context, in *s3.DeleteObjectsInput, _ ...func(*s3.Options)) (*s3.DeleteObjectsOutput, error) {
	for _, obj := range in.Delete.Objects {
		k := aws.ToString(obj.Key)
		delete(m.objects, k)
		m.deleted = append(m.deleted, k)
	}
	return &s3.DeleteObjectsOutput{}, nil
}

func TestPublishCreatorCatalogsS3GuardsAndPrune(t *testing.T) {
	manifest := &CatalogManifest{
		Version:  1,
		Creators: []ManifestEntry{{Slug: "lemmy-caution", Name: "Lemmy Caution", Kind: "youtube_creator", TrackCount: 1, File: "creators/lemmy-caution.json.gz"}},
	}
	catalogs := map[string]*CreatorCatalog{
		"lemmy-caution": {Slug: "lemmy-caution", BrandSlug: "LemmyCaution", Name: "Lemmy Caution", Kind: "youtube_creator", Tracks: [][]any{{1, "A", "T", "2024-01-01", "aaaaaaaaaaa"}}},
	}

	// 1. Default sanity floor blocks partial/empty S3 publish.
	s3m := &mockS3{objects: map[string][]byte{}}
	if err := PublishCreatorCatalogs(context.Background(), manifest, catalogs, PublishOptions{Bucket: "b", S3Client: s3m}); err == nil {
		t.Fatalf("expected sanity guard error when below default creator/track minimums")
	}

	// 2. Non-404 GetObject error fails publish without overwriting or pruning.
	s3m.getErr = errors.New("s3 timeout")
	s3m.objects["reference/catalogs/creators/stale.json.gz"] = []byte("old")
	err := PublishCreatorCatalogs(context.Background(), manifest, catalogs, PublishOptions{
		Bucket: "b", S3Client: s3m, MinCreators: -1, MinTracks: -1,
	})
	if err == nil {
		t.Fatalf("expected error on transient S3 GetObject failure")
	}
	if _, stillThere := s3m.objects["reference/catalogs/creators/stale.json.gz"]; !stillThere {
		t.Fatalf("stale object should not be pruned when manifest read fails")
	}

	// 3. Preserves existing Providers and prunes stale creator objects.
	existingManifest, _ := json.Marshal(&CatalogManifest{
		Version:   1,
		Providers: []ManifestEntry{{Slug: "karaoke-version", Name: "Karaoke Version", Kind: "provider"}},
	})
	s3m.getErr = nil
	s3m.objects[ManifestS3Key] = existingManifest

	err = PublishCreatorCatalogs(context.Background(), manifest, catalogs, PublishOptions{
		Bucket: "b", S3Client: s3m, MinCreators: -1, MinTracks: -1,
	})
	if err != nil {
		t.Fatalf("PublishCreatorCatalogs: %v", err)
	}
	if len(s3m.deleted) != 1 || s3m.deleted[0] != "reference/catalogs/creators/stale.json.gz" {
		t.Fatalf("expected stale.json.gz to be pruned, got deleted=%v", s3m.deleted)
	}

	var uploadedManifest CatalogManifest
	if err := json.Unmarshal(s3m.objects[ManifestS3Key], &uploadedManifest); err != nil {
		t.Fatalf("decode uploaded manifest: %v", err)
	}
	if len(uploadedManifest.Providers) != 1 || uploadedManifest.Providers[0].Slug != "karaoke-version" {
		t.Fatalf("expected existing Providers preserved, got %+v", uploadedManifest.Providers)
	}
}
