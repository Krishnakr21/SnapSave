// Package main is the entry point for the SnapSave backend server
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"snapsave-backend/router"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8085"
	}

	mux := router.SetupRoutes()

	addr := fmt.Sprintf(":%s", port)
	log.Printf("🚀 SnapSave Go Backend Engine listening on http://localhost%s\n", addr)
	log.Printf("📌 Health endpoint: http://localhost%s/api/v1/health\n", addr)
	log.Printf("📌 Extract endpoint: http://localhost%s/api/v1/extract\n", addr)

	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}
