package main

import (
	_ "bytes"
	"encoding/json"
	_ "encoding/json"
	_ "net/http"
	_ "net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func resetStore() {
    mu.Lock()
    defer mu.Unlock()
    urlStore = make(map[string]LinkInfo)
    urlToCode = make(map[string]string)
}
func TestValidateURL(t *testing.T) {
	testCases := []struct {
		name string
		input string
		wantErr bool
		
	}{
		{
			name: "valid http url",
			input: "http://localhost:8080/",
			wantErr: false,
			
		},
		{
			name: "valid https url",
			input: "https://google.com",
			wantErr: false,
			
		},
		{
			name: "empty string",
			input: "",
			wantErr: true,
			
		},
		{
			name: "no scheme",
			input: "google.com",
			wantErr: true,
			
		},
	}
	for _, tC := range testCases {
		t.Run(tC.name, func(t *testing.T) {
			err := validateURL(tC.input)

			if (err != nil ) != tC.wantErr {
				t.Errorf("validateURL(%q): error = %v, wantErr = %v", tC.name, tC.input, tC.wantErr)
			}
		})
	}
}


func TestGenerateShortCode(t *testing.T) {
	resetStore()

	for i := 0; i < 10; i++ {
		code := generateShortCode()

		if len(code) != 6 {
			t.Errorf("expected length: 6, got: %d", len(code))
		}
	}
}


func TestPersistence_SaveAndLoad(t *testing.T) {
	
	tmpDir := t.TempDir()
	originalPath := "links.json"
	testPath := filepath.Join(tmpDir, "links.json")

	resetStore()

	
	mu.Lock()
	urlStore["test123"] = LinkInfo{
		OriginalURL: "https://google.com",
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
		Clicks:      42,
	}
	urlToCode["https://google.com"] = "test123"
	mu.Unlock()


	t.Run("сохранение", func(t *testing.T) {
		mu.RLock()
		data := urlStore
		mu.RUnlock()

		file, err := os.Create(testPath)
		if err != nil {
			t.Fatalf("can not create a file: %v", err)
		}
		defer file.Close()

		if err := json.NewEncoder(file).Encode(data); err != nil {
			t.Fatalf("can not write, %v", err)
		}
	})

	
	t.Run("загрузка", func(t *testing.T) {
		resetStore()

		file, err := os.Open(testPath)
		if err != nil {
			t.Fatalf("can not open file: %v", err)
		}
		defer file.Close()

		mu.Lock()
		if err := json.NewDecoder(file).Decode(&urlStore); err != nil {
			t.Fatalf("can not read: %v", err)
		}
		for code, info := range urlStore {
			urlToCode[info.OriginalURL] = code
		}
		mu.Unlock()

		
		mu.RLock()
		info, ok := urlStore["test123"]
		mu.RUnlock()

		if !ok {
			t.Fatal("key test123 did not foun after load")
		}
		if info.OriginalURL != "https://google.com" {
			t.Errorf("URL is not the same: %s", info.OriginalURL)
		}
		if info.Clicks != 42 {
			t.Errorf("Clicks: expected 42, got %d", info.Clicks)
		}

		
		mu.RLock()
		code, ok := urlToCode["https://google.com"]
		mu.RUnlock()

		if !ok || code != "test123" {
			t.Errorf("back map doesnot recover: %s", code)
		}
	})

	
	_ = originalPath
}

func TestLoadData_FileNotFound(t *testing.T) {
	resetStore()

	
	err := loadData()

	
	if err != nil {
		t.Errorf("expected nil for non existing file, got %v", err)
	}
}
