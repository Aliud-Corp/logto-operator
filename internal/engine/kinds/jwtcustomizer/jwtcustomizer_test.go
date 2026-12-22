package jwtcustomizer_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/jwtcustomizer"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/logto/client"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

const doc = `  jwtCustomizer:
    accessToken:
      script: {value: "const getCustomJwtClaims = async () => ({ a: 1 });"}
`

func write(t *testing.T, c *client.Client, body string) {
	t.Helper()
	req, err := mgmt.NewUpsertJwtCustomizerRequestWithBody(c.Endpoint(), "access-token", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Do(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
}

func TestTheScriptIsCreatedAndAReplayWritesNothing(t *testing.T) {
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, doc), jwtcustomizer.Kind{})
	if s := fake.JWTScript("access-token")["script"]; s != "const getCustomJwtClaims = async () => ({ a: 1 });" {
		t.Fatalf("script = %v", s)
	}
	if fake.JWTScript("client-credentials") != nil {
		t.Fatal("an undeclared script was written")
	}
	writes := fake.Writes()
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, doc), jwtcustomizer.Kind{}))
	if fake.Writes() != writes {
		t.Fatalf("the replay wrote %d times", fake.Writes()-writes)
	}
}

// An application writes its own variable at run time: neither a changed script nor a declared variable drops it.
func TestAVariableWrittenAtRunTimeSurvives(t *testing.T) {
	for name, body := range map[string]string{
		"a changed script":    doc,
		"a declared variable": doc + "      environmentVariables: {MODE: strict}\n",
	} {
		t.Run(name, func(t *testing.T) {
			fake, c := kindtest.Fake(t)
			write(t, c, `{"script":"old","environmentVariables":{"RUNTIME":"kept","MODE":"lax"},"blockIssuanceOnError":true}`)
			kindtest.Apply(t, c, kindtest.Spec(t, body), jwtcustomizer.Kind{})
			got := fake.JWTScript("access-token")
			vars := got["environmentVariables"].(map[string]any)
			if got["script"] == "old" || vars["RUNTIME"] != "kept" || got["blockIssuanceOnError"] != true {
				t.Fatalf("script = %v", got)
			}
			if want := map[bool]string{true: "strict", false: "lax"}[body != doc]; vars["MODE"] != want {
				t.Fatalf("MODE = %v, want %s", vars["MODE"], want)
			}
			kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, body), jwtcustomizer.Kind{}))
		})
	}
}
