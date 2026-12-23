package accountcenter_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/accountcenter"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

const doc = `  accountCenter:
    enabled: true
    fields: {name: Edit, email: ReadOnly}
    webauthnRelatedOrigins: ["https://app.example.test"]
`

func TestTheDeclaredKeysAreAppliedAndTheOthersSurvive(t *testing.T) {
	fake, c := kindtest.Fake(t)
	req, _ := mgmt.NewUpdateAccountCenterSettingsRequestWithBody(c.Endpoint(), "application/json", strings.NewReader(`{"fields":{"phone":"Edit","name":"Off"},"customCss":".x{}"}`))
	if err := c.Do(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	kindtest.Apply(t, c, kindtest.Spec(t, doc), accountcenter.Kind{})
	got := fake.AccountCenter()
	if s := kindtest.JSON(got["fields"]); s != `{"email":"ReadOnly","name":"Edit","phone":"Edit"}` {
		t.Fatalf("fields = %s", s)
	}
	if got["enabled"] != true || got["customCss"] != ".x{}" || kindtest.JSON(got["webauthnRelatedOrigins"]) != `["https://app.example.test"]` {
		t.Fatalf("account center = %v", got)
	}
	writes := fake.Writes()
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, doc), accountcenter.Kind{}))
	if fake.Writes() != writes {
		t.Fatalf("the replay wrote %d times", fake.Writes()-writes)
	}
}
