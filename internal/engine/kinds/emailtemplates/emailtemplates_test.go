package emailtemplates_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/emailtemplates"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

const doc = `  emailTemplates:
    items:
      - {languageTag: fr, templateType: SignIn, subject: "Code {{code}}", contentType: text/plain, content: {value: "Le code : {{code}}"}}
      - {languageTag: en, templateType: SignIn, subject: "Code {{code}}", contentType: text/plain, content: {value: "The code: {{code}}"}}
`

func TestTheTemplatesAreWrittenAndTheOthersSurvive(t *testing.T) {
	fake, c := kindtest.Fake(t)
	req, _ := mgmt.NewReplaceEmailTemplatesRequestWithBody(c.Endpoint(), "application/json", strings.NewReader(`{"templates":[
		{"languageTag":"de","templateType":"SignIn","details":{"subject":"s","content":"kept"}},
		{"languageTag":"fr","templateType":"SignIn","details":{"subject":"old","content":"old","sendFrom":"Example"}}]}`))
	if err := c.Do(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	kindtest.Apply(t, c, kindtest.Spec(t, doc), emailtemplates.Kind{})
	got := fake.EmailTemplates()
	if len(got) != 3 || got["de/SignIn"]["content"] != "kept" || got["en/SignIn"]["content"] != "The code: {{code}}" {
		t.Fatalf("templates = %v", got)
	}
	if fr := got["fr/SignIn"]; fr["content"] != "Le code : {{code}}" || fr["sendFrom"] != "Example" {
		t.Fatalf("fr = %v", fr)
	}
	writes := fake.Writes()
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, doc), emailtemplates.Kind{}))
	if fake.Writes() != writes {
		t.Fatalf("the replay wrote %d times", fake.Writes()-writes)
	}
}
