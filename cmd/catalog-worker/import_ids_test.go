package main

import (
	"testing"

	"micup.live/server/internal/models"
)

const fingerprintB = "fp-b"

func fallbackIDs(songs []*models.Song) map[*models.Song]string {
	normalizeManifestSongs(songs, "sb-1")
	ids := make(map[*models.Song]string, len(songs))
	for _, song := range songs {
		if song != nil {
			ids[song] = song.ID
		}
	}
	return ids
}

func TestNormalizeManifestSongsFallbackIDsSurviveInsertAndReorder(t *testing.T) {
	original := []*models.Song{
		{Fingerprint: "fp-a"}, {Fingerprint: fingerprintB}, {Fingerprint: "fp-c"},
	}
	first := fallbackIDs(original)
	want := map[string]string{}
	for song, id := range first {
		want[song.Fingerprint] = id
	}

	// Same fingerprints after inserting new songs, a nil slot, and reordering.
	changed := []*models.Song{
		{Fingerprint: "fp-new"}, {Fingerprint: "fp-c"}, nil, {Fingerprint: "fp-a"},
		{ID: "explicit-1", Fingerprint: fingerprintB}, {Fingerprint: fingerprintB},
	}
	fallbackIDs(changed)
	for _, song := range changed {
		if song == nil || song.Fingerprint == "fp-new" || song.ID == "explicit-1" {
			continue
		}
		if song.ID != want[song.Fingerprint] {
			t.Fatalf("%s ID changed from %s to %s after insert/reorder", song.Fingerprint, want[song.Fingerprint], song.ID)
		}
		if song.SongbookID != "sb-1" {
			t.Fatalf("%s songbook ID = %q", song.Fingerprint, song.SongbookID)
		}
	}
	if changed[0].ID == "" || changed[4].ID != "explicit-1" {
		t.Fatalf("new song ID %q, explicit ID %q", changed[0].ID, changed[4].ID)
	}
}

func TestNormalizeManifestSongsDuplicateFingerprintsGetUniqueStableIDs(t *testing.T) {
	songs := []*models.Song{
		{Fingerprint: "dup", Title: "first"}, {Fingerprint: "other"}, {Fingerprint: "dup", Title: "second"},
	}
	fallbackIDs(songs)
	if songs[0].ID == songs[2].ID {
		t.Fatalf("duplicate fingerprints share ID %s", songs[0].ID)
	}

	// Moving unrelated songs keeps each occurrence's ID.
	moved := []*models.Song{
		{Fingerprint: "other"}, {Fingerprint: "extra"}, {Fingerprint: "dup", Title: "first"}, {Fingerprint: "dup", Title: "second"},
	}
	fallbackIDs(moved)
	if moved[2].ID != songs[0].ID || moved[3].ID != songs[2].ID {
		t.Fatalf("occurrence IDs moved: got %s/%s, want %s/%s", moved[2].ID, moved[3].ID, songs[0].ID, songs[2].ID)
	}
	if want := "import-"; len(songs[0].ID) != len(want)+24 {
		t.Fatalf("unexpected ID format %q", songs[0].ID)
	}
}
