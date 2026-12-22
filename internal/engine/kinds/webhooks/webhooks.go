// Package webhooks reconciles webhooks, matched by name. Logto generates the signing key of each and returns it with
// the webhook: the kind publishes it as a secret output when asked, and never rotates it.
package webhooks

import (
	"bytes"
	"context"
	"net/http"
	"strconv"

	"github.com/Aliud-Corp/logto-operator/api/v1alpha1"
	"github.com/Aliud-Corp/logto-operator/internal/engine"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindkit"
	"github.com/Aliud-Corp/logto-operator/internal/engine/plan"
	"github.com/Aliud-Corp/logto-operator/internal/logto/capability"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
	"github.com/Aliud-Corp/logto-operator/internal/secrets"
)

// Name of the kind.
const Name = "webhooks"

// OutputSigningKey names the output of a webhook's signing key.
func OutputSigningKey(key string) string { return "webhooks." + key + ".signingKey" }

// Kind reconciles spec.webhooks.
type Kind struct{}

func (Kind) Name() string        { return Name }
func (Kind) DependsOn() []string { return nil }

type wireHook struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Events     []string       `json:"events"`
	Config     map[string]any `json:"config"`
	Enabled    bool           `json:"enabled"`
	SigningKey string         `json:"signingKey"`
}

// writeHook is the body of a create and of an update; config is replaced whole by Logto.
type writeHook struct {
	Name    string                  `json:"name"`
	Events  []v1alpha1.WebhookEvent `json:"events"`
	Config  any                     `json:"config"`
	Enabled bool                    `json:"enabled"`
}

type hookConfig struct {
	URL string `json:"url"`
}

func body(d v1alpha1.Webhook, have map[string]any) writeHook {
	return writeHook{Name: d.Name, Events: d.Events, Config: kindkit.Overlay(have, hookConfig{URL: d.URL}), Enabled: d.Enabled == nil || *d.Enabled}
}

// Needs lists the bodies the kind can send.
func (Kind) Needs(env *engine.Env) ([]capability.Need, error) {
	var needs []capability.Need
	for _, key := range kindkit.Keys(env.Spec.Webhooks) {
		for _, op := range []string{"CreateHook", "UpdateHook"} {
			need, err := kindkit.Need(op, "spec.webhooks."+key, body(env.Spec.Webhooks[key], nil))
			if err != nil {
				return nil, err
			}
			needs = append(needs, need)
		}
	}
	return append(needs, kindkit.Deletes(env.Spec.Prune.Webhooks, "spec.prune.webhooks", "DeleteHook")...), nil
}

type payload struct {
	id     string
	delete bool
	body   writeHook
}

func list(ctx context.Context, env *engine.Env) ([]wireHook, error) {
	return kindkit.List[wireHook](ctx, env, func(p kindkit.Page) (*http.Request, error) {
		return mgmt.NewListHooksRequest(env.Client.Endpoint(), &mgmt.ListHooksParams{Page: p.Page, PageSize: p.Size})
	})
}

// Plan observes the webhooks.
func (Kind) Plan(ctx context.Context, env *engine.Env) ([]plan.Op, error) {
	if len(env.Spec.Webhooks) == 0 && !env.Spec.Prune.Webhooks {
		return nil, nil
	}
	observed, err := list(ctx, env)
	if err != nil {
		return nil, err
	}
	return kindkit.Collection[v1alpha1.Webhook, wireHook]{
		Kind: Name, Where: "spec.webhooks", Declared: env.Spec.Webhooks,
		Natural: func(_ string, d v1alpha1.Webhook) string { return d.Name },
		Held:    func(h wireHook) string { return h.Name },
		Prune:   env.Spec.Prune.Webhooks, Keep: env.Spec.Prune.Keep,
		Create: func(key string, d v1alpha1.Webhook) ([]plan.Op, error) {
			b := body(d, nil)
			return []plan.Op{{
				Kind: Name, Key: key, Name: d.Name, Action: plan.Create,
				Changes: []plan.Change{{Field: "config.url", To: d.URL}, {Field: "events", To: plan.List(names(d.Events))}, {Field: "enabled", To: strconv.FormatBool(b.Enabled)}},
				Payload: payload{body: b},
			}}, nil
		},
		Update: func(key string, d v1alpha1.Webhook, have wireHook) ([]plan.Op, error) {
			b := body(d, have.Config)
			var changes []plan.Change
			url, _ := have.Config["url"].(string)
			changes = kindkit.Field(changes, "config.url", url, d.URL)
			if want := names(d.Events); !plan.SameSet(have.Events, want) {
				changes = append(changes, plan.Change{Field: "events", From: plan.List(have.Events), To: plan.List(want)})
			}
			changes = kindkit.Field(changes, "enabled", strconv.FormatBool(have.Enabled), strconv.FormatBool(b.Enabled))
			return []plan.Op{{Kind: Name, Key: key, Name: d.Name, Action: kindkit.Action(changes), Changes: changes, Payload: payload{id: have.ID, body: b}}}, nil
		},
		Delete: func(h wireHook) plan.Op {
			return plan.Op{Kind: Name, Key: h.Name, Name: h.Name, Action: plan.Delete, Payload: payload{id: h.ID, delete: true}}
		},
	}.Plan(observed)
}

// Apply runs one op.
func (Kind) Apply(ctx context.Context, env *engine.Env, op plan.Op) error {
	p := op.Payload.(payload)
	switch {
	case p.delete:
		req, err := mgmt.NewDeleteHookRequest(env.Client.Endpoint(), p.id)
		if err != nil {
			return err
		}
		return env.Client.Do(ctx, req, nil)
	case p.id == "":
		return kindkit.Send(ctx, env, p.body, nil, func(s, ct string, b *bytes.Reader) (*http.Request, error) {
			return mgmt.NewCreateHookRequestWithBody(s, ct, b)
		})
	default:
		return kindkit.Send(ctx, env, p.body, nil, func(s, ct string, b *bytes.Reader) (*http.Request, error) {
			return mgmt.NewUpdateHookRequestWithBody(s, p.id, ct, b)
		})
	}
}

// Publish publishes, after an apply, the signing key of every webhook declared with signingKey.publish.
func (Kind) Publish(ctx context.Context, env *engine.Env, _ []plan.Op) error {
	keys := map[string]string{} // Logto name -> document key
	for key, d := range env.Spec.Webhooks {
		if d.SigningKey != nil && d.SigningKey.Publish {
			keys[d.Name] = key
		}
	}
	if len(keys) == 0 {
		return nil
	}
	observed, err := list(ctx, env)
	if err != nil {
		return err
	}
	for _, h := range observed {
		key, ok := keys[h.Name]
		if !ok {
			continue
		}
		sec := secrets.New(h.SigningKey)
		if env.Secrets.Redactor != nil {
			env.Secrets.Redactor.Add(sec)
		}
		env.Outputs.SetSecret(OutputSigningKey(key), sec)
	}
	return nil
}

func names(events []v1alpha1.WebhookEvent) []string {
	out := make([]string, len(events))
	for i, e := range events {
		out[i] = string(e)
	}
	return out
}
