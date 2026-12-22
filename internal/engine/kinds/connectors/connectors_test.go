package connectors_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/connectors"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/engine/plan"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

const declared = `  connectors:
    smtp:
      id: example-smtp
      connectorId: simple-mail-transfer-protocol
      smtp:
        host: smtp.example.test
        port: 587
        auth: {user: {value: mailer}, pass: {valueFrom: {env: TEST_SMTP_PASS}}}
        fromEmail: no-reply@example.test
        templates:
          items:
            - {usageType: Register, contentType: text/plain, subject: "Register {{code}}", content: {value: "c {{code}}"}}
            - {usageType: SignIn, contentType: text/plain, subject: "Sign in {{code}}", content: {value: "c {{code}}"}}
            - {usageType: ForgotPassword, contentType: text/plain, subject: "Reset {{code}}", content: {value: "c {{code}}"}}
            - {usageType: Generic, contentType: text/plain, subject: "Code {{code}}", content: {value: "c {{code}}"}}
`

func TestTheConnectorIsCreatedAndAReplayWritesNothing(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	fake, c := kindtest.Fake(t)
	spec := kindtest.Spec(t, declared)
	kindtest.Apply(t, c, spec, connectors.Kind{})
	conn, ok := fake.Connectors()["example-smtp"]
	if !ok {
		t.Fatalf("connectors = %v", fake.Connectors())
	}
	cfg := conn["config"].(map[string]any)
	if cfg["host"] != "smtp.example.test" || len(cfg["templates"].([]any)) != 4 {
		t.Fatalf("config = %v", cfg)
	}
	writes := fake.Writes()
	kindtest.Unchanged(t, kindtest.Apply(t, c, spec, connectors.Kind{}))
	if fake.Writes() != writes {
		t.Fatalf("the replay wrote %d times", fake.Writes()-writes)
	}
}

func TestAChangedPasswordIsDriftShownMasked(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, declared), connectors.Kind{})
	t.Setenv("TEST_SMTP_PASS", "second-password")
	p := kindtest.Apply(t, c, kindtest.Spec(t, declared), connectors.Kind{})
	var out bytes.Buffer
	_ = plan.Render(&out, p)
	if !strings.Contains(out.String(), "config.auth.pass: (sensitive) -> (sensitive)") || strings.Contains(out.String(), "password") {
		t.Fatalf("plan:\n%s", out.String())
	}
	cfg := fake.Connectors()["example-smtp"]["config"].(map[string]any)
	if cfg["auth"].(map[string]any)["pass"] != "second-password" || cfg["host"] != "smtp.example.test" {
		t.Fatalf("the whole config was not sent: %v", cfg)
	}
}

// Templates are compared one by one, by usage type: a changed subject shows that subject, not every template.
func TestATemplateChangeShowsOnlyThatTemplate(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, declared), connectors.Kind{})
	changed := strings.Replace(declared, `subject: "Code {{code}}"`, `subject: "Your code {{code}}"`, 1)
	changed = strings.Replace(changed, `            - {usageType: SignIn,`,
		`            - {usageType: OrganizationInvitation, contentType: text/plain, subject: "Join", content: {value: "j {{code}}"}}
            - {usageType: SignIn,`, 1)
	p := kindtest.Apply(t, c, kindtest.Spec(t, changed), connectors.Kind{})
	var out bytes.Buffer
	_ = plan.Render(&out, p)
	for _, want := range []string{
		"config.templates[Generic].subject: Code {{code}} -> Your code {{code}}\n",
		`config.templates[OrganizationInvitation]: (none) -> {"content":"j {{code}}","contentType":"text/plain","subject":"Join","usageType":"OrganizationInvitation"}` + "\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("plan lacks %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "Register") {
		t.Errorf("an unchanged template is shown:\n%s", out.String())
	}
	if n := len(fake.Connectors()["example-smtp"]["config"].(map[string]any)["templates"].([]any)); n != 5 {
		t.Fatalf("%d templates in Logto, want 5", n)
	}
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, changed), connectors.Kind{}))
	p = kindtest.Apply(t, c, kindtest.Spec(t, declared), connectors.Kind{})
	out.Reset()
	_ = plan.Render(&out, p)
	if !strings.Contains(out.String(), `config.templates[OrganizationInvitation]: {"content":"j {{code}}"`) || !strings.Contains(out.String(), `"OrganizationInvitation"} -> (none)`) {
		t.Errorf("a removed template is not shown:\n%s", out.String())
	}
}

