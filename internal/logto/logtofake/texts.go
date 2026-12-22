package logtofake

import (
	"net/http"

	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

// E-mail templates by language and custom phrases, as measured on Logto 1.44.0 and 1.47.0.

func (s *Server) initTexts() {
	if s.phrases == nil {
		s.emailTemplates, s.phrases = newTable("tpl", ""), map[string]object{}
	}
}

// EmailTemplates returns the details of the stored templates by "language/type".
func (s *Server) EmailTemplates() map[string]map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTexts()
	out := map[string]map[string]any{}
	for _, t := range s.emailTemplates.list() {
		out[str(t, "languageTag")+"/"+str(t, "templateType")] = t["details"].(map[string]any)
	}
	return out
}

// Phrases returns the stored phrases of a language, nil when there are none.
func (s *Server) Phrases(tag string) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTexts()
	return s.phrases[tag]
}

// ListEmailTemplates is GET /api/email-templates (not paginated).
func (s *Server) ListEmailTemplates(w http.ResponseWriter, _ *http.Request, _ mgmt.ListEmailTemplatesParams) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTexts()
	writeJSON(w, http.StatusOK, s.emailTemplates.list())
}

// ReplaceEmailTemplates is PUT /api/email-templates: each template given replaces the one of its language and type;
// the others stay.
func (s *Server) ReplaceEmailTemplates(w http.ResponseWriter, r *http.Request) {
	body, ok := decode(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTexts()
	out := []object{}
	list, _ := body["templates"].([]any)
	for _, v := range list {
		t, _ := v.(map[string]any)
		var row object
		for _, o := range s.emailTemplates.rows {
			if str(o, "languageTag") == str(t, "languageTag") && str(o, "templateType") == str(t, "templateType") {
				row = o
			}
		}
		if row == nil {
			row = object{"tenantId": "default", "createdAt": now()}
			s.emailTemplates.insert(s, w, row)
		}
		merge(row, t)
		out = append(out, row)
	}
	writeJSON(w, http.StatusOK, out)
}

func phraseView(tag string, tree object) object {
	return object{"tenantId": "default", "id": "phrase-" + tag, "languageTag": tag, "translation": tree}
}

// GetCustomPhrase is GET /api/custom-phrases/{languageTag}: 404 while there is none.
func (s *Server) GetCustomPhrase(w http.ResponseWriter, _ *http.Request, languageTag mgmt.GetCustomPhraseParamsLanguageTag) {
	tag := string(languageTag)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTexts()
	if s.phrases[tag] == nil {
		notFound(w)
		return
	}
	writeJSON(w, http.StatusOK, phraseView(tag, s.phrases[tag]))
}

// ReplaceCustomPhrase is PUT /api/custom-phrases/{languageTag}: the body replaces every phrase of the language.
func (s *Server) ReplaceCustomPhrase(w http.ResponseWriter, r *http.Request, languageTag mgmt.ReplaceCustomPhraseParamsLanguageTag) {
	tag := string(languageTag)
	body, ok := decode(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initTexts()
	s.phrases[tag] = body
	writeJSON(w, http.StatusCreated, phraseView(tag, body))
}
