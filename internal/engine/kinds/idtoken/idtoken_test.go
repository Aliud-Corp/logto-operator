package idtoken_test

import (
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/idtoken"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
)

func TestTheClaimsAreExactAndAnAbsentBlockIsNotManaged(t *testing.T) {
	fake, c := kindtest.Fake(t)
	before := len(fake.IDTokenClaims())
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, ""), idtoken.Kind{}))
	if len(fake.IDTokenClaims()) != before {
		t.Fatal("an undeclared block was managed")
	}
	const doc = "  idToken: {extendedClaims: [roles, sso_identities]}\n"
	kindtest.Apply(t, c, kindtest.Spec(t, doc), idtoken.Kind{})
	if got := kindtest.JSON(fake.IDTokenClaims()); got != `["roles","sso_identities"]` {
		t.Fatalf("claims = %s", got)
	}
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, "  idToken: {extendedClaims: [sso_identities, roles]}\n"), idtoken.Kind{}))
	kindtest.Apply(t, c, kindtest.Spec(t, "  idToken: {extendedClaims: []}\n"), idtoken.Kind{})
	if len(fake.IDTokenClaims()) != 0 {
		t.Fatalf("claims = %v", fake.IDTokenClaims())
	}
}
