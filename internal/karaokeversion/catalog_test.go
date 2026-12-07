package karaokeversion

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"micup.live/server/internal/karaokenerds"
)

const sampleArtistHTML = `<!DOCTYPE html><html><body>
<div class="songlist__item">
  <div class="song-view__infos"><h2 class="song__name m0"><a class="text-gray-tundora" data-prodsongid="11091-2" href="/karaoke/queen/we-are-the-champions.html"><span>We Are The Champions</span></a></h2><div><span class="song__artist artist__name" data-prodartistid="2225">Queen</span></div></div>
</div>
<div class="songlist__item">
  <div class="song-view__infos"><h2 class="song__name m0"><a class="text-gray-tundora" data-prodsuggid="99999-1" href="/mp3-backingtrack/queen/suggestion.html"><span>Suggestion MP3</span></a></h2><div><span class="song__artist artist__name" data-prodartistid="2225">Queen</span></div></div>
</div>
<div data-pagination-ajax data-total="20" data-per-page="10"></div>
</body></html>`

const sampleArtistPage2HTML = `<!DOCTYPE html><html><body>
<div class="songlist__item">
  <div class="song-view__infos"><h2 class="song__name m0"><a class="text-gray-tundora" data-prodsongid="12617-2" href="/karaoke/queen/bohemian-rhapsody.html"><span>Bohemian Rhapsody</span></a></h2><div><span class="song__artist artist__name" data-prodartistid="2225">Queen</span></div></div>
</div>
</body></html>`

const sampleNewsHTML = `<!DOCTYPE html><html><body>
<div class="song-view__infos song-view__infos--inline"><div class="song-view__name-desc"><a class="song__name" data-prodsongid="114902-2" href="/karaoke/miley-cyrus/orbit.html">Orbit</a><a class="song__artist" data-prodartistid="3864" href="/karaoke/miley-cyrus/">Miley Cyrus</a></div></div>
<div class="song-view__infos song-view__infos--inline"><div class="song-view__name-desc"><a class="song__name" data-prodsuggid="88888-1" href="/mp3-backingtrack/other/track.html">Ignored Suggestion</a><a class="song__artist" data-prodartistid="1" href="/karaoke/other/">Other</a></div></div>
</body></html>`

func TestParseTrackCardsAndPagination(t *testing.T) {
	tracks := ParseTrackCards(sampleArtistHTML)
	if len(tracks) != 1 {
		t.Fatalf("got %d tracks, want 1 (suggestion should be ignored)", len(tracks))
	}
	if tracks[0].Code != "KV11091" || tracks[0].Artist != "Queen" || tracks[0].Title != "We Are The Champions" || tracks[0].URL != "/karaoke/queen/we-are-the-champions.html" {
		t.Fatalf("unexpected artist track: %+v", tracks[0])
	}

	total, perPage := ParsePagination(sampleArtistHTML)
	if total != 20 || perPage != 10 {
		t.Fatalf("got pagination total=%d perPage=%d, want 20/10", total, perPage)
	}

	news := ParseTrackCards(sampleNewsHTML)
	if len(news) != 1 {
		t.Fatalf("got %d news tracks, want 1", len(news))
	}
	if news[0].Code != "KV114902" || news[0].Artist != "Miley Cyrus" || news[0].Title != "Orbit" {
		t.Fatalf("unexpected news track: %+v", news[0])
	}
}

