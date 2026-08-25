package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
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


func TestShortenhandler(t *testing.T){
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

	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil{
		t.Fatalf("cant parse response: %v", err)
	}

	if resp.ShortCode == ""{
		t.Errorf("Short code must not be empty")

	}
	if len(resp.ShortCode) != 6 {
		t.Errorf("length of short code should be 6, got %v", len(resp.ShortCode))
	}

}