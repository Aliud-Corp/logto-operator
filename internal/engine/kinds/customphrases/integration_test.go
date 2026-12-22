//go:build integration

package customphrases_test

import (
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/customphrases"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
)

// On a real Logto: a language is created, loses a phrase, and each replay plans nothing.
func TestOnARealLogto(t *testing.T) {
	c := kindtest.Real(t)
	for _, d := range []string{doc, "  customPhrases:\n    fr: {value: {action: {sign_in: Entrer}}}\n"} {
		kindtest.Apply(t, c, kindtest.Spec(t, d), customphrases.Kind{})
		p, err := kindtest.Plan(c, kindtest.Spec(t, d), customphrases.Kind{})
		if err != nil {
			t.Fatal(err)
		}
		kindtest.Unchanged(t, p)
	}
}
