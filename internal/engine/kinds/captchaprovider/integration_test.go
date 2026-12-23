//go:build integration

package captchaprovider_test

import (
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/captchaprovider"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
)

// On a real Logto: written, a replay plans nothing, and a changed secret key is drift that reaches Logto.
func TestOnARealLogto(t *testing.T) {
	c := kindtest.Real(t)
	for _, secret := range []string{"first-value", "second-value"} {
		t.Setenv("TEST_CAP_SECRET", secret)
		if p := kindtest.Apply(t, c, kindtest.Spec(t, doc), captchaprovider.Kind{}); !p.Changed() {
			t.Fatal("a changed secret key is not drift")
		}
		p, err := kindtest.Plan(c, kindtest.Spec(t, doc), captchaprovider.Kind{})
		if err != nil {
			t.Fatal(err)
		}
		kindtest.Unchanged(t, p)
	}
}
