//go:build integration

package connectors_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/connectors"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/logto/client"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

// On a real Logto: created, a replay plans nothing (Logto's stored config compares equal), a changed password is
// drift and is applied with the whole config.
func TestOnARealLogto(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	c := kindtest.Real(t)
	doc := strings.Replace(declared, "id: example-smtp", "id: it-smtp-"+kindtest.Unique(t), 1)
	kindtest.Apply(t, c, kindtest.Spec(t, doc), connectors.Kind{})
	p, err := kindtest.Plan(c, kindtest.Spec(t, doc), connectors.Kind{})
	if err != nil {
		t.Fatal(err)
	}
	kindtest.Unchanged(t, p)

	t.Setenv("TEST_SMTP_PASS", "second-password")
	p, err = kindtest.Plan(c, kindtest.Spec(t, doc), connectors.Kind{})
	if err != nil || !p.Changed() {
		t.Fatalf("a changed password must be drift: changed=%v err=%v", p != nil && p.Changed(), err)
	}
	kindtest.Apply(t, c, kindtest.Spec(t, doc), connectors.Kind{})
	p, err = kindtest.Plan(c, kindtest.Spec(t, doc), connectors.Kind{})
	if err != nil {
		t.Fatal(err)
	}
	kindtest.Unchanged(t, p)
}

// On a real Logto: ignoreTLS turned off and replyTo removed reach Logto (the config is sent whole, over Logto's own),
// and a replay plans nothing.
func TestOnARealLogtoAFieldTurnedOffOrRemovedReachesLogto(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	c := kindtest.Real(t)
	id := "it-smtp-" + kindtest.Unique(t)
	off := strings.Replace(declared, "id: example-smtp", "id: "+id, 1)
	on := strings.Replace(off, "        port: 587\n", "        port: 587\n        ignoreTLS: true\n        replyTo: support@example.test\n", 1)
	kindtest.Apply(t, c, kindtest.Spec(t, on), connectors.Kind{})
	if cfg := realConfig(t, c, id); cfg["ignoreTLS"] != true || cfg["replyTo"] != "support@example.test" {
		t.Fatalf("Logto holds %v", cfg)
	}
	kindtest.Apply(t, c, kindtest.Spec(t, off), connectors.Kind{})
	cfg := realConfig(t, c, id)
	if _, has := cfg["replyTo"]; cfg["ignoreTLS"] != false || has {
		t.Fatalf("Logto kept what the document no longer declares: ignoreTLS=%v replyTo present=%v", cfg["ignoreTLS"], has)
	}
	p, err := kindtest.Plan(c, kindtest.Spec(t, off), connectors.Kind{})
	if err != nil {
		t.Fatal(err)
	}
	kindtest.Unchanged(t, p)
}

// On a real Logto: requireTLS and tls (a private CA, a server name) are accepted and stored as sent, a replay plans
// nothing, and removing them from the document removes them from Logto.
func TestOnARealLogtoTLSOptionsAreAppliedAndRemoved(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	t.Setenv("TEST_SMTP_CA", testCA)
	c := kindtest.Real(t)
	id := "it-smtp-" + kindtest.Unique(t)
	off := strings.Replace(declared, "id: example-smtp", "id: "+id, 1)
	on := strings.Replace(off, "        port: 587\n", withTLS, 1)
	kindtest.Apply(t, c, kindtest.Spec(t, on), connectors.Kind{})
	cfg := realConfig(t, c, id)
	if tls, _ := cfg["tls"].(map[string]any); cfg["requireTLS"] != true || tls["ca"] != testCA || tls["servername"] != "relay.example.test" {
		t.Fatalf("Logto holds %v", cfg)
	}
	p, err := kindtest.Plan(c, kindtest.Spec(t, on), connectors.Kind{})
	if err != nil {
		t.Fatal(err)
	}
	kindtest.Unchanged(t, p)
	kindtest.Apply(t, c, kindtest.Spec(t, off), connectors.Kind{})
	cfg = realConfig(t, c, id)
	if _, has := cfg["tls"]; cfg["requireTLS"] != false || has {
		t.Fatalf("Logto kept what the document no longer declares: requireTLS=%v tls present=%v", cfg["requireTLS"], has)
	}
}

func realConfig(t *testing.T, c *client.Client, id string) map[string]any {
	t.Helper()
	req, err := mgmt.NewGetConnectorRequest(c.Endpoint(), id)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Config map[string]any `json:"config"`
	}
	if err := c.Do(context.Background(), req, &out); err != nil {
		t.Fatal(err)
	}
	return out.Config
}

// On a real Logto: the Google connector is stored as sent, and a changed client secret is drift that reaches Logto.
// Its target is unique in a tenant, so the test shares its id with the sign-in experience's.
func TestOnARealLogtoTheGoogleConnector(t *testing.T) {
	c := kindtest.Real(t)
	for _, secret := range []string{"first-" + kindtest.Unique(t), "second-" + kindtest.Unique(t)} {
		t.Setenv("TEST_GOOGLE_SECRET", secret)
		kindtest.Apply(t, c, kindtest.Spec(t, google), connectors.Kind{})
		if got := realConfig(t, c, "google")["clientSecret"]; got != secret {
			t.Fatal("Logto did not store the declared client secret")
		}
		p, err := kindtest.Plan(c, kindtest.Spec(t, google), connectors.Kind{})
		if err != nil {
			t.Fatal(err)
		}
		kindtest.Unchanged(t, p)
	}
}

// On a real Logto: an HTTP e-mail connector takes the place of the SMTP one in one write, prune on, and back; its
// authorization comes back in clear, so a changed one is drift, and one taken out of the document leaves Logto.
func TestOnARealLogtoTheHTTPConnectorReplacesTheSMTPOne(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	t.Setenv("TEST_MAIL_AUTHORIZATION", "Bearer first-token")
	c := kindtest.Real(t)
	u := kindtest.Unique(t)
	smtp := strings.Replace(declared, "id: example-smtp", "id: it-smtp-"+u, 1)
	http := strings.Replace(httpEmail, "id: example-http", "id: it-http-"+u, 1)
	const prune = "  prune: {connectors: true}\n"
	settle := func(doc string) {
		t.Helper()
		kindtest.Apply(t, c, kindtest.Spec(t, prune+doc), connectors.Kind{})
		p, err := kindtest.Plan(c, kindtest.Spec(t, prune+doc), connectors.Kind{})
		if err != nil {
			t.Fatal(err)
		}
		kindtest.Unchanged(t, p)
	}
	settle(smtp)
	settle(http)
	t.Setenv("TEST_MAIL_AUTHORIZATION", "Bearer second-token")
	settle(http)
	if got := realConfig(t, c, "it-http-"+u)["authorization"]; got != "Bearer second-token" {
		t.Fatal("Logto did not store the declared authorization")
	}
	settle(strings.Replace(http, ", authorization: {valueFrom: {env: TEST_MAIL_AUTHORIZATION}}", "", 1))
	if _, has := realConfig(t, c, "it-http-"+u)["authorization"]; has {
		t.Fatal("Logto kept the authorization the document no longer declares")
	}
	settle(smtp)
}
