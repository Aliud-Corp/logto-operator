//go:build integration

package idtoken_test

import (
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/idtoken"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
)

// On a real Logto: each list is kept as written.
func TestOnARealLogto(t *testing.T) {
	c := kindtest.Real(t)
	for _, doc := range []string{"  idToken: {extendedClaims: [sso_identities]}\n", "  idToken: {extendedClaims: []}\n", "  idToken: {extendedClaims: [roles, organizations, organization_roles]}\n"} {
		kindtest.Apply(t, c, kindtest.Spec(t, doc), idtoken.Kind{})
		p, err := kindtest.Plan(c, kindtest.Spec(t, doc), idtoken.Kind{})
		if err != nil {
			t.Fatal(err)
		}
		kindtest.Unchanged(t, p)
	}
}
