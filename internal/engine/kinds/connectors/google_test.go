package connectors_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/connectors"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/engine/plan"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

const google = `  connectors:
    google:
      id: google
      connectorId: google-universal
      google: {clientId: {value: cid}, clientSecret: {valueFrom: {env: TEST_GOOGLE_SECRET}}}
`

func TestTheGoogleConnectorIsCreatedThenItsSecretFollowsTheDocument(t *testing.T) {
	t.Setenv("TEST_GOOGLE_SECRET", "first-value")
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, google), connectors.Kind{})
	if got := kindtest.JSON(fake.Connectors()["google"]["config"]); got != `{"clientId":"cid","clientSecret":"first-value"}` {
		t.Fatalf("config = %s", got)
	}
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, google), connectors.Kind{}))

	t.Setenv("TEST_GOOGLE_SECRET", "second-value")
	var out bytes.Buffer
	_ = plan.Render(&out, kindtest.Apply(t, c, kindtest.Spec(t, google), connectors.Kind{}))
	if !strings.Contains(out.String(), "config.clientSecret: (sensitive) -> (sensitive)") || strings.Contains(out.String(), "-value") {
		t.Fatalf("plan:\n%s", out.String())
	}
}

func TestAnUndeclaredScopeOrPromptOfTheGoogleConnectorSurvives(t *testing.T) {
	t.Setenv("TEST_GOOGLE_SECRET", "first-value")
	fake, c := kindtest.Fake(t)
	req, _ := mgmt.NewCreateConnectorRequestWithBody(c.Endpoint(), "application/json", strings.NewReader(
		`{"id":"google","connectorId":"google-universal","config":{"clientId":"old","clientSecret":"old","scope":"openid","prompts":["consent"]}}`))
	if err := c.Do(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	kindtest.Apply(t, c, kindtest.Spec(t, google), connectors.Kind{})
	if got := kindtest.JSON(fake.Connectors()["google"]["config"]); got != `{"clientId":"cid","clientSecret":"first-value","prompts":["consent"],"scope":"openid"}` {
		t.Fatalf("config = %s", got)
	}
}

// People sign in with a social connector: even with prune on, one the document does not declare stays.
func TestASocialConnectorIsNeverPruned(t *testing.T) {
	t.Setenv("TEST_GOOGLE_SECRET", "first-value")
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, google), connectors.Kind{})
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, "  prune: {connectors: true}\n"), connectors.Kind{}))
	if _, ok := fake.Connectors()["google"]; !ok {
		t.Fatal("the Google connector was pruned")
	}
}
