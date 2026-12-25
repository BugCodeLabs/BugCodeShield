package agent

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"bugcode-shield/internal/auth"
	"bugcode-shield/internal/httputil"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		host := strings.ToLower(u.Hostname())
		return host == "localhost" || host == "127.0.0.1"
	},
}

func (s *Service) Stream(hub *Hub, parser interface{ ParseToken(string) (string, error) }) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get("Authorization")
		if strings.HasPrefix(token, "Bearer ") {
			token = strings.TrimSpace(strings.TrimPrefix(token, "Bearer "))
		} else {
			token = strings.TrimSpace(r.URL.Query().Get("token"))
		}
		userID, err := parser.ParseToken(token)
		if err != nil {
			httputil.WriteAppError(w, httputil.ErrUnauthorized)
			return
		}
		job, err := s.loadJob(auth.WithUserID(r.Context(), userID), userID, chi.URLParam(r, "jobID"))
		if err != nil {
			writeJobErr(w, err)
			return
		}
		conn, err := wsUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		events, err := s.listEvents(r.Context(), job.ID)
		if err == nil {
			_ = conn.WriteJSON(map[string]any{"type": "snapshot", "job": job, "events": events})
		}
		watch, cancel := hub.Watch(job.ID)
		defer cancel()
		// Reading is what notices a closed browser tab and answers pings.
		conn.SetReadLimit(512)
		closed := make(chan struct{})
		go func() {
			defer close(closed)
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}()
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-closed:
				return
			case <-ticker.C:
				if err := conn.WriteControl(websocket.PingMessage, []byte("ping"), time.Now().Add(5*time.Second)); err != nil {
					return
				}
			case ev := <-watch:
				if err := conn.WriteJSON(ev); err != nil {
					return
				}
			}
		}
	}
}
