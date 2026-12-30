// Package catalog compiles public, immutable song catalog assets.
package catalog

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"micup.live/server/internal/models"
)

const contentTypeJSON = "application/json"

// Options controls a deterministic catalog compilation.
type Options struct {
	SchemaVersion int
	ShardSize     int
}

// Asset is one upload-ready catalog object relative to a catalog version prefix.
type Asset struct {
	Path            string
	Body            []byte
	ContentType     string
	ContentEncoding string
}

// Manifest identifies the public files needed to browse one catalog version.
type Manifest struct {
	SchemaVersion int                       `json:"schema_version"`
	CatalogID     string                    `json:"catalog_id"`
	Total         int                       `json:"total"`
	Letters       map[string]LetterManifest `json:"letters"`
	SearchPath    string                    `json:"search_path"`
}

// LetterManifest describes the song count for one title-initial bucket.
type LetterManifest struct {
	Count  int      `json:"count"`
	Shards []string `json:"shards,omitempty"`
}

// Compilation is a complete immutable catalog build ready for object storage.
// LocationsAsset is optional host-only metadata uploaded under private/songbooks/{id}/
// and must never be placed in public catalog prefixes.
type Compilation struct {
	CatalogID      string
	LocationsHash  string
	Manifest       Manifest
	Assets         []Asset
	LocationsAsset *Asset
	HiddenAsset    *Asset
}

// PrivateLocationsPrefix returns the immutable S3 prefix for one private locations snapshot.
func PrivateLocationsPrefix(songbookID, catalogID, locationsHash string) string {
	return "private/songbooks/" + songbookID + "/" + catalogID + "/" + locationsHash
}

// PrivateLocationsKey returns the immutable S3 object key for one private locations snapshot.
func PrivateLocationsKey(songbookID, catalogID, locationsHash string) string {
	return PrivateLocationsPrefix(songbookID, catalogID, locationsHash) + "/locations.json.gz"
}

// LegacyPrivateLocationsKey returns the pre-pointer S3 key used by songbooks
// published before immutable private location pointers existed.
func LegacyPrivateLocationsKey(songbookID, catalogID string) string {
	return "private/songbooks/" + songbookID + "/" + catalogID + "/locations.json.gz"
}

type publicTrack struct {
	ID          string `json:"song_id"`
	Artist      string `json:"artist"`
	Title       string `json:"title"`
	Label       string `json:"label,omitempty"`
	Genre       string `json:"genre,omitempty"`
	Disc        string `json:"disc,omitempty"`
	Source      string `json:"source,omitempty"`
	VideoURL    string `json:"video_url,omitempty"`
	CanonicalID string `json:"canonical_id,omitempty"`
	IsCustom    bool   `json:"is_custom,omitempty"`
	SortKey     string `json:"-"`
}

type searchDocument struct {
	Tracks []publicTrack `json:"songs"`
}

// Compile turns available songs into deterministic public catalog assets. The
// resulting CatalogID is a content hash, enabling identical imports to reuse
// the same S3 objects and catalog version record.
func Compile(songs []*models.Song, options Options) (*Compilation, error) {
	if options.SchemaVersion <= 0 {
		return nil, fmt.Errorf("compile catalog: schema version is required")
	}
	if options.ShardSize < 0 {
		return nil, fmt.Errorf("compile catalog: shard size must be positive")
	}

	tracks, hiddenTracks, locations := canonicalTracks(songs)
	catalogID := catalogID(options.SchemaVersion, tracks)
	letterCounts := make(map[string]int)
	for _, track := range tracks {
		letterCounts[titleLetter(track.Title)]++
	}

	manifest := Manifest{
		SchemaVersion: options.SchemaVersion,
		CatalogID:     catalogID,
		Total:         len(tracks),
		Letters:       make(map[string]LetterManifest, len(letterCounts)),
		SearchPath:    "search.json.gz",
	}
	for letter, count := range letterCounts {
		manifest.Letters[letter] = LetterManifest{Count: count}
	}
	assets := make([]Asset, 0, 2)

	searchBody, err := gzipJSON(searchDocument{Tracks: tracks})
	if err != nil {
		return nil, fmt.Errorf("compile catalog search: %w", err)
	}
	assets = append(assets, Asset{Path: manifest.SearchPath, Body: searchBody, ContentType: contentTypeJSON, ContentEncoding: "gzip"})
	manifestBody, err := json.Marshal(manifest)
	if err != nil {
		return nil, fmt.Errorf("compile catalog manifest: %w", err)
	}
	assets = append(assets, Asset{Path: "manifest.json", Body: manifestBody, ContentType: contentTypeJSON})

	var (
		locationsAsset *Asset
		hiddenAsset    *Asset
		locationsHash  string
	)
	if len(locations) > 0 || len(hiddenTracks) > 0 {
		locBody, err := gzipJSON(locations)
		if err != nil {
			return nil, fmt.Errorf("compile catalog locations: %w", err)
		}
		locationsAsset = &Asset{Path: "locations.json.gz", Body: locBody, ContentType: contentTypeJSON, ContentEncoding: "gzip"}
		hasher := sha256.New()
		hasher.Write(locBody)
		if len(hiddenTracks) > 0 {
			hiddenBody, err := gzipJSON(searchDocument{Tracks: hiddenTracks})
			if err != nil {
				return nil, fmt.Errorf("compile catalog hidden tracks: %w", err)
			}
			hasher.Write(hiddenBody)
			hiddenAsset = &Asset{Path: "hidden.json.gz", Body: hiddenBody, ContentType: contentTypeJSON, ContentEncoding: "gzip"}
		}
		locationsHash = hex.EncodeToString(hasher.Sum(nil))
	}
	return &Compilation{
		CatalogID:      catalogID,
		LocationsHash:  locationsHash,
		Manifest:       manifest,
		Assets:         assets,
		LocationsAsset: locationsAsset,
		HiddenAsset:    hiddenAsset,
	}, nil
}

