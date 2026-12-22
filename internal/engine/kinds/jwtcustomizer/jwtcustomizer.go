// Package jwtcustomizer reconciles the scripts that add claims to tokens, one per kind of token. A self-hosted Logto
// runs them when it issues a token (integration_test.go mints one). An application may keep its own data in a script's
// environment variables: only the declared ones are owned, and a PATCH of the script leaves the others untouched.
package jwtcustomizer

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/Aliud-Corp/logto-operator/api/v1alpha1"
	"github.com/Aliud-Corp/logto-operator/internal/engine"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindkit"
	"github.com/Aliud-Corp/logto-operator/internal/engine/plan"
	"github.com/Aliud-Corp/logto-operator/internal/logto/capability"
	"github.com/Aliud-Corp/logto-operator/internal/logto/client"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

// Name of the kind.
const Name = "jwtCustomizer"

// Kind reconciles spec.jwtCustomizer.
type Kind struct{}

func (Kind) Name() string        { return Name }
func (Kind) DependsOn() []string { return nil }

// wireScript is what the kind reads and sends. A PATCH needs the script, and replaces environmentVariables whole when
// it carries them.
type wireScript struct {
	Script               string         `json:"script"`
	EnvironmentVariables map[string]any `json:"environmentVariables,omitempty"`
	BlockIssuanceOnError *bool          `json:"blockIssuanceOnError,omitempty"`
}

type payload struct {
	path   string // the token type, in Logto's route
	create bool
	body   wireScript
}

type declaredScript struct {
	key, path string
	d         *v1alpha1.JWTScript
}

func scripts(c *v1alpha1.JWTCustomizer) []declaredScript {
	if c == nil {
		return nil
	}
	var out []declaredScript
	for _, s := range []declaredScript{{"accessToken", "access-token", c.AccessToken}, {"clientCredentials", "client-credentials", c.ClientCredentials}} {
		if s.d != nil {
			out = append(out, s)
		}
	}
	return out
}

// Needs lists the bodies the kind can send.
func (Kind) Needs(env *engine.Env) ([]capability.Need, error) {
	var needs []capability.Need
	for _, s := range scripts(env.Spec.JWTCustomizer) {
		for _, op := range []string{"UpsertJwtCustomizer", "UpdateJwtCustomizer"} {
			need, err := kindkit.Need(op, "spec.jwtCustomizer."+s.key, desired(s.d, nil))
			if err != nil {
				return nil, err
			}
			need.Fields = capability.Prefix(need.Fields, "environmentVariables")
			needs = append(needs, need)
		}
	}
	return needs, nil
}

// desired is the body to send: the variables only when some are declared, over the ones Logto holds.
func desired(d *v1alpha1.JWTScript, have map[string]any) wireScript {
	w := wireScript{Script: d.Script.Value, BlockIssuanceOnError: d.BlockIssuanceOnError}
	if len(d.EnvironmentVariables) > 0 {
		w.EnvironmentVariables, _ = kindkit.Overlay(have, d.EnvironmentVariables).(map[string]any)
	}
	return w
}

// Plan observes each declared script.
func (Kind) Plan(ctx context.Context, env *engine.Env) ([]plan.Op, error) {
	var ops []plan.Op
	for _, s := range scripts(env.Spec.JWTCustomizer) {
		req, err := mgmt.NewGetJwtCustomizerRequest(env.Client.Endpoint(), mgmt.GetJwtCustomizerParamsTokenTypePath(s.path))
		if err != nil {
			return nil, err
		}
		var have wireScript
		err = env.Client.Do(ctx, req, &have)
		var api *client.APIError
		missing := errors.As(err, &api) && api.Status == http.StatusNotFound
		if err != nil && !missing {
			return nil, err
		}
		want := desired(s.d, have.EnvironmentVariables)
		var changes []plan.Change
		changes = kindkit.Field(changes, "script", have.Script, want.Script)
		for _, name := range kindkit.Keys(s.d.EnvironmentVariables) {
			from, _ := have.EnvironmentVariables[name].(string)
			changes = kindkit.Field(changes, "environmentVariables."+name, from, s.d.EnvironmentVariables[name])
		}
		if b := want.BlockIssuanceOnError; b != nil {
			held := have.BlockIssuanceOnError != nil && *have.BlockIssuanceOnError
			changes = kindkit.Field(changes, "blockIssuanceOnError", strconv.FormatBool(held), strconv.FormatBool(*b))
		}
		action := kindkit.Action(changes)
		if missing {
			action = plan.Create
		}
		ops = append(ops, plan.Op{Kind: Name, Key: s.key, Name: s.path, Action: action, Changes: changes, Payload: payload{path: s.path, create: missing, body: want}})
	}
	return ops, nil
}

// Apply writes one script: PUT when Logto holds none, else PATCH, which keeps what the body does not carry.
func (Kind) Apply(ctx context.Context, env *engine.Env, op plan.Op) error {
	p := op.Payload.(payload)
	return kindkit.Send(ctx, env, p.body, nil, func(s, ct string, b *bytes.Reader) (*http.Request, error) {
		if p.create {
			return mgmt.NewUpsertJwtCustomizerRequestWithBody(s, mgmt.UpsertJwtCustomizerParamsTokenTypePath(p.path), ct, b)
		}
		return mgmt.NewUpdateJwtCustomizerRequestWithBody(s, mgmt.UpdateJwtCustomizerParamsTokenTypePath(p.path), ct, b)
	})
}
