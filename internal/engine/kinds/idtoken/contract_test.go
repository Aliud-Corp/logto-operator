package idtoken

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
	b := desired(&v1alpha1.IDToken{ExtendedClaims: []v1alpha1.IDTokenClaim{"roles", "organizations", "organization_roles"}})
	p, err := contract.Request("UpsertIdTokenConfig", b)
	requireValid(t, "UpsertIdTokenConfig", p, err)
	p, err = contract.ResponseFields("GetIdTokenConfig", 200, b)
	requireValid(t, "GetIdTokenConfig response fields", p, err)
}
