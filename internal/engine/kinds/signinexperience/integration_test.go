//go:build integration

package signinexperience_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

// On a real Logto: the connector then the declared keys are applied, and a replay plans nothing (what Logto stores
// compares equal to what was sent).
func TestOnARealLogto(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "pass-value")
	c := kindtest.Real(t)
	doc := strings.Replace(smtp, "id: example-smtp", "id: it-sie-"+kindtest.Unique(t), 1) + sie
	kindtest.Apply(t, c, kindtest.Spec(t, doc), kinds...)
	p, err := kindtest.Plan(c, kindtest.Spec(t, doc), kinds...)
	if err != nil {
		t.Fatal(err)
	}
	kindtest.Unchanged(t, p)
}

// On a real Logto: every setting is applied, a replay plans nothing, and the blocklist an application writes at run
// time survives a change of the document. The sign-in experience is shared by every test of the throwaway Logto: the
// settings that would get in their way are turned off again.
func TestOnARealLogtoEverySetting(t *testing.T) {
	setSecrets(t)
	c := kindtest.Real(t)
	field := "itname" + kindtest.Unique(t)
	doc := strings.NewReplacer("id: example-smtp", "id: it-sie-"+kindtest.Unique(t),
		"name: {name: name,", "name: {name: "+field+",", "signUpProfileFields: [name]", "signUpProfileFields: ["+field+"]").Replace(everything)
	t.Cleanup(func() {
		patch(t, c, `{"captchaPolicy":{"enabled":false},"signUpProfileFields":[],"socialSignInConnectorTargets":[],"signInMode":"SignInAndRegister"}`)
	})
	patch(t, c, `{"emailBlocklistPolicy":{"customBlocklist":["@corp.example.test"]}}`)
	kindtest.Apply(t, c, kindtest.Spec(t, doc), kinds...)
	p, err := kindtest.Plan(c, kindtest.Spec(t, doc), kinds...)
	if err != nil {
		t.Fatal(err)
	}
	kindtest.Unchanged(t, p)

	kindtest.Apply(t, c, kindtest.Spec(t, strings.Replace(doc, "min: 12", "min: 14", 1)), kinds...)
	req, err := mgmt.NewGetSignInExpRequest(c.Endpoint())
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := c.Do(context.Background(), req, &got); err != nil {
		t.Fatal(err)
	}
	if s := kindtest.JSON(got["emailBlocklistPolicy"]); !strings.Contains(s, "@corp.example.test") {
		t.Fatalf("the blocklist did not survive: %s", s)
	}
}
