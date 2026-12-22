package logtofake

import (
	"net/http"

	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

func (s *Server) initSignInExp() {
	if s.signInExp != nil {
		return
	}
	// Logto's defaults, for the keys the engine manages.
	s.signInExp = object{
		"tenantId": "default", "id": "default",
		"color":                     object{"primaryColor": "#6139F6", "isDarkModeEnabled": false, "darkPrimaryColor": "#8C6CFF"},
		"languageInfo":              object{"autoDetect": true, "fallbackLanguage": "en"},
		"branding":                  object{"logoUrl": "https://logto.io/logo.svg", "darkLogoUrl": "https://logto.io/logo-dark.svg"},
		"customCss":                 nil,
		"signUp":                    object{"identifiers": []any{"username"}, "password": true, "verify": false},
		"signIn":                    object{"methods": []any{object{"identifier": "username", "password": true, "verificationCode": false, "isPasswordPrimary": true}}},
		"unknownSessionRedirectUrl": nil,
		"signInMode":                "SignInAndRegister",
		"termsOfUseUrl":             nil, "privacyPolicyUrl": nil, "agreeToTermsPolicy": "Automatic",
		"socialSignIn": object{}, "socialSignInConnectorTargets": []any{}, "singleSignOnEnabled": false,
		"passwordPolicy": object{}, "mfa": object{"factors": []any{}, "policy": "PromptAtSignInAndSignUp"},
		"trustedDevice": object{}, "passkeySignIn": object{}, "captchaPolicy": object{},
		"forgotPasswordMethods": []any{}, "signUpProfileFields": []any{},
	}
}

// SignInExperience returns the stored sign-in experience (a copy).
func (s *Server) SignInExperience() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initSignInExp()
	return copyObject(s.signInExp)
}

// GetSignInExp is GET /api/sign-in-exp.
func (s *Server) GetSignInExp(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initSignInExp()
	writeJSON(w, http.StatusOK, s.signInExp)
}

// UpdateSignInExp is PATCH /api/sign-in-exp: top-level keys replace the stored ones. An e-mail sign-up identifier
// with verification, or the e-mail way to reset a password, is refused while no e-mail connector exists. A social
// target or a profile field Logto does not know is dropped without an error (measured on 1.47.0).
func (s *Server) UpdateSignInExp(w http.ResponseWriter, r *http.Request, _ mgmt.UpdateSignInExpParams) {
	body, ok := decode(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initSignInExp()
	s.initConnectors()
	if su, ok := body["signUp"].(map[string]any); ok && su["verify"] == true {
		for _, id := range stringList(su, "identifiers") {
			if id == "email" && !s.hasEmailConnector() {
				writeJSON(w, http.StatusBadRequest, map[string]string{"code": "sign_in_experiences.enabled_connector_not_found", "message": "Enabled email connector not found."})
				return
			}
		}
	}
	for _, m := range stringList(body, "forgotPasswordMethods") {
		if m == "EmailVerificationCode" && !s.hasEmailConnector() {
			writeJSON(w, http.StatusBadRequest, map[string]string{"code": "sign_in_experiences.forgot_password_method_requires_connector", "message": "Forgot password method requires a corresponding email connector to be configured."})
			return
		}
	}
	if list, ok := body["socialSignInConnectorTargets"].([]any); ok {
		body["socialSignInConnectorTargets"] = known(list, func(v any) bool {
			for _, c := range s.connectors {
				if str(c, "connectorId") == GoogleFactory && v == "google" {
					return true
				}
			}
			return false
		})
	}
	if list, ok := body["signUpProfileFields"].([]any); ok {
		body["signUpProfileFields"] = known(list, func(v any) bool {
			f, _ := v.(map[string]any)
			_, ok := s.profileFields[str(f, "name")]
			return ok
		})
	}
	merge(s.signInExp, body)
	writeJSON(w, http.StatusOK, s.signInExp)
}

func known(list []any, keep func(any) bool) []any {
	out := []any{}
	for _, v := range list {
		if keep(v) {
			out = append(out, v)
		}
	}
	return out
}

func (s *Server) hasEmailConnector() bool {
	for _, c := range s.connectors {
		if str(c, "connectorId") == SMTPFactory {
			return true
		}
	}
	return false
}
