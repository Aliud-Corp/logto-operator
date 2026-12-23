package customphrases_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/customphrases"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

const doc = `  customPhrases:
    fr: {value: {action: {sign_in: Entrer}, description: {no_account: "Pas de compte ?"}}}
`

func TestALanguageHoldsExactlyTheDeclaredPhrases(t *testing.T) {
	fake, c := kindtest.Fake(t)
	for _, tag := range []mgmt.ReplaceCustomPhraseParamsLanguageTag{"fr", "de"} {
		req, _ := mgmt.NewReplaceCustomPhraseRequestWithBody(c.Endpoint(), tag, "application/json", strings.NewReader(`{"action":{"sign_in":"old","continue":"gone"}}`))
		if err := c.Do(context.Background(), req, nil); err != nil {
			t.Fatal(err)
		}
	}
	p := kindtest.Apply(t, c, kindtest.Spec(t, doc), customphrases.Kind{})
	if n := len(p.Ops[0].Changes); n != 3 {
		t.Fatalf("%d changes, want the new, the changed and the removed phrase: %v", n, p.Ops[0].Changes)
	}
	if got := kindtest.JSON(fake.Phrases("fr")); got != `{"action":{"sign_in":"Entrer"},"description":{"no_account":"Pas de compte ?"}}` {
		t.Fatalf("fr = %s", got)
	}
	if got := kindtest.JSON(fake.Phrases("de")); got != `{"action":{"continue":"gone","sign_in":"old"}}` {
		t.Fatalf("de = %s", got)
	}
	writes := fake.Writes()
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, doc), customphrases.Kind{}))
	if fake.Writes() != writes {
		t.Fatalf("the replay wrote %d times", fake.Writes()-writes)
	}
}
