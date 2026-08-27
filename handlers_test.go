package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	_ "time"
)

// helpers
func createLink(t *testing.T, mux *http.ServeMux, url string) ShortenResponse {
	t.Helper()

	body, _ := json.Marshal(ShortenRequest{URL: url})
	req := httptest.NewRequest("POST", "/shorten", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("createLink: ожидался 200, получили %d: %s", w.Code, w.Body.String())
	}

	var resp ShortenResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("createLink: не удалось распарсить ответ: %v", err)
	}
	return resp
}

func doRequest(t *testing.T, mux *http.ServeMux, method, path string, body string) *httptest.ResponseRecorder {
	t.Helper()

	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}

	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	return w
}

// POST/shorten
func TestShortenhandler(t *testing.T) {
	resetStore()
	mux := SetupRoutes()

	body := `{"url": "https://google.com"}`

	req := httptest.NewRequest("POST", "/shorten", bytes.NewBuffer([]byte(body)))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Want 200, got %d", w.Code)
	}

	var resp ShortenResponse

	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("cant parse response: %v", err)
	}

	if resp.ShortCode == "" {
		t.Errorf("Short code must not be empty")

	}
	if len(resp.ShortCode) != 6 {
		t.Errorf("length of short code should be 6, got %v", len(resp.ShortCode))
	}

}

func TestShortenHandler_Validation(t *testing.T) {
	resetStore()
	mux := SetupRoutes()
	tests := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{"пустой URL", `{"url":""}`, http.StatusBadRequest},
		{"нет поля url", `{}`, http.StatusBadRequest},
		{"невалидный JSON", `{invalid}`, http.StatusBadRequest},
		{"невалидный URL", `{"url":"javascript:alert(1)"}`, http.StatusBadRequest},
		{"ftp схема", `{"url":"ftp://files.com"}`, http.StatusBadRequest},
	}

	for _, tC := range tests {

		t.Run(tC.name, func(t *testing.T) {
			w := doRequest(t, mux, "POST", "/shorten", tC.body)
			if w.Code != tC.wantStatus {
				t.Errorf("expected: %d, got %d", tC.wantStatus, w.Code)
			}
		})

	}
}

func TestShortenHandler_Deduplication(t *testing.T) {
	resetStore()

	mux := SetupRoutes()

	url := "https://google.com"

	resp1 := createLink(t, mux, url)
	resp2 := createLink(t, mux, url)

	if resp1.ShortCode != resp2.ShortCode {
		t.Errorf("expected the same code, got %s, %s", resp1.ShortCode, resp2.ShortCode)
	}
	if !resp1.CreatedAt.Equal(resp2.CreatedAt) {
		t.Error("CreatedAt should be the same for both")
	}
}

func TestShortenhandler_DifferentURLs(t *testing.T) {

	resetStore()
	mux := SetupRoutes()

	resp1 := createLink(t, mux, "https://google.com")
	resp2 := createLink(t, mux, "https://github.com")

	if resp1.ShortCode == resp2.ShortCode {
		t.Errorf("codes shold be different for different URLs")
	}
}

func TestRedirect(t *testing.T) {
	resetStore()
	mux := SetupRoutes()

	resp := createLink(t, mux, "https://google.com")

	t.Run("successful redirect", func(t *testing.T) {

		w := doRequest(t, mux, "GET", "/"+resp.ShortCode, "")

		if w.Code != http.StatusFound {
			t.Errorf("expected 302, got %v", w.Code)

		}
		location := w.Header().Get("Location")
		if location != "https://google.com" {
			t.Errorf("expected redirect on google.com, got %s", location)
		}
	})

	t.Run("does not existing redirect", func(t *testing.T) {

		w := doRequest(t, mux, "GET", "/noexistpath1231421", "")
		if w.Code != http.StatusNotFound {
			t.Errorf("expected 404, got: %v", w.Code)
		}

	})
}

// check clicks on GET/stats/{code}
func TestRedirecthandler_ClickCounter(t *testing.T) {
	resetStore()
	mux := SetupRoutes()

	resp := createLink(t, mux, "https://google.com")

	for i := 0; i < 5; i++ {
		doRequest(t, mux, "GET", "/"+resp.ShortCode, "")
	}

	w := doRequest(t, mux, "GET", "/stats/"+resp.ShortCode, "")

	var stats Stats

	json.NewDecoder(w.Body).Decode(&stats)

	if stats.Clicks != 5 {
		t.Errorf("expected 5 clicks, got %v", stats.Clicks)
	}
}

//	PUT/{code}

