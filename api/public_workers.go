package api

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/etclabscore/open-etc-pool/storage"
)

func (s *ApiServer) WorkersIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.Header().Set("Cache-Control", "public, max-age=5")
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	ttl := s.statsIntv
	if ttl <= 0 {
		ttl = 30 * time.Second
	}

	s.publicWorkersMu.Lock()
	now := time.Now().UnixMilli()
	cached := s.publicWorkersCache.Load()
	if cached == nil || now-s.publicWorkersUpdatedAt.Load() >= ttl.Milliseconds() {
		if len(s.publicWorkerSecret) != 32 {
			s.publicWorkersMu.Unlock()
			http.Error(w, "Worker telemetry temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		fresh, err := s.backend.CollectPublicWorkersStats(s.hashrateWindow, s.hashrateLargeWindow, s.publicWorkerSecret)
		if err != nil {
			log.Printf("Failed to collect public worker telemetry: %v", err)
			if cached == nil {
				s.publicWorkersMu.Unlock()
				http.Error(w, "Worker telemetry temporarily unavailable", http.StatusServiceUnavailable)
				return
			}
		} else {
			s.publicWorkersCache.Store(fresh)
			s.publicWorkersUpdatedAt.Store(now)
			cached = fresh
		}
	}
	s.publicWorkersMu.Unlock()

	result, ok := cached.(*storage.PublicWorkersStats)
	if !ok || result == nil {
		http.Error(w, "Worker telemetry temporarily unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := json.NewEncoder(w).Encode(result); err != nil {
		log.Printf("Failed to encode public worker telemetry: %v", err)
	}
}
