package captchaprovider

import (
	"testing"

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
	config := capConfig{Type: typeCap, Endpoint: "https://cap.example.test", SiteKey: "k", SecretKey: "s"}
	p, err := contract.Request("UpdateCaptchaProvider", wireProvider{Config: config})
	requireValid(t, "UpdateCaptchaProvider", p, err)
	p, err = contract.ResponseFields("GetCaptchaProvider", 200, wireProvider{Config: config})
	requireValid(t, "GetCaptchaProvider response fields", p, err)
}
