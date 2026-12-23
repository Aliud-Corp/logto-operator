package logtofake

import "net/http"

// CaptchaProvider returns the config of the stored CAPTCHA provider (a copy), nil when there is none.
func (s *Server) CaptchaProvider() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.captcha == nil {
		return nil
	}
	return copyObject(s.captcha["config"].(map[string]any))
}

// GetCaptchaProvider is GET /api/captcha-provider: 404 while there is none, and the secret key in clear (measured).
func (s *Server) GetCaptchaProvider(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.captcha == nil {
		notFound(w)
		return
	}
	writeJSON(w, http.StatusOK, s.captcha)
}

// UpdateCaptchaProvider is PUT /api/captcha-provider: the config replaces the stored one whole.
func (s *Server) UpdateCaptchaProvider(w http.ResponseWriter, r *http.Request) {
	body, ok := decode(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	config, _ := body["config"].(map[string]any)
	s.captcha = object{"tenantId": "default", "id": "captcha", "config": config, "createdAt": now(), "updatedAt": now()}
	writeJSON(w, http.StatusOK, s.captcha)
}