func TestAnUndeclaredIDIsAdoptedWhenItIsTheOnlyOneOfItsFactory(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, declared), connectors.Kind{})
	withoutID := strings.Replace(declared, "      id: example-smtp\n", "", 1)
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, withoutID), connectors.Kind{}))
	if n := len(fake.Connectors()); n != 1 {
		t.Fatalf("%d connectors, want 1 (adopted)", n)
	}
}

func TestAMissingPasswordStopsThePlan(t *testing.T) {
	_, c := kindtest.Fake(t)
	_, err := kindtest.Plan(c, kindtest.Spec(t, declared), connectors.Kind{})
	if err == nil || !strings.Contains(err.Error(), "spec.connectors.smtp.smtp.auth.pass.valueFrom: environment variable TEST_SMTP_PASS is unset or empty") {
		t.Fatalf("err = %v", err)
	}
}

func TestPruneRemovesOnlyUndeclaredSMTPConnectorsNotKept(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, declared), connectors.Kind{})
	smtp := fake.Connectors()["example-smtp"]["config"]
	for id, factory := range map[string]string{"stray-smtp": connectors.SMTPFactory, "kept-smtp": connectors.SMTPFactory, "social": "github-universal"} {
		body, _ := json.Marshal(map[string]any{"id": id, "connectorId": factory, "config": smtp})
		req, _ := mgmt.NewCreateConnectorRequestWithBody(c.Endpoint(), "application/json", bytes.NewReader(body))
		if err := c.Do(context.Background(), req, nil); err != nil {
			t.Fatal(err)
		}
	}
	kindtest.Apply(t, c, kindtest.Spec(t, declared), connectors.Kind{})
	if n := len(fake.Connectors()); n != 4 {
		t.Fatalf("%d connectors without prune, want 4", n)
	}
	kindtest.Apply(t, c, kindtest.Spec(t, "  prune: {connectors: true, keep: [kept-smtp]}\n"+declared), connectors.Kind{})
	have := fake.Connectors()
	for id, want := range map[string]bool{"example-smtp": true, "kept-smtp": true, "social": true, "stray-smtp": false} {
		if _, ok := have[id]; ok != want {
			t.Errorf("connector %s present = %v, want %v", id, ok, want)
		}
	}
}

// A connector's config is sent whole (Logto refuses a partial one): a config key the kind does not manage survives.
func TestAConfigKeyTheKindDoesNotManageSurvivesAnUpdate(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, declared), connectors.Kind{})
	cfg := fake.Connectors()["example-smtp"]["config"].(map[string]any)
	cfg["customHeaders"] = map[string]any{"X-Example": "1"}
	body, _ := json.Marshal(map[string]any{"config": cfg})
	req, _ := mgmt.NewUpdateConnectorRequestWithBody(c.Endpoint(), "example-smtp", "application/json", bytes.NewReader(body))
	if err := c.Do(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_SMTP_PASS", "second-password")
	kindtest.Apply(t, c, kindtest.Spec(t, declared), connectors.Kind{})
	got := fake.Connectors()["example-smtp"]["config"].(map[string]any)
	if got["auth"].(map[string]any)["pass"] != "second-password" || kindtest.JSON(got["customHeaders"]) != `{"X-Example":"1"}` {
		t.Fatalf("config = %v", got)
	}
}

