// Package customphrases reconciles the phrases of the sign-in pages, one language at a time. A declared language holds
// exactly the declared phrases: Logto's PUT replaces them all, and a phrase taken out of the document goes back to
// Logto's own words. A language the document does not declare is left alone.
package customphrases

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Aliud-Corp/logto-operator/internal/engine"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindkit"
	"github.com/Aliud-Corp/logto-operator/internal/engine/plan"
	"github.com/Aliud-Corp/logto-operator/internal/logto/capability"
	"github.com/Aliud-Corp/logto-operator/internal/logto/client"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

// Name of the kind.
const Name = "customPhrases"

// Kind reconciles spec.customPhrases.
type Kind struct{}

func (Kind) Name() string        { return Name }
func (Kind) DependsOn() []string { return nil }

// Needs names the operation; the keys of the body are phrases, which Logto checks.
func (Kind) Needs(env *engine.Env) ([]capability.Need, error) {
	var needs []capability.Need
	for _, tag := range kindkit.Keys(env.Spec.CustomPhrases) {
		needs = append(needs, capability.Need{OperationID: "ReplaceCustomPhrase", Where: "spec.customPhrases." + tag})
	}
	return needs, nil
}

// flat lists the phrases of a tree by their dotted path.
func flat(prefix string, tree map[string]any, out map[string]string) map[string]string {
	for k, v := range tree {
		if sub, ok := v.(map[string]any); ok {
			flat(prefix+k+".", sub, out)
			continue
		}
		out[prefix+k], _ = v.(string)
	}
	return out
}

// Plan observes each declared language.
func (Kind) Plan(ctx context.Context, env *engine.Env) ([]plan.Op, error) {
	var ops []plan.Op
	for _, tag := range kindkit.Keys(env.Spec.CustomPhrases) {
		var want map[string]any
		if err := json.Unmarshal(env.Spec.CustomPhrases[tag].Value.Raw, &want); err != nil {
			return nil, err
		}
		req, err := mgmt.NewGetCustomPhraseRequest(env.Client.Endpoint(), mgmt.GetCustomPhraseParamsLanguageTag(tag))
		if err != nil {
			return nil, err
		}
		var have struct {
			Translation map[string]any `json:"translation"`
		}
		err = env.Client.Do(ctx, req, &have)
		var api *client.APIError
		missing := errors.As(err, &api) && api.Status == http.StatusNotFound
		if err != nil && !missing {
			return nil, err
		}
		from, to := flat("", have.Translation, map[string]string{}), flat("", want, map[string]string{})
		all := map[string]bool{}
		for k := range from {
			all[k] = true
		}
		for k := range to {
			all[k] = true
		}
		var changes []plan.Change
		for _, k := range kindkit.Keys(all) {
			changes = kindkit.Field(changes, k, from[k], to[k])
		}
		action := kindkit.Action(changes)
		if missing {
			action = plan.Create
		}
		ops = append(ops, plan.Op{Kind: Name, Key: tag, Name: tag, Action: action, Changes: changes, Payload: want})
	}
	return ops, nil
}

// Apply writes one language.
func (Kind) Apply(ctx context.Context, env *engine.Env, op plan.Op) error {
	return kindkit.Send(ctx, env, op.Payload, nil, func(s, ct string, b *bytes.Reader) (*http.Request, error) {
		return mgmt.NewReplaceCustomPhraseRequestWithBody(s, mgmt.ReplaceCustomPhraseParamsLanguageTag(op.Key), ct, b)
	})
}
