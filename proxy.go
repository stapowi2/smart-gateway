package main

import (
	"os"
	"context"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

func getAuthToken() string {
	token := os.Getenv("PROXY_AUTH_TOKEN")

	if token == "" {
		return "default"
	}
	return token
}

const (
	TargetURL = "https://httpbin.org"
)

func main() {
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	http.HandleFunc("/", loggingMiddleware(authMiddleware(proxyHandler())))

	log.Fatal(http.ListenAndServe(":8080", nil))
}

func loggingMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next(w, r)
		log.Printf("[%s] %s %s | Duration: %v", r.Method, r.RemoteAddr, r.URL.Path, time.Since(start))
	}
}

func authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get("X-Auth-Token")
		if token != getAuthToken() {
			log.Printf("Unauthorized access attempt from %s", r.RemoteAddr)
			http.Error(w, "Forbidden: Invalid Auth Token", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func proxyHandler() http.HandlerFunc {
	client := &http.Client{Timeout: 15 * time.Second}

	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		req, _ := http.NewRequestWithContext(ctx, r.Method, TargetURL+r.URL.Path, r.Body)
		
		for k, vv := range r.Header {
			for _, v := range vv {
				req.Header.Add(k, v)
			}
		}
		req.Header.Del("Accept-Encoding")

		resp, err := client.Do(req)
		if err != nil {
			http.Error(w, "Backend Unreachable", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		bodyBytes, _ := io.ReadAll(resp.Body)
		contentType := resp.Header.Get("Content-Type")

		finalBody := bodyBytes
		if strings.Contains(contentType, "text") || strings.Contains(contentType, "json") {
			modified := strings.ReplaceAll(string(bodyBytes), "origin", "🛡️ SECURE-NODE")
			finalBody = []byte(modified)
		}

		for k, vv := range resp.Header {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		w.Write(finalBody)
	}
}