func canonicalTracks(songs []*models.Song) ([]publicTrack, []publicTrack, map[string]string) {
	unique := make(map[string]publicTrack, len(songs))
	hiddenUnique := make(map[string]publicTrack)
	locations := make(map[string]string)
	for _, song := range songs {
		if song == nil {
			continue
		}
		track := publicTrack{
			Artist: normalize(song.Artist), Title: normalize(song.Title), Genre: normalize(song.Genre),
			Disc: normalize(song.Disc), Source: normalize(song.Source), VideoURL: strings.TrimSpace(song.VideoURL),
			CanonicalID: strings.TrimSpace(song.CanonicalID), IsCustom: song.IsCustom,
		}
		if track.Title == "" && track.Artist == "" {
			continue
		}
		track.Label = models.BuildLabel(track.Artist, track.Title)
		track.ID = trackID(track)
		track.SortKey = strings.ToLower(track.Title) + "\x00" + strings.ToLower(track.Artist) + "\x00" + track.ID
		if loc := strings.TrimSpace(song.Location); loc != "" {
			locations[track.ID] = loc
		}
		if song.IsAvailable {
			unique[track.ID] = track
			delete(hiddenUnique, track.ID)
		} else if _, isVisible := unique[track.ID]; !isVisible {
			hiddenUnique[track.ID] = track
		}
	}
	tracks := make([]publicTrack, 0, len(unique))
	for _, track := range unique {
		tracks = append(tracks, track)
	}
	sort.Slice(tracks, func(i, j int) bool {
		return tracks[i].SortKey < tracks[j].SortKey
	})
	hidden := make([]publicTrack, 0, len(hiddenUnique))
	for _, track := range hiddenUnique {
		hidden = append(hidden, track)
	}
	sort.Slice(hidden, func(i, j int) bool {
		return hidden[i].SortKey < hidden[j].SortKey
	})
	return tracks, hidden, locations
}

func catalogID(schemaVersion int, tracks []publicTrack) string {
	hash := sha256.New()
	fmt.Fprintf(hash, "schema:%d\n", schemaVersion)
	for _, track := range tracks {
		hash.Write([]byte(track.ID))
		hash.Write([]byte{'\n'})
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil))
}

func trackID(track publicTrack) string {
	key := track.Artist + "\x00" + track.Title + "\x00" + track.Genre + "\x00" + track.Disc + "\x00" + track.VideoURL
	if track.Source != "" {
		key += "\x00" + track.Source
	}
	sum := sha256.Sum256([]byte(key))
	return "trk_" + hex.EncodeToString(sum[:])[:24]
}

func titleLetter(title string) string {
	for _, r := range strings.TrimSpace(title) {
		r = unicode.ToUpper(r)
		if r >= 'A' && r <= 'Z' {
			return string(r)
		}
		return "#"
	}
	return "#"
}

func normalize(value string) string {
	value = strings.TrimSpace(value)
	if !strings.ContainsAny(value, "\t\n\r") && !strings.Contains(value, "  ") {
		return value
	}
	return strings.Join(strings.Fields(value), " ")
}

func gzipJSON(value any) ([]byte, error) {
	var buffer bytes.Buffer
	writer, err := gzip.NewWriterLevel(&buffer, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	writer.Header.ModTime = time.Unix(0, 0)
	writer.Header.OS = 255
	encoder := json.NewEncoder(writer)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
