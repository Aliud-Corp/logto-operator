package captchaprovider_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/captchaprovider"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/engine/plan"
	"github.com/Aliud-Corp/logto-operator/internal/logto/client"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

const doc = `  captchaProvider:
    cap: {endpoint: https://cap.example.test, siteKey: {value: site}, secretKey: {valueFrom: {env: TEST_CAP_SECRET}}}
`

func put(t *testing.T, c *client.Client, body string) {
	t.Helper()
	req, err := mgmt.NewUpdateCaptchaProviderRequestWithBody(c.Endpoint(), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Do(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
}

func render(p *plan.Plan) string {
	var out bytes.Buffer
	_ = plan.Render(&out, p)
	return out.String()
}

func TestTheProviderIsCreatedAndAReplayWritesNothing(t *testing.T) {
	t.Setenv("TEST_CAP_SECRET", "first-value")
	fake, c := kindtest.Fake(t)
	p := kindtest.Apply(t, c, kindtest.Spec(t, doc), captchaprovider.Kind{})
	if strings.Contains(render(p), "first-value") {
		t.Fatalf("the plan shows the secret key:\n%s", render(p))
	}
	if got := kindtest.JSON(fake.CaptchaProvider()); got != `{"endpoint":"https://cap.example.test","secretKey":"first-value","siteKey":"site","type":"Cap"}` {
		t.Fatalf("config = %s", got)
	}
	writes := fake.Writes()
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, doc), captchaprovider.Kind{}))
	if fake.Writes() != writes {
		t.Fatalf("the replay wrote %d times", fake.Writes()-writes)
	}
}

func TestAChangedSecretKeyIsDriftShownMasked(t *testing.T) {
	t.Setenv("TEST_CAP_SECRET", "first-value")
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, doc), captchaprovider.Kind{})
	t.Setenv("TEST_CAP_SECRET", "second-value")
	out := render(kindtest.Apply(t, c, kindtest.Spec(t, doc), captchaprovider.Kind{}))
	if !strings.Contains(out, "config.secretKey: (sensitive) -> (sensitive)") || strings.Contains(out, "-value") {
		t.Fatalf("plan:\n%s", out)
	}
	if got := fake.CaptchaProvider()["secretKey"]; got != "second-value" {
		t.Fatalf("secretKey = %v", got)
	}
}

func TestAnotherTypeOfProviderIsReplacedWhole(t *testing.T) {
	t.Setenv("TEST_CAP_SECRET", "first-value")
	fake, c := kindtest.Fake(t)
	put(t, c, `{"config":{"type":"RecaptchaEnterprise","siteKey":"old","secretKey":"old","projectId":"p"}}`)
	kindtest.Apply(t, c, kindtest.Spec(t, doc), captchaprovider.Kind{})
	if _, left := fake.CaptchaProvider()["projectId"]; left || fake.CaptchaProvider()["type"] != "Cap" {
		t.Fatalf("config = %v", fake.CaptchaProvider())
	}
}

func TestAnAbsentBlockIsNotManaged(t *testing.T) {
	fake, c := kindtest.Fake(t)
	put(t, c, `{"config":{"type":"Turnstile","siteKey":"old","secretKey":"old"}}`)
	writes := fake.Writes()
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, ""), captchaprovider.Kind{}))
	if fake.Writes() != writes || fake.CaptchaProvider()["type"] != "Turnstile" {
		t.Fatalf("an undeclared provider was touched: %v", fake.CaptchaProvider())
	}
}
