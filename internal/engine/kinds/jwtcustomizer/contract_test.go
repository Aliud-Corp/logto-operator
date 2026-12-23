package jwtcustomizer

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
	yes := true
	b := desired(&v1alpha1.JWTScript{Script: v1alpha1.TextSource{Value: "x"}, EnvironmentVariables: map[string]string{"A": "1"}, BlockIssuanceOnError: &yes}, nil)
	for _, op := range []string{"UpsertJwtCustomizer", "UpdateJwtCustomizer"} {
		p, err := contract.Request(op, b)
		requireValid(t, op, p, err)
	}
}
