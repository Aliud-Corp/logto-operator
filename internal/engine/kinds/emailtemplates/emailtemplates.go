// Package emailtemplates reconciles the tenant's e-mail templates, matched by language and type. Logto's PUT writes the
// templates it is given and leaves the others (measured on 1.44.0 and 1.47.0), each one whole.
package emailtemplates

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
const Name = "emailTemplates"

// Kind reconciles spec.emailTemplates.
type Kind struct{}

func (Kind) Name() string        { return Name }
func (Kind) DependsOn() []string { return nil }

type details struct {
	Subject     string `json:"subject"`
	ContentType string `json:"contentType"`
	Content     string `json:"content"`
}

type wireTemplate struct {
	LanguageTag  string `json:"languageTag"`
	TemplateType string `json:"templateType"`
	Details      any    `json:"details"`
}

type writeTemplates struct {
	Templates []wireTemplate `json:"templates"`
}

// wanted is the body of one template: its details over the ones Logto holds (a sender name survives).
func wanted(d v1alpha1.LocalizedEmailTemplate, have any) writeTemplates {
	return writeTemplates{Templates: []wireTemplate{{
		LanguageTag: d.LanguageTag, TemplateType: d.TemplateType,
		Details: kindkit.Overlay(have, details{Subject: d.Subject, ContentType: d.ContentType, Content: d.Content.Value}),
	}}}
}

// Needs lists the body the kind can send.
func (Kind) Needs(env *engine.Env) ([]capability.Need, error) {
	if e := env.Spec.EmailTemplates; e == nil || len(e.Items) == 0 {
		return nil, nil
	}
	need, err := kindkit.Need("ReplaceEmailTemplates", "spec.emailTemplates", wanted(env.Spec.EmailTemplates.Items[0], nil))
	return []capability.Need{need}, err
}

func key(languageTag, templateType string) string { return languageTag + "/" + templateType }

// Plan observes the templates.
func (Kind) Plan(ctx context.Context, env *engine.Env) ([]plan.Op, error) {
	if e := env.Spec.EmailTemplates; e == nil || len(e.Items) == 0 {
		return nil, nil
	}
	req, err := mgmt.NewListEmailTemplatesRequest(env.Client.Endpoint(), &mgmt.ListEmailTemplatesParams{})
	if err != nil {
		return nil, err
	}
	var observed []wireTemplate
	if err := env.Client.Do(ctx, req, &observed); err != nil {
		return nil, err
	}
	held := map[string]map[string]any{}
	for _, t := range observed {
		held[key(t.LanguageTag, t.TemplateType)], _ = t.Details.(map[string]any)
	}
	var ops []plan.Op
	for _, d := range env.Spec.EmailTemplates.Items {
		k := key(d.LanguageTag, d.TemplateType)
		have, exists := held[k]
		text := func(f string) string { s, _ := have[f].(string); return s }
		var changes []plan.Change
		changes = kindkit.Field(changes, "subject", text("subject"), d.Subject)
		changes = kindkit.Field(changes, "contentType", text("contentType"), d.ContentType)
		changes = kindkit.Field(changes, "content", text("content"), d.Content.Value)
		op := plan.Op{Kind: Name, Key: k, Name: k, Action: kindkit.Action(changes), Changes: changes, Payload: wanted(d, have)}
		if !exists {
			op.Action, op.Changes = plan.Create, []plan.Change{{Field: "subject", To: d.Subject}}
		}
		ops = append(ops, op)
	}
	return ops, nil
}

// Apply writes one template.
func (Kind) Apply(ctx context.Context, env *engine.Env, op plan.Op) error {
	return kindkit.Send(ctx, env, op.Payload, nil, func(s, ct string, b *bytes.Reader) (*http.Request, error) {
		return mgmt.NewReplaceEmailTemplatesRequestWithBody(s, ct, b)
	})
}
