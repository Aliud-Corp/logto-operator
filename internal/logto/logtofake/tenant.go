package logtofake

import (
	"net/http"

	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

// Webhooks, token scripts, ID token claims, account center and application access control, as measured on Logto 1.44.0
// and 1.47.0.

func (s *Server) initTenant() {
	if s.hooks != nil {
		return
	}
	s.hooks = newTable("hook", "")
	s.jwtScripts = map[string]object{}
	s.idToken = object{"enabledExtendedClaims": []any{"roles", "organizations", "organization_roles"}}
	s.accountCenter = object{
		"tenantId": "default", "id": "default", "enabled": false, "fields": object{}, "webauthnRelatedOrigins": []any{},
		"deleteAccountUrl": nil, "customCss": nil, "profileFields": nil,
	}
	s.accessRules = map[string]object{}
}

// Webhooks returns the stored webhooks (copies).
func (s *Server) Webhooks() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	var out []map[string]any
	for _, o := range s.hooks.list() {
		out = append(out, copyObject(o))
	}
	return out
}

// JWTScript returns the stored script of a token type ("access-token"), nil when there is none.
func (s *Server) JWTScript(tokenType string) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	if s.jwtScripts[tokenType] == nil {
		return nil
	}
	return copyObject(s.jwtScripts[tokenType])
}

// IDTokenClaims returns the extended claims of ID tokens.
func (s *Server) IDTokenClaims() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	return stringList(s.idToken, "enabledExtendedClaims")
}

// AccountCenter returns the stored account center (a copy).
func (s *Server) AccountCenter() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	return copyObject(s.accountCenter)
}

// AccessRules returns the access control rules of an application.
func (s *Server) AccessRules(appID string) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	return copyObject(s.rules(appID))
}

// ListHooks is GET /api/hooks, paginated: the signing key comes with each.
func (s *Server) ListHooks(w http.ResponseWriter, r *http.Request, _ mgmt.ListHooksParams) {
	s.mu.Lock()
	s.initTenant()
	items := s.hooks.list()
	s.mu.Unlock()
	paginate(w, r, items)
}

// CreateHook is POST /api/hooks: Logto generates the signing key, and accepts a name twice.
func (s *Server) CreateHook(w http.ResponseWriter, r *http.Request) {
	body, ok := decode(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	o := object{"tenantId": "default", "name": "", "event": nil, "events": []any{}, "enabled": true, "signingKey": s.nextID("signing-key-value-"), "createdAt": now()}
	merge(o, body)
	if s.hooks.insert(s, w, o) {
		writeJSON(w, http.StatusCreated, o)
	}
}

// UpdateHook is PATCH /api/hooks/{id}: config is replaced whole, the signing key stays.
func (s *Server) UpdateHook(w http.ResponseWriter, r *http.Request, id mgmt.HookIdRoot) {
	body, ok := decode(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	if o, ok := s.hooks.patch(w, id, body); ok {
		writeJSON(w, http.StatusOK, o)
	}
}

// DeleteHook is DELETE /api/hooks/{id}.
func (s *Server) DeleteHook(w http.ResponseWriter, _ *http.Request, id mgmt.HookIdRoot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	if s.hooks.remove(w, id) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// GetJwtCustomizer is GET /api/configs/jwt-customizer/{tokenTypePath}: 404 while there is none.
func (s *Server) GetJwtCustomizer(w http.ResponseWriter, _ *http.Request, path mgmt.GetJwtCustomizerParamsTokenTypePath) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	if s.jwtScripts[string(path)] == nil {
		notFound(w)
		return
	}
	writeJSON(w, http.StatusOK, s.jwtScripts[string(path)])
}

// UpsertJwtCustomizer is PUT: the body replaces all, variables included.
func (s *Server) UpsertJwtCustomizer(w http.ResponseWriter, r *http.Request, path mgmt.UpsertJwtCustomizerParamsTokenTypePath) {
	body, ok := decode(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	status := http.StatusCreated
	if s.jwtScripts[string(path)] != nil {
		status = http.StatusOK
	}
	s.jwtScripts[string(path)] = body
	writeJSON(w, status, body)
}

// UpdateJwtCustomizer is PATCH: it needs the script, and keeps the keys the body does not carry.
func (s *Server) UpdateJwtCustomizer(w http.ResponseWriter, r *http.Request, path mgmt.UpdateJwtCustomizerParamsTokenTypePath) {
	body, ok := decode(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	o := s.jwtScripts[string(path)]
	if o == nil {
		notFound(w)
		return
	}
	if str(body, "script") == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "guard.invalid_input", "message": "script: Required"})
		return
	}
	merge(o, body)
	writeJSON(w, http.StatusOK, o)
}

// GetIdTokenConfig is GET /api/configs/id-token.
func (s *Server) GetIdTokenConfig(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	writeJSON(w, http.StatusOK, s.idToken)
}

// UpsertIdTokenConfig is PUT /api/configs/id-token.
func (s *Server) UpsertIdTokenConfig(w http.ResponseWriter, r *http.Request) {
	body, ok := decode(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	s.idToken = body
	writeJSON(w, http.StatusOK, body)
}

// GetAccountCenterSettings is GET /api/account-center.
func (s *Server) GetAccountCenterSettings(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	writeJSON(w, http.StatusOK, s.accountCenter)
}

// UpdateAccountCenterSettings is PATCH /api/account-center: fields is replaced whole.
func (s *Server) UpdateAccountCenterSettings(w http.ResponseWriter, r *http.Request) {
	body, ok := decode(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTenant()
	merge(s.accountCenter, body)
	writeJSON(w, http.StatusOK, s.accountCenter)
}

func (s *Server) rules(appID string) object {
	if o := s.accessRules[appID]; o != nil {
		return o
	}
	return object{"userIds": []any{}, "userRoleIds": []any{}, "organizationIds": []any{}, "organizationRoleRules": []any{}}
}

// noRule reports whether the access rules let nobody in: Logto refuses that while the control is on.
func noRule(rules object) bool {
	for _, k := range []string{"userIds", "userRoleIds", "organizationIds", "organizationRoleRules"} {
		if l, _ := rules[k].([]any); len(l) > 0 {
			return false
		}
	}
	return true
}

func refuseNoRule(w http.ResponseWriter) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"code": "request.invalid_input", "message": "Application access control must include at least one rule before it can be enabled."})
}

// GetApplicationAccessControl is GET /api/applications/{id}/access-control.
func (s *Server) GetApplicationAccessControl(w http.ResponseWriter, _ *http.Request, id mgmt.ApplicationId) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initApplications()
	s.initTenant()
	if s.apps[id] == nil {
		notFound(w)
		return
	}
	writeJSON(w, http.StatusOK, s.rules(id))
}

// ReplaceApplicationAccessControl is PUT /api/applications/{id}/access-control.
func (s *Server) ReplaceApplicationAccessControl(w http.ResponseWriter, r *http.Request, id mgmt.ApplicationId) {
	body, ok := decode(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initApplications()
	s.initTenant()
	app := s.apps[id]
	if app == nil {
		notFound(w)
		return
	}
	if app["appLevelAccessControlEnabled"] == true && noRule(body) {
		refuseNoRule(w)
		return
	}
	s.accessRules[id] = body
	writeJSON(w, http.StatusOK, body)
}
