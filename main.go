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
	_"strings"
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
    mux := SetupRoutes()
    srv := &http.Server{Addr: ":8080", Handler: mux}

    if err := loadData(); err != nil {
        log.Printf("Ошибка загрузки данных: %v", err)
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