func TestUpdateHandler_Success(t *testing.T) {
	resetStore()
	mux := SetupRoutes()

	resp := createLink(t, mux, "https://google.com")

	t.Run("successful update", func(t *testing.T) {
		w := doRequest(t, mux, "PUT", "/"+resp.ShortCode, `{"url":"https://github.com"}`)

		if w.Code != http.StatusOK {
			t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
		}

		w = doRequest(t, mux, "GET", "/"+resp.ShortCode, "")
		location := w.Header().Get("Location")
		if location != "https://github.com" {
			t.Errorf("expected github.com, got %s", location)
		}
	})

	t.Run("update code on new URL", func(t *testing.T) {
		resp2 := createLink(t, mux, "https://google.com")

		w := doRequest(t, mux, "PUT", "/"+resp2.ShortCode, `{"url":"https://github.com"}`)

		if w.Code != http.StatusOK {
			t.Errorf("expected 200, got %d", w.Code)
		}
	})
}

func TestUpdateHandler_Validation(t *testing.T) {
	resetStore()
	mux := SetupRoutes()

	resp := createLink(t, mux, "https://google.com")

	tests := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{"empty URL", `{"url":""}`, http.StatusBadRequest},
		{"invalid JSON", `{invalid}`, http.StatusBadRequest},
		{"invalid URL", `{"url":"javascript:alert(1)"}`, http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doRequest(t, mux, "PUT", "/"+resp.ShortCode, tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("expected %d, got %d", tt.wantStatus, w.Code)
			}
		})
	}
}

func TestUpdateHandler_NotFound(t *testing.T) {
	resetStore()
	mux := SetupRoutes()

	w := doRequest(t, mux, "PUT", "/nonexistent", `{"url":"https://github.com"}`)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

// DELETE/{code}
func TestDeleteHandler_Success(t *testing.T) {
	resetStore()

	mux := SetupRoutes()

	resp := createLink(t, mux, "https://google.com")
	t.Run("successful deleting", func(t *testing.T) {
		w := doRequest(t, mux, "DELETE", "/"+resp.ShortCode, "")
		if w.Code != http.StatusOK {
			t.Errorf("expected 200, got %d", w.Code)

		}

		w = doRequest(t, mux, "GET", "/"+resp.ShortCode, "")

		if w.Code != http.StatusNotFound {
			t.Errorf("expected 404, got %d", w.Code)
		}
	})
}

func TestDeleteHandler_NotFound(t *testing.T) {
	resetStore()
	mux := SetupRoutes()

	w := doRequest(t, mux, "DELETE", "/nonexistent", "")

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestDeleteHandler_DoubleDelete(t *testing.T) {
	resetStore()

	mux := SetupRoutes()

	resp := createLink(t, mux, "https://google.com")
	t.Run("double deleting", func(t *testing.T) {
		w := doRequest(t, mux, "DELETE", "/"+resp.ShortCode, "")
		if w.Code != http.StatusOK {
			t.Errorf("expected 200, got %d", w.Code)

		}

		w = doRequest(t, mux, "DELETE", "/"+resp.ShortCode, "")

		if w.Code != http.StatusNotFound {
			t.Errorf("expected 404, got %d", w.Code)
		}
	})
}

//	GET/stats/{code}

func TestStatsHandler_Success(t *testing.T){
	resetStore()
	mux := SetupRoutes()
	url := "https://google.com"
	resp := createLink(t, mux, url)
	
	for i := 0; i < 3; i++ {
		doRequest(t, mux, "GET", "/" + resp.ShortCode, "")
	}

	w := doRequest(t, mux, "GET", "/stats/" + resp.ShortCode, "")

	var stats Stats

	if err := json.NewDecoder(w.Body).Decode(&stats); err != nil {
		t.Fatalf("error while parse json: %v", err)
	}
	if stats.Clicks != 3 {
		t.Errorf("expected 3 clicks, got %d", stats.Clicks)

	}

	if stats.CreatedAt.IsZero() {
		t.Errorf("createdAt can not be 0")

	}
	
	if stats.OriginalURL != url {
		t.Errorf("URL: expected %s, got %s", url, stats.OriginalURL)
	}
	if stats.ShortCode != resp.ShortCode {
		t.Errorf("shortCode: expected %s, got %s", resp.ShortCode, stats.ShortCode)
	}
	
}

func TestStatsHandler_NotFound(t *testing.T) {
	resetStore()
	mux := SetupRoutes()

	w := doRequest(t, mux, "GET", "/stats/noexists1213", "")

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}