// A field turned off or removed in the document reaches Logto: the config is sent over Logto's own (Overlay), so a
// false or an absent value must be sent, not left out.
func TestAFieldTurnedOffOrRemovedReachesLogto(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	fake, c := kindtest.Fake(t)
	on := strings.Replace(declared, "        port: 587\n", "        port: 587\n        ignoreTLS: true\n        replyTo: support@example.test\n", 1)
	kindtest.Apply(t, c, kindtest.Spec(t, on), connectors.Kind{})
	if cfg := fake.Connectors()["example-smtp"]["config"].(map[string]any); cfg["ignoreTLS"] != true || cfg["replyTo"] != "support@example.test" {
		t.Fatalf("config = %v", cfg)
	}
	p := kindtest.Apply(t, c, kindtest.Spec(t, declared), connectors.Kind{})
	if p.Count(plan.Update) != 1 {
		t.Fatalf("no drift planned for ignoreTLS and replyTo: %d updates", p.Count(plan.Update))
	}
	cfg := fake.Connectors()["example-smtp"]["config"].(map[string]any)
	if _, has := cfg["replyTo"]; cfg["ignoreTLS"] != false || has {
		t.Fatalf("config = %v", cfg)
	}
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, declared), connectors.Kind{}))
}

// Logto may hold a text/plain and a text/html template for one usage type: they are told apart by content type, and
// a template's HTML is shown as written, not escaped.
func TestTemplatesOfOneUsageTypeAreToldApartByContentType(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	_, c := kindtest.Fake(t)
	both := strings.Replace(declared, `            - {usageType: SignIn,`,
		`            - {usageType: SignIn, contentType: text/html, subject: "Sign in", content: {value: "<p>{{code}}</p>"}}
            - {usageType: SignIn,`, 1)
	kindtest.Apply(t, c, kindtest.Spec(t, both), connectors.Kind{})
	htmlOnly := strings.Replace(both, `            - {usageType: SignIn, contentType: text/plain, subject: "Sign in {{code}}", content: {value: "c {{code}}"}}
`, "", 1)
	htmlOnly = strings.Replace(htmlOnly, `subject: "Sign in", content`, `subject: "Your sign-in code", content`, 1)
	p := kindtest.Apply(t, c, kindtest.Spec(t, htmlOnly), connectors.Kind{})
	var out bytes.Buffer
	_ = plan.Render(&out, p)
	for _, want := range []string{
		"config.templates[SignIn text/html].subject: Sign in -> Your sign-in code\n",
		`config.templates[SignIn text/plain]: {"content":"c {{code}}","contentType":"text/plain","subject":"Sign in {{code}}","usageType":"SignIn"} -> (none)` + "\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("plan lacks %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "Generic") {
		t.Errorf("an unchanged template is shown:\n%s", out.String())
	}
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, htmlOnly), connectors.Kind{}))
	p = kindtest.Apply(t, c, kindtest.Spec(t, both), connectors.Kind{})
	out.Reset()
	_ = plan.Render(&out, p)
	if want := `config.templates[SignIn text/plain]: (none) -> {"content":"c {{code}}"`; !strings.Contains(out.String(), want) {
		t.Errorf("plan lacks %q:\n%s", want, out.String())
	}
	if strings.Contains(out.String(), `\u003c`) {
		t.Errorf("HTML is escaped:\n%s", out.String())
	}
}

const (
	testCA      = "-----BEGIN CERTIFICATE-----\nMIIBexample\n-----END CERTIFICATE-----"
	otherTestCA = "-----BEGIN CERTIFICATE-----\nMIIBrotated\n-----END CERTIFICATE-----"
	// withTLS turns STARTTLS into a requirement and verifies the relay against a private CA read from the
	// environment, under the name its certificate carries.
	withTLS = "        port: 587\n        requireTLS: true\n        tls: {ca: {valueFrom: {env: TEST_SMTP_CA}}, servername: relay.example.test}\n"
)

// requireTLS and tls reach Logto, the CA read from its source; a replay writes nothing.
func TestTLSOptionsAreCreatedFromTheirSource(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	t.Setenv("TEST_SMTP_CA", testCA)
	fake, c := kindtest.Fake(t)
	spec := kindtest.Spec(t, strings.Replace(declared, "        port: 587\n", withTLS, 1))
	kindtest.Apply(t, c, spec, connectors.Kind{})
	cfg := fake.Connectors()["example-smtp"]["config"].(map[string]any)
	if cfg["requireTLS"] != true || kindtest.JSON(cfg["tls"]) != kindtest.JSON(map[string]any{"ca": testCA, "servername": "relay.example.test"}) {
		t.Fatalf("config = %v", cfg)
	}
	writes := fake.Writes()
	kindtest.Unchanged(t, kindtest.Apply(t, c, spec, connectors.Kind{}))
	if fake.Writes() != writes {
		t.Fatalf("the replay wrote %d times", fake.Writes()-writes)
	}
}

