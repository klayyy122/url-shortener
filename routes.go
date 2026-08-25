package main

import (
	"fmt"
	"net/http"
)


func SetupRoutes() *http.ServeMux {
	
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		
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
				<h3>API Эндпоинты:</h3>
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
			
		})

		mux.HandleFunc("POST /shorten", handleShorten)
		mux.HandleFunc("PUT /{code}", handleUpdate)
		mux.HandleFunc("DELETE /{code}", handleDelete)
		mux.HandleFunc("GET /stats/{code}", handleStats)
		mux.HandleFunc("GET /{code}", handleRedirect)

		return mux
}

