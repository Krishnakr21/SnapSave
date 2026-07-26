// Package router configures HTTP routing for the API
package router

import (
	"log"
	"net/http"

	"snapsave-backend/handlers"
	"snapsave-backend/services"
)

func SetupRoutes() *http.ServeMux {
	mux := http.NewServeMux()

	parserService := services.NewParserService()
	mediaHandler := handlers.NewMediaHandler(parserService)

	if parserService.HasIGSession() {
		log.Println("✅ Instagram session configured: Story/Highlights will use full session-based fetching in addition to permalink scraping.")
	} else {
		log.Println("ℹ️  No Instagram session configured (INSTAGRAM_SESSION_ID unset): Story/Highlights will only work via direct permalinks, matching the login-free method most public downloader sites use.")
	}

	mux.HandleFunc("/api/v1/extract", mediaHandler.Extract)
	mux.HandleFunc("/api/v1/download", mediaHandler.DirectDownload)
	mux.HandleFunc("/api/v1/health", mediaHandler.Health)

	// Fallback route
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/" {
			w.Write([]byte(`{"status":"online","service":"SnapSave Go API Backend","docs":"POST /api/v1/extract"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"success":false,"errorCode":"ERR_NOT_FOUND","message":"Route not found."}`))
	})

	return mux
}
