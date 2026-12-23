// Package idtoken reconciles the extended claims of ID tokens, a singleton: absent from the document, it is not managed.
package idtoken

import (
	"bytes"
	"context"
	"net/http"

	"github.com/Aliud-Corp/logto-operator/api/v1alpha1"
	"github.com/Aliud-Corp/logto-operator/internal/engine"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindkit"
	"github.com/Aliud-Corp/logto-operator/internal/engine/plan"
	"github.com/Aliud-Corp/logto-operator/internal/logto/capability"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

// Name of the kind.
const Name = "idToken"

// Kind reconciles spec.idToken.
type Kind struct{}

func (Kind) Name() string        { return Name }
func (Kind) DependsOn() []string { return nil }

type wireConfig struct {
	EnabledExtendedClaims []string `json:"enabledExtendedClaims"`
}

func desired(d *v1alpha1.IDToken) wireConfig {
	w := wireConfig{EnabledExtendedClaims: []string{}}
	for _, c := range d.ExtendedClaims {
		w.EnabledExtendedClaims = append(w.EnabledExtendedClaims, string(c))
	}
	return w
}

// Needs lists the body the kind can send.
func (Kind) Needs(env *engine.Env) ([]capability.Need, error) {
	if env.Spec.IDToken == nil {
		return nil, nil
	}
	need, err := kindkit.Need("UpsertIdTokenConfig", "spec.idToken", desired(env.Spec.IDToken))
	return []capability.Need{need}, err
}

// Plan observes the claims.
func (Kind) Plan(ctx context.Context, env *engine.Env) ([]plan.Op, error) {
	if env.Spec.IDToken == nil {
		return nil, nil
	}
	req, err := mgmt.NewGetIdTokenConfigRequest(env.Client.Endpoint())
	if err != nil {
		return nil, err
	}
	var have wireConfig
	if err := env.Client.Do(ctx, req, &have); err != nil {
		return nil, err
	}
	want := desired(env.Spec.IDToken)
	var changes []plan.Change
	if !plan.SameSet(have.EnabledExtendedClaims, want.EnabledExtendedClaims) {
		changes = append(changes, plan.Change{Field: "extendedClaims", From: plan.List(have.EnabledExtendedClaims), To: plan.List(want.EnabledExtendedClaims)})
	}
	return []plan.Op{{Kind: Name, Key: "default", Action: kindkit.Action(changes), Changes: changes, Payload: want}}, nil
}

// Apply writes the claims.
func (Kind) Apply(ctx context.Context, env *engine.Env, op plan.Op) error {
	return kindkit.Send(ctx, env, op.Payload, nil, func(s, ct string, b *bytes.Reader) (*http.Request, error) {
		return mgmt.NewUpsertIdTokenConfigRequestWithBody(s, ct, b)
	})
}
