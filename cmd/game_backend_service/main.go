package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	gamebackend "github.com/example/game-backend-error-grouper"
)

func main() {
	client, err := gamebackend.NewClientFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	infrai := gamebackend.NewInfrai(client)
	_ = infrai.Errors.Capture

	flagKey := strings.TrimSpace(os.Getenv("MODERATION_FLAG_KEY"))
	if flagKey == "" {
		log.Fatal("MODERATION_FLAG_KEY is required")
	}

	processor := gamebackend.NewIncidentProcessor(infrai.Errors, infrai.Flags, flagKey)

	mux := http.NewServeMux()
	mux.HandleFunc("/incidents", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		var in gamebackend.IncidentInput
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()

		result, err := processor.ProcessIncident(ctx, in)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, result)
	})

	log.Println("listening on :8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatal(err)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
