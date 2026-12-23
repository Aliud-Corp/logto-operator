// Package accountcenter reconciles the declared keys of the account center, a singleton. Logto replaces fields whole
// (measured on 1.47.0): a field the document leaves out is sent back as Logto holds it.
package accountcenter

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
const Name = "accountCenter"

// Kind reconciles spec.accountCenter.
type Kind struct{}

func (Kind) Name() string        { return Name }
func (Kind) DependsOn() []string { return nil }

// declared are the declared keys with their value, named and shaped as Logto's.
func declared(d *v1alpha1.AccountCenter) map[string]any {
	out := map[string]any{}
	if d.Enabled != nil {
		out["enabled"] = *d.Enabled
	}
	if d.Fields != nil {
		out["fields"] = *d.Fields
	}
	if d.WebAuthnRelatedOrigins != nil {
		out["webauthnRelatedOrigins"] = append([]string{}, *d.WebAuthnRelatedOrigins...)
	}
	return out
}

// Needs lists the fields the PATCH can send.
func (Kind) Needs(env *engine.Env) ([]capability.Need, error) {
	if env.Spec.AccountCenter == nil {
		return nil, nil
	}
	need, err := kindkit.Need("UpdateAccountCenterSettings", "spec.accountCenter", declared(env.Spec.AccountCenter))
	return []capability.Need{need}, err
}

// Plan observes the account center and diffs the declared keys.
func (Kind) Plan(ctx context.Context, env *engine.Env) ([]plan.Op, error) {
	if env.Spec.AccountCenter == nil {
		return nil, nil
	}
	req, err := mgmt.NewGetAccountCenterSettingsRequest(env.Client.Endpoint())
	if err != nil {
		return nil, err
	}
	var have map[string]any
	if err := env.Client.Do(ctx, req, &have); err != nil {
		return nil, err
	}
	want := declared(env.Spec.AccountCenter)
	patch := map[string]any{}
	var changes []plan.Change
	for _, k := range kindkit.Keys(want) {
		if !kindkit.InSync(have[k], want[k]) {
			patch[k] = kindkit.Overlay(have[k], want[k])
			changes = append(changes, plan.Change{Field: k, From: kindkit.JSON(have[k]), To: kindkit.JSON(patch[k])})
		}
	}
	return []plan.Op{{Kind: Name, Key: "default", Action: kindkit.Action(changes), Changes: changes, Payload: patch}}, nil
}

// Apply sends the PATCH of the changed keys.
func (Kind) Apply(ctx context.Context, env *engine.Env, op plan.Op) error {
	return kindkit.Send(ctx, env, op.Payload, nil, func(s, ct string, b *bytes.Reader) (*http.Request, error) {
		return mgmt.NewUpdateAccountCenterSettingsRequestWithBody(s, ct, b)
	})
}
