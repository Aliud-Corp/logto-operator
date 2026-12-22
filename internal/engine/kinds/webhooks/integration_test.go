//go:build integration

package webhooks_test

import (
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/webhooks"
)

// On a real Logto: created, its signing key published, changed, and the key is the same after the change and a replay.
func TestOnARealLogto(t *testing.T) {
	c := kindtest.Real(t)
	d := strings.Replace(doc, "Example hook", "IT hook "+kindtest.Unique(t), 1)
	env, _ := apply(t, c, d)
	key := env.Outputs.Secrets[webhooks.OutputSigningKey("app")]
	if key.IsZero() {
		t.Fatal("no signing key published")
	}
	d = strings.Replace(d, "[PostSignIn, PostResetPassword]", "[User.Data.Updated]", 1)
	apply(t, c, d)
	env, p := apply(t, c, d)
	kindtest.Unchanged(t, p)
	if env.Outputs.Secrets[webhooks.OutputSigningKey("app")].Reveal() != key.Reveal() {
		t.Fatal("the signing key changed")
	}
}