// A rotated CA is drift on config.tls, applied; an option set on tls behind the operator's back (verification turned
// off) does not survive: tls is the declared one whole.
func TestAChangedCAIsDriftAndTLSIsReplacedWhole(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	t.Setenv("TEST_SMTP_CA", testCA)
	fake, c := kindtest.Fake(t)
	spec := strings.Replace(declared, "        port: 587\n", withTLS, 1)
	kindtest.Apply(t, c, kindtest.Spec(t, spec), connectors.Kind{})
	cfg := fake.Connectors()["example-smtp"]["config"].(map[string]any)
	cfg["tls"].(map[string]any)["rejectUnauthorized"] = false
	body, _ := json.Marshal(map[string]any{"config": cfg})
	req, _ := mgmt.NewUpdateConnectorRequestWithBody(c.Endpoint(), "example-smtp", "application/json", bytes.NewReader(body))
	if err := c.Do(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_SMTP_CA", otherTestCA)
	p := kindtest.Apply(t, c, kindtest.Spec(t, spec), connectors.Kind{})
	var out bytes.Buffer
	_ = plan.Render(&out, p)
	if p.Count(plan.Update) != 1 || !strings.Contains(out.String(), "config.tls: ") || !strings.Contains(out.String(), "MIIBrotated") {
		t.Fatalf("plan:\n%s", out.String())
	}
	got := fake.Connectors()["example-smtp"]["config"].(map[string]any)
	if kindtest.JSON(got["tls"]) != kindtest.JSON(map[string]any{"ca": otherTestCA, "servername": "relay.example.test"}) {
		t.Fatalf("tls = %v", got["tls"])
	}
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, spec), connectors.Kind{}))
}

// requireTLS turned off and tls removed reach Logto: requireTLS is sent false, tls is removed from Logto's config.
func TestTLSOptionsRemovedReachLogto(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	t.Setenv("TEST_SMTP_CA", testCA)
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, strings.Replace(declared, "        port: 587\n", withTLS, 1)), connectors.Kind{})
	p := kindtest.Apply(t, c, kindtest.Spec(t, declared), connectors.Kind{})
	var out bytes.Buffer
	_ = plan.Render(&out, p)
	for _, want := range []string{"config.requireTLS: true -> false\n", "config.tls: {"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("plan lacks %q:\n%s", want, out.String())
		}
	}
	cfg := fake.Connectors()["example-smtp"]["config"].(map[string]any)
	if _, has := cfg["tls"]; cfg["requireTLS"] != false || has {
		t.Fatalf("config = %v", cfg)
	}
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, declared), connectors.Kind{}))
}

// A CA whose source cannot be read stops the plan; logtoctl never reads a ConfigMap.
func TestACANotReadableStopsThePlan(t *testing.T) {
	t.Setenv("TEST_SMTP_PASS", "first-password")
	_, c := kindtest.Fake(t)
	for src, want := range map[string]string{
		"{env: TEST_SMTP_CA}":                              "spec.connectors.smtp.smtp.tls.ca.valueFrom: environment variable TEST_SMTP_CA is unset or empty",
		"{configMapKeyRef: {name: relay-ca, key: ca.crt}}": "spec.connectors.smtp.smtp.tls.ca.valueFrom: configMapKeyRef is read by the operator only",
	} {
		doc := strings.Replace(declared, "        port: 587\n", "        port: 587\n        tls: {ca: {valueFrom: "+src+"}}\n", 1)
		if _, err := kindtest.Plan(c, kindtest.Spec(t, doc), connectors.Kind{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v", src, err)
		}
	}
}
