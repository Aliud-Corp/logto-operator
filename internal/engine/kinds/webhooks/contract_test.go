package webhooks

import (
	"testing"

	"github.com/Aliud-Corp/logto-operator/api/v1alpha1"
	"github.com/Aliud-Corp/logto-operator/internal/logto/contract"
)

func requireValid(t *testing.T, what string, p contract.Problems, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	for v, problems := range p {
		t.Errorf("%s is invalid for Logto %s: %v", what, v, problems)
	}
}

func TestTheWireBodiesAreValidForTheWholeWindow(t *testing.T) {
	b := body(v1alpha1.Webhook{Name: "h", URL: "https://x.test/h", Events: []v1alpha1.WebhookEvent{"PostSignIn"}}, map[string]any{"headers": map[string]any{"a": "b"}})
	for _, op := range []string{"CreateHook", "UpdateHook"} {
		p, err := contract.Request(op, b)
		requireValid(t, op, p, err)
	}
	p, err := contract.ResponseFields("ListHooks", 200, []wireHook{{ID: "i", Name: "n", Events: []string{"PostSignIn"}, Config: map[string]any{"url": "https://x.test"}, SigningKey: "k"}})
	requireValid(t, "ListHooks response fields", p, err)
}
