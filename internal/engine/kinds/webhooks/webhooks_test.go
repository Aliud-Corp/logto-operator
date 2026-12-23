package webhooks_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/webhooks"
	"github.com/Aliud-Corp/logto-operator/internal/engine/plan"
	"github.com/Aliud-Corp/logto-operator/internal/logto/client"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

const doc = `  webhooks:
    app:
      name: Example hook
      url: https://app.example.test/hooks
      events: [PostSignIn, PostResetPassword]
      signingKey: {publish: true}
`

func apply(t *testing.T, c *client.Client, body string) (*engine.Env, *plan.Plan) {
	t.Helper()
	e, err := engine.New(webhooks.Kind{})
	if err != nil {
		t.Fatal(err)
	}
	env := kindtest.Env(c, kindtest.Spec(t, body))
	p, err := e.Apply(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	return env, p
}

func create(t *testing.T, c *client.Client, body string) {
	t.Helper()
	req, err := mgmt.NewCreateHookRequestWithBody(c.Endpoint(), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Do(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
}

func TestTheWebhookIsCreatedAndAReplayPublishesTheSameKey(t *testing.T) {
	fake, c := kindtest.Fake(t)
	env, p := apply(t, c, doc)
	key := env.Outputs.Secrets[webhooks.OutputSigningKey("app")]
	if key.IsZero() || key.Reveal() != fake.Webhooks()[0]["signingKey"] {
		t.Fatal("the signing key is not published")
	}
	var out bytes.Buffer
	_ = plan.Render(&out, p)
	if strings.Contains(out.String(), key.Reveal()) {
		t.Fatalf("the plan shows the signing key:\n%s", out.String())
	}
	writes := fake.Writes()
	again, p := apply(t, c, doc)
	kindtest.Unchanged(t, p)
	if fake.Writes() != writes || again.Outputs.Secrets[webhooks.OutputSigningKey("app")].Reveal() != key.Reveal() {
		t.Fatal("a replay wrote, or published another key")
	}
}

func TestAnAdoptedWebhookKeepsItsKeyAndItsHeaders(t *testing.T) {
	fake, c := kindtest.Fake(t)
	create(t, c, `{"name":"Example hook","events":["PostRegister"],"config":{"url":"https://old.example.test","headers":{"x-a":"b"}}}`)
	before := fake.Webhooks()[0]["signingKey"]
	apply(t, c, doc)
	h := fake.Webhooks()
	if len(h) != 1 || h[0]["signingKey"] != before {
		t.Fatalf("webhooks = %v", h)
	}
	if got := kindtest.JSON(h[0]["config"]); got != `{"headers":{"x-a":"b"},"url":"https://app.example.test/hooks"}` {
		t.Fatalf("config = %s", got)
	}
	if got := kindtest.JSON(h[0]["events"]); got != `["PostSignIn","PostResetPassword"]` {
		t.Fatalf("events = %s", got)
	}
}

func TestTheOrderOfTheEventsIsNoDrift(t *testing.T) {
	_, c := kindtest.Fake(t)
	apply(t, c, doc)
	_, p := apply(t, c, strings.Replace(doc, "[PostSignIn, PostResetPassword]", "[PostResetPassword, PostSignIn]", 1))
	kindtest.Unchanged(t, p)
}

func TestAnUndeclaredWebhookIsDeletedOnlyWithPrune(t *testing.T) {
	fake, c := kindtest.Fake(t)
	create(t, c, `{"name":"Other","events":["PostSignIn"],"config":{"url":"https://other.example.test"}}`)
	apply(t, c, doc)
	if len(fake.Webhooks()) != 2 {
		t.Fatalf("webhooks = %v", fake.Webhooks())
	}
	apply(t, c, doc+"  prune: {webhooks: true, keep: [Other]}\n")
	if len(fake.Webhooks()) != 2 {
		t.Fatal("a kept webhook was deleted")
	}
	apply(t, c, doc+"  prune: {webhooks: true}\n")
	if h := fake.Webhooks(); len(h) != 1 || h[0]["name"] != "Example hook" {
		t.Fatalf("webhooks = %v", h)
	}
}

func TestTwoWebhooksOfTheSameNameAreRefused(t *testing.T) {
	_, c := kindtest.Fake(t)
	for range 2 {
		create(t, c, `{"name":"Example hook","events":["PostSignIn"],"config":{"url":"https://a.example.test"}}`)
	}
	if _, err := kindtest.Plan(c, kindtest.Spec(t, doc), webhooks.Kind{}); err == nil || !strings.Contains(err.Error(), `2 Logto objects match "Example hook"`) {
		t.Fatalf("err = %v", err)
	}
}
