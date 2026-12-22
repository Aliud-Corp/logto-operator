//go:build integration

package jwtcustomizer_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/applications"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/jwtcustomizer"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/resources"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/roles"
)

const minted = `  resources:
    api: {name: IT API SUFFIX, indicator: https://api-SUFFIX.example.test}
  applications:
    backend: {name: IT Backend SUFFIX, type: MachineToMachine, secret: {publish: true}}
  jwtCustomizer:
    accessToken:
      script: {value: "const getCustomJwtClaims = async () => ({ a: 1 });"}
    clientCredentials:
      script: {value: "const getCustomJwtClaims = async ({ environmentVariables }) => ({ probe: environmentVariables.PROBE });"}
      environmentVariables: {PROBE: "SUFFIX"}
`

// On a real Logto: a replay plans nothing, and a token Logto issues carries the claim of the script. The scripts are
// the tenant's: the test deletes nothing, and no other test reads a token's claims.
func TestATokenOfARealLogtoCarriesTheClaim(t *testing.T) {
	c := kindtest.Real(t)
	u := kindtest.Unique(t)
	spec := kindtest.Spec(t, strings.ReplaceAll(minted, "SUFFIX", u))
	e, err := engine.New(resources.Kind{}, roles.Kind{}, applications.Kind{}, jwtcustomizer.Kind{})
	if err != nil {
		t.Fatal(err)
	}
	env := kindtest.Env(c, spec)
	if _, err := e.Apply(context.Background(), env); err != nil {
		t.Fatal(err)
	}
	p, err := e.Apply(context.Background(), kindtest.Env(c, spec))
	if err != nil {
		t.Fatal(err)
	}
	kindtest.Unchanged(t, p)

	form := url.Values{"grant_type": {"client_credentials"}, "resource": {"https://api-" + u + ".example.test"}}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, c.Endpoint()+"/oidc/token", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(env.Outputs.IDs[applications.OutputID("backend")], env.Outputs.Secrets[applications.OutputSecret("backend")].Reveal())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&token); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(token.AccessToken, ".")
	if len(parts) != 3 {
		t.Fatalf("no JWT (status %d)", res.StatusCode)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatal(err)
	}
	if claims["probe"] != u {
		t.Fatalf("claims = %v: the script did not run", claims)
	}
}
