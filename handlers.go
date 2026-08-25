// handlers.go
package main

import (
    "encoding/json"
    "net/http"
    "strings"
    "time"
)

func handleShorten(w http.ResponseWriter, r *http.Request) {
    var longURL string
    contentType := r.Header.Get("Content-Type")

    if strings.HasPrefix(contentType, "application/json") {
        var req ShortenRequest
        if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
            http.Error(w, "Неверный JSON", http.StatusBadRequest)
            return
        }
        longURL = req.URL
    } else {
        if err := r.ParseForm(); err != nil {
            http.Error(w, "Ошибка парсинга формы", http.StatusBadRequest)
            return
        }
        longURL = r.FormValue("url")
    }

    if longURL == "" {
        http.Error(w, "Поле url обязательно", http.StatusBadRequest)
        return
    }

    if err := validateURL(longURL); err != nil {
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }

    mu.Lock()
    defer mu.Unlock()

    now := time.Now()
    var shortCode string
    var createdAt time.Time

    if existingCode, exists := urlToCode[longURL]; exists {
        shortCode = existingCode
        createdAt = urlStore[shortCode].CreatedAt
    } else {
        shortCode = generateShortCode()
        createdAt = now
        info := LinkInfo{
            OriginalURL: longURL,
            CreatedAt:   now,
            UpdatedAt:   now,
            Clicks:      0,
        }
        urlStore[shortCode] = info
        urlToCode[longURL] = shortCode
    }

    resp := ShortenResponse{
        ShortCode: shortCode,
        CreatedAt: createdAt,
    }

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(resp)
}

func handleRedirect(w http.ResponseWriter, r *http.Request) {
    shortCode := r.PathValue("code")

    mu.Lock()
    info, ok := urlStore[shortCode]
    if !ok {
        mu.Unlock()
        http.NotFound(w, r)
        return
    }
    info.Clicks++
    urlStore[shortCode] = info
    mu.Unlock()

    http.Redirect(w, r, info.OriginalURL, http.StatusFound)
}

func handleUpdate(w http.ResponseWriter, r *http.Request) {
    shortCode := r.PathValue("code")

    var req UpdateRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.URL == "" {
        http.Error(w, "Поле url обязательно", http.StatusBadRequest)
        return
    }

    if err := validateURL(req.URL); err != nil {
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }

    mu.Lock()
    defer mu.Unlock()

    info, ok := urlStore[shortCode]
    if !ok {
        http.NotFound(w, r)
        return
    }

    delete(urlToCode, info.OriginalURL)
    info.OriginalURL = req.URL
    info.UpdatedAt = time.Now()
    urlStore[shortCode] = info
    urlToCode[req.URL] = shortCode

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(map[string]interface{}{
        "message":    "Ссылка обновлена",
        "short_code": shortCode,
        "new_url":    req.URL,
    })
}

func handleDelete(w http.ResponseWriter, r *http.Request) {
    shortCode := r.PathValue("code")

    mu.Lock()
    defer mu.Unlock()

    info, ok := urlStore[shortCode]
    if !ok {
        http.NotFound(w, r)
        return
    }

    delete(urlToCode, info.OriginalURL)
    delete(urlStore, shortCode)

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(map[string]string{
        "message":    "Ссылка удалена",
        "short_code": shortCode,
    })
}

func handleStats(w http.ResponseWriter, r *http.Request) {
    shortCode := r.PathValue("code")

    mu.RLock()
    info, ok := urlStore[shortCode]
    mu.RUnlock()

    if !ok {
        http.NotFound(w, r)
        return
    }

    stats := Stats{
        ShortCode:   shortCode,
        OriginalURL: info.OriginalURL,
        Clicks:      info.Clicks,
        CreatedAt:   info.CreatedAt,
        UpdatedAt:   info.UpdatedAt,
    }
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(stats)
}