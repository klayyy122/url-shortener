package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
)

type ShortenRequest struct {
	URL string `json:"url"`
}

type ShortenResponse struct {
	ShortCode string    `json:"short_code"`
	CreatedAt time.Time `json:"created_at"`
}

type UpdateRequest struct {
	URL string `json:"url"`
}

type Stats struct {
	ShortCode   string    `json:"short_code"`
	OriginalURL string    `json:"url"`
	Clicks      int       `json:"clicks"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type LinkInfo struct {
	OriginalURL string    `json:"original_url"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Clicks      int       `json:"clicks"`
}

var (
	urlStore  = make(map[string]LinkInfo) // shortCode -> LinkInfo
	urlToCode = make(map[string]string)   // originalURL -> shortCode
	mu        sync.RWMutex
	rng       = rand.New(rand.NewSource(time.Now().UnixNano()))
)

const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func generateShortCode() string {
	for {
		b := make([]byte, 6)
		for i := range b {
			b[i] = letters[rng.Intn(len(letters))]
		}
		code := string(b)
		// Проверка коллизий (мьютекс уже взят вызывающим кодом)
		if _, exists := urlStore[code]; !exists {
			return code
		}
	}
}

func validateURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return fmt.Errorf("некорректный URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("разрешены только http/https схемы")
	}
	return nil
}

func main() {
	
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			html := `
			<!DOCTYPE html>
			<html>
			<head><meta charset="UTF-8"><title>Сокращатель ссылок</title></head>
			<body>
				<h2>🔗 Сократи ссылку</h2>
				<form action="/shorten" method="POST">
					<input type="url" name="url" placeholder="Введите длинную ссылку" required>
					<button type="submit">Сократить</button>
				</form>
				<hr>
				<h3>📊 API Эндпоинты:</h3>
				<ul>
					<li>POST /shorten — создать ссылку</li>
					<li>GET /{code} — редирект</li>
					<li>PUT /update/{code} — обновить ссылку</li>
					<li>DELETE /delete/{code} — удалить ссылку</li>
					<li>GET /stats/{code} — статистика</li>
				</ul>
			</body>
			</html>`
			fmt.Fprint(w, html)
			return
		}

		
		if r.URL.Path != "/" && r.Method == http.MethodGet {
			shortCode := strings.TrimPrefix(r.URL.Path, "/")
			if strings.HasPrefix(shortCode, "shorten") ||
				strings.HasPrefix(shortCode, "update/") ||
				strings.HasPrefix(shortCode, "delete/") ||
				strings.HasPrefix(shortCode, "stats/") {
				http.NotFound(w, r)
				return
			}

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
			return
		}

		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
	})


	http.HandleFunc("/shorten", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
			return
		}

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
			if err := r.ParseMultipartForm(10 << 20); err != nil {
				if err := r.ParseForm(); err != nil {
					http.Error(w, "Ошибка парсинга формы", http.StatusBadRequest)
					return
				}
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
	})

	http.HandleFunc("/update/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		shortCode := strings.TrimPrefix(r.URL.Path, "/update/")
		if shortCode == "" {
			http.Error(w, "Не указан короткий код", http.StatusBadRequest)
			return
		}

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
	})

	
	http.HandleFunc("/delete/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		shortCode := strings.TrimPrefix(r.URL.Path, "/delete/")
		if shortCode == "" {
			http.Error(w, "Не указан короткий код", http.StatusBadRequest)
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
		delete(urlStore, shortCode)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"message":    "Ссылка удалена",
			"short_code": shortCode,
		})
	})

	
	http.HandleFunc("/stats/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
			return
		}

		shortCode := strings.TrimPrefix(r.URL.Path, "/stats/")
		if shortCode == "" {
			http.Error(w, "Не указан короткий код", http.StatusBadRequest)
			return
		}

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
	})

	srv := &http.Server{Addr: ":8080", Handler: nil}

	
	if err := loadData(); err != nil {
		log.Printf("Ошибка загрузки данных (будет пустая БД): %v", err)
	}

	go func() {
		log.Println("Сервер запущен на http://localhost:8080")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Ошибка запуска: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Получен сигнал завершения...")

	
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("Ошибка при shutdown: %v", err)
	}

	
	if err := saveData(); err != nil {
		log.Printf("Ошибка сохранения данных: %v", err)
	} else {
		log.Println("Данные сохранены на диск")
	}

	log.Println("Сервер остановлен")
}

func saveData() error {
	mu.RLock()
	defer mu.RUnlock()

	tmpFile := "links.json.tmp"
	file, err := os.Create(tmpFile)
	if err != nil {
		return err
	}

	if err := json.NewEncoder(file).Encode(urlStore); err != nil {
		file.Close()
		os.Remove(tmpFile)
		return err
	}

	if err := file.Sync(); err != nil {
		file.Close()
		os.Remove(tmpFile)
		return err
	}
	file.Close()

	return os.Rename(tmpFile, "links.json")
}


func loadData() error {
	file, err := os.Open("links.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil // файла нет — начинаем с пустой БД
		}
		return err
	}
	defer file.Close()

	mu.Lock()
	defer mu.Unlock()

	if err := json.NewDecoder(file).Decode(&urlStore); err != nil {
		return err
	}

	
	for code, info := range urlStore {
		urlToCode[info.OriginalURL] = code
	}
	return nil
}