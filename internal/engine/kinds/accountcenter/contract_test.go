package accountcenter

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
	b := declared(&v1alpha1.AccountCenter{
		Enabled: &yes, WebAuthnRelatedOrigins: &[]string{"https://x.test"},
		Fields: &v1alpha1.AccountCenterFields{
			Name: "Edit", Avatar: "Edit", Profile: "Edit", Username: "Edit", Email: "ReadOnly", Phone: "Off", Password: "Edit",
			MFA: "Edit", Passkey: "Edit", TrustedDevice: "Edit", Social: "Edit", Session: "Edit", CustomData: "Off",
		},
	})
	p, err := contract.Request("UpdateAccountCenterSettings", b)
	requireValid(t, "UpdateAccountCenterSettings", p, err)
	p, err = contract.ResponseFields("GetAccountCenterSettings", 200, b)
	requireValid(t, "GetAccountCenterSettings response fields", p, err)
}
