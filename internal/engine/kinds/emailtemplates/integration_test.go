//go:build integration

package emailtemplates_test

import (
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/emailtemplates"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
)

// On a real Logto: the templates are kept as written, and one language changes without the other.
func TestOnARealLogto(t *testing.T) {
	c := kindtest.Real(t)
	u := kindtest.Unique(t)
	first := strings.ReplaceAll(doc, "Code {{code}}", "Code {{code}} "+u)
	for _, d := range []string{first, strings.Replace(first, "Le code", "Votre code", 1)} {
		if p := kindtest.Apply(t, c, kindtest.Spec(t, d), emailtemplates.Kind{}); !p.Changed() {
			t.Fatal("nothing was applied")
		}
		p, err := kindtest.Plan(c, kindtest.Spec(t, d), emailtemplates.Kind{})
		if err != nil {
			t.Fatal(err)
		}
		kindtest.Unchanged(t, p)
	}
}
