package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"micup.live/server/internal/models"
)

func TestRouterFavoritesLifecycle_Postgres(t *testing.T) {
	h := setupCrossAdapterTestPostgres(t)

	singer := &models.User{
		ID:          "usr_singer_fav_01",
		Email:       "singer_fav@micup.live",
		DisplayName: "Singer Jane",
		IsHost:      false,
		AuthEpoch:   "epoch_singer_01",
	}
	if err := h.pgStore.CreateUser(h.ctx, singer); err != nil {
		t.Fatalf("create singer: %v", err)
	}
	singerToken := makeHostSessionToken(singer.ID, singer.AuthEpoch, []byte(crossAdapterSigningSecret))

	t.Run("unauthenticated requests return 401", func(t *testing.T) {
		if rec := executeContractRequest(t, h.router, contractRequestSpec{
			Method: http.MethodGet,
			Path:   "/api/v1/auth/favorites",
		}); rec.Code != http.StatusUnauthorized {
			t.Fatalf("GET without token = %d; want 401", rec.Code)
		}
		if rec := executeContractRequest(t, h.router, contractRequestSpec{
			Method: http.MethodPut,
			Path:   "/api/v1/auth/favorites",
			Body:   json.RawMessage(`{}`),
		}); rec.Code != http.StatusUnauthorized {
			t.Fatalf("PUT without token = %d; want 401", rec.Code)
		}
	})

	t.Run("initial GET returns empty non-null arrays", func(t *testing.T) {
		rec := executeContractRequest(t, h.router, contractRequestSpec{
			Method:  http.MethodGet,
			Path:    "/api/v1/auth/favorites",
			Headers: map[string]string{"Authorization": "Bearer " + singerToken},
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("GET initial = %d: %s", rec.Code, rec.Body.String())
		}
		var body models.UserFavorites
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if body.Songs == nil || len(body.Songs) != 0 {
			t.Fatalf("expected empty non-nil songs, got %#v", body.Songs)
		}
		if body.Artists == nil || len(body.Artists) != 0 {
			t.Fatalf("expected empty non-nil artists, got %#v", body.Artists)
		}
	})

	t.Run("PUT normalizes and persists singer favorites in Postgres", func(t *testing.T) {
		payload := json.RawMessage(`{
			"songs": [
				{"artist": "  Queen ", "title": " Bohemian Rhapsody ", "preferred_key": 2, "canonical_id": "c_queen_br"},
				{"artist": "David Bowie", "title": "Heroes", "preferred_key": -1}
			],
			"artists": [
				{"name": " Queen "},
				{"name": "David Bowie"}
			]
		}`)
		putRec := executeContractRequest(t, h.router, contractRequestSpec{
			Method: http.MethodPut,
			Path:   "/api/v1/auth/favorites",
			Headers: map[string]string{
				"Authorization": "Bearer " + singerToken,
				"Content-Type":  "application/json",
			},
			Body: payload,
		})
		if putRec.Code != http.StatusOK {
			t.Fatalf("PUT status = %d: %s", putRec.Code, putRec.Body.String())
		}
		var saved models.UserFavorites
		if err := json.Unmarshal(putRec.Body.Bytes(), &saved); err != nil {
			t.Fatalf("decode saved: %v", err)
		}
		if len(saved.Songs) != 2 || len(saved.Artists) != 2 {
			t.Fatalf("expected 2 songs and 2 artists, got %d songs, %d artists", len(saved.Songs), len(saved.Artists))
		}
		if saved.Songs[0].Artist != "Queen" || saved.Songs[0].Title != "Bohemian Rhapsody" || saved.Songs[0].PreferredKey != 2 {
			t.Fatalf("unexpected normalized song 0: %#v", saved.Songs[0])
		}

		getRec := executeContractRequest(t, h.router, contractRequestSpec{
			Method:  http.MethodGet,
			Path:    "/api/v1/auth/favorites",
			Headers: map[string]string{"Authorization": "Bearer " + singerToken},
		})
		if getRec.Code != http.StatusOK {
			t.Fatalf("GET after PUT = %d: %s", getRec.Code, getRec.Body.String())
		}
		var fetched models.UserFavorites
		if err := json.Unmarshal(getRec.Body.Bytes(), &fetched); err != nil {
			t.Fatalf("decode fetched: %v", err)
		}
		if len(fetched.Songs) != 2 || len(fetched.Artists) != 2 {
			t.Fatalf("expected 2 persisted songs and 2 artists, got %d songs, %d artists", len(fetched.Songs), len(fetched.Artists))
		}
	})

	t.Run("works for authenticated host as well", func(t *testing.T) {
		payload := json.RawMessage(`{"songs":[{"artist":"ABBA","title":"Dancing Queen","preferred_key":0}],"artists":[{"name":"ABBA"}]}`)
		putRec := executeContractRequest(t, h.router, contractRequestSpec{
			Method:  http.MethodPut,
			Path:    "/api/v1/auth/favorites",
			Headers: map[string]string{"Authorization": "Bearer " + h.sessionTokenA},
			Body:    payload,
		})
		if putRec.Code != http.StatusOK {
			t.Fatalf("host PUT = %d: %s", putRec.Code, putRec.Body.String())
		}
		getRec := executeContractRequest(t, h.router, contractRequestSpec{
			Method:  http.MethodGet,
			Path:    "/api/v1/auth/favorites",
			Headers: map[string]string{"Authorization": "Bearer " + h.sessionTokenA},
		})
		if getRec.Code != http.StatusOK {
			t.Fatalf("host GET = %d: %s", getRec.Code, getRec.Body.String())
		}
	})

	t.Run("validation rejects out-of-range key, excess songs, invalid JSON, and oversized body", func(t *testing.T) {
		badKey := executeContractRequest(t, h.router, contractRequestSpec{
			Method:  http.MethodPut,
			Path:    "/api/v1/auth/favorites",
			Headers: map[string]string{"Authorization": "Bearer " + singerToken},
			Body:    json.RawMessage(`{"songs":[{"artist":"Queen","title":"Bohemian Rhapsody","preferred_key":7}],"artists":[]}`),
		})
		if badKey.Code != http.StatusBadRequest {
			t.Fatalf("key > 6 status = %d; want 400", badKey.Code)
		}

		tooMany := make([]models.FavoriteSong, 501)
		for i := range tooMany {
			tooMany[i] = models.FavoriteSong{Artist: fmt.Sprintf("Artist %d", i), Title: fmt.Sprintf("Title %d", i)}
		}
		tooManyBody, _ := json.Marshal(models.UserFavorites{Songs: tooMany})
		overLimit := executeContractRequest(t, h.router, contractRequestSpec{
			Method:  http.MethodPut,
			Path:    "/api/v1/auth/favorites",
			Headers: map[string]string{"Authorization": "Bearer " + singerToken},
			Body:    json.RawMessage(tooManyBody),
		})
		if overLimit.Code != http.StatusBadRequest {
			t.Fatalf("> 500 songs status = %d; want 400", overLimit.Code)
		}

		badJSON := executeContractRequest(t, h.router, contractRequestSpec{
			Method:  http.MethodPut,
			Path:    "/api/v1/auth/favorites",
			Headers: map[string]string{"Authorization": "Bearer " + singerToken},
			Body:    json.RawMessage("invalid-json"),
		})
		if badJSON.Code != http.StatusBadRequest {
			t.Fatalf("invalid JSON status = %d; want 400", badJSON.Code)
		}

		hugePayload := `{"songs":[{"artist":"Queen","title":"` + strings.Repeat("a", 270*1024) + `"}],"artists":[]}`
		huge := executeContractRequest(t, h.router, contractRequestSpec{
			Method:  http.MethodPut,
			Path:    "/api/v1/auth/favorites",
			Headers: map[string]string{"Authorization": "Bearer " + singerToken},
			Body:    json.RawMessage(hugePayload),
		})
		if huge.Code != http.StatusBadRequest && huge.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("> 256KB body status = %d; want 400 or 413", huge.Code)
		}
	})

	t.Run("deleting user returns 401", func(t *testing.T) {
		if _, err := h.pgStore.BeginAccountDeletion(h.ctx, singer.ID, nil); err != nil {
			t.Fatalf("BeginAccountDeletion: %v", err)
		}
		rec := executeContractRequest(t, h.router, contractRequestSpec{
			Method:  http.MethodGet,
			Path:    "/api/v1/auth/favorites",
			Headers: map[string]string{"Authorization": "Bearer " + singerToken},
		})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("deleting user GET = %d; want 401", rec.Code)
		}
	})
}
