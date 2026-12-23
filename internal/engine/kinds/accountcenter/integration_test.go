//go:build integration

package accountcenter_test

import (
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/accountcenter"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
)

// On a real Logto: the declared keys are kept as written.
func TestOnARealLogto(t *testing.T) {
	c := kindtest.Real(t)
	for _, doc := range []string{doc, "  accountCenter: {fields: {mfa: Edit, session: Edit, social: Edit, password: Edit}}\n"} {
		kindtest.Apply(t, c, kindtest.Spec(t, doc), accountcenter.Kind{})
		p, err := kindtest.Plan(c, kindtest.Spec(t, doc), accountcenter.Kind{})
		if err != nil {
			t.Fatal(err)
		}
		kindtest.Unchanged(t, p)
	}
}
