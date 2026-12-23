// Package captchaprovider reconciles the tenant's CAPTCHA provider, a singleton: absent from the document, it is not
// managed at all. Logto returns its config with the secret key in clear (measured on 1.47.0): it is compared like any
// field and masked in the plan. It never deletes the provider.
package captchaprovider

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/Aliud-Corp/logto-operator/internal/engine"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindkit"
	"github.com/Aliud-Corp/logto-operator/internal/engine/plan"
	"github.com/Aliud-Corp/logto-operator/internal/logto/capability"
	"github.com/Aliud-Corp/logto-operator/internal/logto/client"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

// Name of the kind.
const Name = "captchaProvider"

const typeCap = "Cap"

// Kind reconciles spec.captchaProvider.
type Kind struct{}

func (Kind) Name() string        { return Name }
func (Kind) DependsOn() []string { return nil }

type capConfig struct {
	Type      string `json:"type"`
	Endpoint  string `json:"endpoint"`
	SiteKey   string `json:"siteKey"`
	SecretKey string `json:"secretKey"`
}

type wireProvider struct {
	Config any `json:"config"`
}

// Needs lists the body the kind can send; config is one of several shapes, which Logto checks.
func (Kind) Needs(env *engine.Env) ([]capability.Need, error) {
	if env.Spec.CaptchaProvider == nil {
		return nil, nil
	}
	need, err := kindkit.Need("UpdateCaptchaProvider", "spec.captchaProvider", wireProvider{Config: capConfig{}})
	if err != nil {
		return nil, err
	}
	need.Fields = capability.Prefix(need.Fields, "config")
	return []capability.Need{need}, nil
}

// Get reads the provider's config, and whether Logto holds one.
func Get(ctx context.Context, env *engine.Env) (map[string]any, bool, error) {
	req, err := mgmt.NewGetCaptchaProviderRequest(env.Client.Endpoint())
	if err != nil {
		return nil, false, err
	}
	var have struct {
		Config map[string]any `json:"config"`
	}
	err = env.Client.Do(ctx, req, &have)
	var api *client.APIError
	if errors.As(err, &api) && api.Status == http.StatusNotFound {
		return nil, false, nil
	}
	return have.Config, err == nil, err
}

// Plan observes the provider and diffs it with the declared one.
func (Kind) Plan(ctx context.Context, env *engine.Env) ([]plan.Op, error) {
	d := env.Spec.CaptchaProvider
	if d == nil {
		return nil, nil
	}
	want := capConfig{Type: typeCap, Endpoint: d.Cap.Endpoint}
	var err error
	if want.SiteKey, err = env.Secrets.String("spec.captchaProvider.cap.siteKey", d.Cap.SiteKey); err != nil {
		return nil, err
	}
	secret, err := env.Secrets.Secret("spec.captchaProvider.cap.secretKey", d.Cap.SecretKey)
	if err != nil {
		return nil, err
	}
	want.SecretKey = secret.Reveal()
	have, held, err := Get(ctx, env)
	if err != nil {
		return nil, err
	}
	text := func(k string) string {
		if v, ok := have[k]; ok {
			return fmt.Sprint(v)
		}
		return ""
	}
	var changes []plan.Change
	changes = kindkit.Field(changes, "config.type", text("type"), want.Type)
	changes = kindkit.Field(changes, "config.endpoint", text("endpoint"), want.Endpoint)
	changes = kindkit.Field(changes, "config.siteKey", text("siteKey"), want.SiteKey)
	if text("secretKey") != want.SecretKey {
		changes = append(changes, plan.Change{Field: "config.secretKey", From: plan.Masked, To: plan.Masked, Sensitive: true})
	}
	// The PUT replaces the config: a field a newer Logto adds to a Cap provider survives, one of another type of
	// provider does not.
	var config any = want
	if text("type") == typeCap {
		config = kindkit.Overlay(have, want)
	}
	action := kindkit.Action(changes)
	if !held {
		action = plan.Create
	}
	return []plan.Op{{Kind: Name, Key: "default", Name: typeCap, Action: action, Changes: changes, Payload: wireProvider{Config: config}}}, nil
}

// Apply writes the provider.
func (Kind) Apply(ctx context.Context, env *engine.Env, op plan.Op) error {
	return kindkit.Send(ctx, env, op.Payload, nil, func(s, ct string, b *bytes.Reader) (*http.Request, error) {
		return mgmt.NewUpdateCaptchaProviderRequestWithBody(s, ct, b)
	})
}
