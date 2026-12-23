package connectors_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/connectors"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/engine/plan"
)

const httpEmail = `  connectors:
    mail:
      id: example-http
      connectorId: http-email
      http: {endpoint: "http://mailer.example.test/emails", authorization: {valueFrom: {env: TEST_MAIL_AUTHORIZATION}}}
`

func TestTheHTTPConnectorIsCreatedThenItsAuthorizationFollowsTheDocument(t *testing.T) {
	t.Setenv("TEST_MAIL_AUTHORIZATION", "Bearer first-token")
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, httpEmail), connectors.Kind{})
	if got := kindtest.JSON(fake.Connectors()["example-http"]["config"]); got != `{"authorization":"Bearer first-token","endpoint":"http://mailer.example.test/emails"}` {
		t.Fatalf("config = %s", got)
	}
	writes := fake.Writes()
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, httpEmail), connectors.Kind{}))
	if fake.Writes() != writes {
		t.Fatalf("the replay wrote %d times", fake.Writes()-writes)
	}

	t.Setenv("TEST_MAIL_AUTHORIZATION", "Bearer second-token")
	var out bytes.Buffer
	_ = plan.Render(&out, kindtest.Apply(t, c, kindtest.Spec(t, httpEmail), connectors.Kind{}))
	if !strings.Contains(out.String(), "config.authorization: (sensitive) -> (sensitive)") || strings.Contains(out.String(), "-token") {
		t.Fatalf("plan:\n%s", out.String())
	}
	if got := fake.Connectors()["example-http"]["config"].(map[string]any)["authorization"]; got != "Bearer second-token" {
		t.Fatalf("authorization = %v", got)
	}
}

func TestAnAuthorizationTakenOutOfTheDocumentIsRemovedFromLogto(t *testing.T) {
	t.Setenv("TEST_MAIL_AUTHORIZATION", "Bearer first-token")
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, httpEmail), connectors.Kind{})
	without := kindtest.Spec(t, strings.Replace(httpEmail, ", authorization: {valueFrom: {env: TEST_MAIL_AUTHORIZATION}}", "", 1))
	kindtest.Apply(t, c, without, connectors.Kind{})
	if got := kindtest.JSON(fake.Connectors()["example-http"]["config"]); got != `{"endpoint":"http://mailer.example.test/emails"}` {
		t.Fatalf("config = %s", got)
	}
	kindtest.Unchanged(t, kindtest.Apply(t, c, without, connectors.Kind{}))
}

// Logto deletes the e-mail connector it holds when it creates another: the plan says so, and prune does not delete it a
// second time (Logto would answer 404). The way back is the same.
func TestAnEmailConnectorReplacesTheOneOfAnotherFactory(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	t.Setenv("TEST_MAIL_AUTHORIZATION", "Bearer first-token")
	fake, c := kindtest.Fake(t)
	const prune = "  prune: {connectors: true}\n"
	kindtest.Apply(t, c, kindtest.Spec(t, prune+declared), connectors.Kind{})
	for _, step := range []struct{ doc, id, replaces string }{
		{httpEmail, "example-http", "replaces: simple-mail-transfer-protocol example-smtp\n"},
		{declared, "example-smtp", "replaces: http-email example-http\n"},
	} {
		p := kindtest.Apply(t, c, kindtest.Spec(t, prune+step.doc), connectors.Kind{})
		var out bytes.Buffer
		_ = plan.Render(&out, p)
		if !strings.Contains(out.String(), step.replaces) || p.Count(plan.Delete) != 0 {
			t.Errorf("plan lacks %q, or deletes:\n%s", step.replaces, out.String())
		}
		if have := fake.Connectors(); len(have) != 1 || have[step.id] == nil {
			t.Fatalf("connectors = %v, want %s alone", have, step.id)
		}
		kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, prune+step.doc), connectors.Kind{}))
	}
}