func TestParseSitemapURLs(t *testing.T) {
	xmlData := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>https://www.karaoke-version.com/mp3-backingtrack/queen/</loc></url>
  <url><loc>https://www.karaoke-version.com/karaoke/queen/</loc></url>
  <url><loc>https://www.karaoke-version.com/karaoke/queen/</loc></url>
</urlset>`)
	urls, err := ParseSitemapURLs(xmlData, "/karaoke/")
	if err != nil {
		t.Fatalf("ParseSitemapURLs: %v", err)
	}
	if len(urls) != 1 || urls[0] != "/karaoke/queen/" {
		t.Fatalf("unexpected sitemap URLs: %v", urls)
	}
}

const sampleSongDetailHTML = `<!DOCTYPE html><html><body>
<h1 class="song-details__title" data-prodsongid="12617-2" itemprop="name">Bohemian Rhapsody Karaoke - Queen</h1>
<h2 class="song-details__description--title">
  This title is a cover of <b>Bohemian Rhapsody</b> as made famous by <b><a data-prodartistid='2225' href='/karaoke/queen/'>Queen</a></b>
</h2>
<div class="song-view__infos"><h2 class="song__name m0"><a class="text-gray-tundora" data-prodsongid="99999-2" href="/karaoke/queen/related.html"><span>Related Song</span></a></h2><div><span class="song__artist artist__name" data-prodartistid="2225">Queen</span></div></div>
</body></html>`

func TestIncrementalUpdateAndBackfill(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/karaoke/karaokenews.html":
			_, _ = w.Write([]byte(sampleNewsHTML))
		case "/sitemap-kv-en-recent-karaoke.xml":
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><urlset>
				<url><loc>https://www.karaoke-version.com/karaoke/miley-cyrus/orbit.html</loc></url>
				<url><loc>https://www.karaoke-version.com/karaoke/queen/bohemian-rhapsody.html</loc></url>
			</urlset>`))
		case "/karaoke/queen/bohemian-rhapsody.html":
			_, _ = w.Write([]byte(sampleSongDetailHTML))
		case "/sitemap-kv-en-artists.xml":
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><urlset>
				<url><loc>https://www.karaoke-version.com/karaoke/queen/</loc></url>
				<url><loc>https://www.karaoke-version.com/karaoke/deleted-artist/</loc></url>
			</urlset>`))
		case "/karaoke/queen/":
			if r.URL.Query().Get("page") == "2" {
				_, _ = w.Write([]byte(sampleArtistPage2HTML))
				return
			}
			_, _ = w.Write([]byte(sampleArtistHTML))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	fixedNow := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	existing := []Track{{Code: "KV11091", Artist: "Queen", Title: "We Are The Champions", URL: "/karaoke/queen/we-are-the-champions.html"}}
	cat, err := IncrementalUpdate(context.Background(), existing, FetchOptions{
		BaseURL: srv.URL,
		Delay:   -1,
		Now:     func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("IncrementalUpdate: %v", err)
	}
	if len(cat.Tracks) != 3 {
		t.Fatalf("got %d merged tracks, want 3", len(cat.Tracks))
	}
	if cat.Tracks[0][0] != "KV114902" {
		t.Fatalf("expected newest KV ID first, got %v", cat.Tracks[0][0])
	}
	// Verify song detail page picked KV12617 ("Bohemian Rhapsody") and not the related-song card (KV99999).
	foundBohemian := false
	for _, row := range cat.Tracks {
		if row[0] == "KV12617" && row[2] == "Bohemian Rhapsody" && row[1] == "Queen" {
			foundBohemian = true
		}
	}
	if !foundBohemian {
		t.Fatalf("expected KV12617 Bohemian Rhapsody from song detail page, got %+v", cat.Tracks)
	}

	var savedCP *BackfillCheckpoint
	bfCat, err := Backfill(context.Background(), FetchOptions{
		BaseURL: srv.URL,
		Workers: 2,
		Delay:   -1,
		Now:     func() time.Time { return fixedNow },
		SaveCheckpoint: func(_ context.Context, cp *BackfillCheckpoint) error {
			savedCP = cp
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Backfill (with 404 artist): %v", err)
	}
	if len(bfCat.Tracks) != 2 {
		t.Fatalf("got %d backfilled tracks across 2 pages, want 2", len(bfCat.Tracks))
	}
	if savedCP == nil || !savedCP.CompletedArtists["/karaoke/deleted-artist/"] || !savedCP.CompletedArtists["/karaoke/queen/"] {
		t.Fatalf("expected 404 artist and valid artist marked completed in checkpoint, got %+v", savedCP)
	}
}

type mockS3 struct {
	objects map[string][]byte
	getErr  error
}

func (m *mockS3) GetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	b, ok := m.objects[aws.ToString(in.Key)]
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

func (m *mockS3) ListObjectsV2(_ context.Context, _ *s3.ListObjectsV2Input, _ ...func(*s3.Options)) (*s3.ListObjectsV2Output, error) {
	return &s3.ListObjectsV2Output{}, nil
}

func (m *mockS3) DeleteObjects(_ context.Context, _ *s3.DeleteObjectsInput, _ ...func(*s3.Options)) (*s3.DeleteObjectsOutput, error) {
	return &s3.DeleteObjectsOutput{}, nil
}

func TestPublishProviderCatalogPreservesCreatorsAndGuards(t *testing.T) {
	cat := MergeAndBuildCatalog([][]Track{{
		{Code: "KV12617", Artist: "Queen", Title: "Bohemian Rhapsody", URL: "/karaoke/queen/bohemian-rhapsody.html"},
	}}, "2026-12-06T18:00:00Z")

	// 1. Default 50,000-track sanity guard blocks S3 publish.
	s3m := &mockS3{objects: map[string][]byte{}}
	if err := PublishProviderCatalog(context.Background(), cat, PublishOptions{Bucket: "b", S3Client: s3m}); err == nil {
		t.Fatalf("expected sanity guard error below 50,000 tracks")
	}

	// 2. Non-404 GetObject error fails publish without overwriting manifest.
	s3m.getErr = errors.New("s3 error")
	if err := PublishProviderCatalog(context.Background(), cat, PublishOptions{Bucket: "b", S3Client: s3m, MinTracks: -1}); err == nil {
		t.Fatalf("expected error on non-404 manifest read")
	}

	// 3. Preserves existing creators in manifest.json and writes gzipped provider JSON.
	existingManifest, _ := json.Marshal(&karaokenerds.CatalogManifest{
		Version:  1,
		Creators: []karaokenerds.ManifestEntry{{Slug: "lemmy-caution", Name: "Lemmy Caution", Kind: "youtube_creator", TrackCount: 100}},
	})
	s3m.getErr = nil
	s3m.objects[karaokenerds.ManifestS3Key] = existingManifest

	if err := PublishProviderCatalog(context.Background(), cat, PublishOptions{Bucket: "b", S3Client: s3m, MinTracks: -1}); err != nil {
		t.Fatalf("PublishProviderCatalog: %v", err)
	}

	var uploadedManifest karaokenerds.CatalogManifest
	if err := json.Unmarshal(s3m.objects[karaokenerds.ManifestS3Key], &uploadedManifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if len(uploadedManifest.Creators) != 1 || uploadedManifest.Creators[0].Slug != "lemmy-caution" {
		t.Fatalf("expected existing creators preserved, got %+v", uploadedManifest.Creators)
	}
	if len(uploadedManifest.Providers) != 1 || uploadedManifest.Providers[0].Slug != ProviderSlug {
		t.Fatalf("expected karaoke-version in providers, got %+v", uploadedManifest.Providers)
	}

	gr, err := gzip.NewReader(bytes.NewReader(s3m.objects[ProviderS3Key]))
	if err != nil {
		t.Fatalf("gunzip provider: %v", err)
	}
	defer gr.Close()
	var decoded ProviderCatalog
	if err := json.NewDecoder(gr).Decode(&decoded); err != nil {
		t.Fatalf("decode provider: %v", err)
	}
	if len(decoded.Tracks) != 1 || !strings.HasPrefix(decoded.Tracks[0][0].(string), "KV") {
		t.Fatalf("unexpected provider tracks: %+v", decoded.Tracks)
	}

	// 4. LoadExistingTracksFromS3 reads back the uploaded gzipped catalog.
	loadedTracks, err := LoadExistingTracksFromS3(context.Background(), s3m, "b")
	if err != nil {
		t.Fatalf("LoadExistingTracksFromS3: %v", err)
	}
	if len(loadedTracks) != 1 || loadedTracks[0].Code != "KV12617" {
		t.Fatalf("unexpected loaded tracks: %+v", loadedTracks)
	}

	// 5. SaveCheckpointToS3 and LoadCheckpointFromS3 round-trip.
	cp := &BackfillCheckpoint{
		CompletedArtists: map[string]bool{"/karaoke/queen/": true},
		Tracks:           map[string]Track{"KV12617": {Code: "KV12617", Artist: "Queen", Title: "Bohemian Rhapsody", URL: "/karaoke/queen/bohemian-rhapsody.html"}},
	}
	if err := SaveCheckpointToS3(context.Background(), s3m, "b", cp); err != nil {
		t.Fatalf("SaveCheckpointToS3: %v", err)
	}
	gotCP, err := LoadCheckpointFromS3(context.Background(), s3m, "b")
	if err != nil || gotCP == nil || !gotCP.CompletedArtists["/karaoke/queen/"] || len(gotCP.Tracks) != 1 {
		t.Fatalf("unexpected loaded checkpoint: %+v err=%v", gotCP, err)
	}
}
