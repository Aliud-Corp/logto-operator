package signinexperience

import (
	"context"
	"fmt"
	"slices"

	"github.com/Aliud-Corp/logto-operator/api/v1alpha1"
	"github.com/Aliud-Corp/logto-operator/internal/engine"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/captchaprovider"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/connectors"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindkit"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

// checkReferences refuses, before any write, a key that names what neither the document nor Logto has. Logto refuses
// an e-mail identifier without a connector late and vaguely; it accepts the others and misbehaves (measured on 1.47.0):
// an unknown social target or profile field is dropped without a word, and a CAPTCHA is turned on with no provider.
func checkReferences(ctx context.Context, env *engine.Env, d *v1alpha1.SignInExperience) error {
	if err := checkConnectors(ctx, env, d); err != nil {
		return err
	}
	if err := checkProfileFields(ctx, env, d); err != nil {
		return err
	}
	if d.CaptchaPolicy != nil && d.CaptchaPolicy.Enabled && env.Spec.CaptchaProvider == nil {
		_, held, err := captchaprovider.Get(ctx, env)
		if err != nil {
			return err
		}
		if !held {
			return fmt.Errorf("spec.signInExperience.captchaPolicy: Logto has no CAPTCHA provider; declare one in spec.captchaProvider")
		}
	}
	return nil
}

func checkConnectors(ctx context.Context, env *engine.Env, d *v1alpha1.SignInExperience) error {
	emailFor := needsEmail(d)
	var targets []string
	if d.SocialSignInConnectorTargets != nil {
		targets = *d.SocialSignInConnectorTargets
	}
	email, known := false, map[string]bool{}
	for _, k := range kindkit.Keys(env.Spec.Connectors) {
		if _, ok := env.Refs.Get(connectors.Name, k, connectors.RefEmail); ok {
			email = true
		}
		if t, ok := env.Refs.Get(connectors.Name, k, connectors.RefTarget); ok {
			known[t] = true
		}
	}
	missing := func(t string) bool { return !known[t] }
	if (emailFor == "" || email) && !slices.ContainsFunc(targets, missing) {
		return nil
	}
	req, err := mgmt.NewListConnectorsRequest(env.Client.Endpoint(), &mgmt.ListConnectorsParams{})
	if err != nil {
		return err
	}
	var list []struct {
		Type   string `json:"type"`
		Target string `json:"target"`
	}
	if err := env.Client.Do(ctx, req, &list); err != nil {
		return err
	}
	for _, c := range list {
		switch c.Type {
		case "Email":
			email = true
		case "Social":
			known[c.Target] = true
		}
	}
	if emailFor != "" && !email {
		return fmt.Errorf("spec.signInExperience.%s needs an e-mail connector; declare one in spec.connectors", emailFor)
	}
	if i := slices.IndexFunc(targets, missing); i >= 0 {
		return fmt.Errorf("spec.signInExperience.socialSignInConnectorTargets[%d]: no social connector has the target %q; "+
			"declare one in spec.connectors", i, targets[i])
	}
	return nil
}

// needsEmail names what in the document only works with an e-mail connector, empty when nothing does.
func needsEmail(d *v1alpha1.SignInExperience) string {
	if su := d.SignUp; su != nil {
		if su.Verify && slices.Contains(su.Identifiers, "email") {
			return "signUp: an e-mail identifier with verify"
		}
		if su.SecondaryIdentifiers != nil {
			for i, s := range *su.SecondaryIdentifiers {
				if s.Verify && s.Identifier == "email" {
					return fmt.Sprintf("signUp.secondaryIdentifiers[%d]: an e-mail identifier with verify", i)
				}
			}
		}
	}
	if m := d.ForgotPasswordMethods; m != nil && slices.Contains(*m, "EmailVerificationCode") {
		return "forgotPasswordMethods: EmailVerificationCode"
	}
	return ""
}

func checkProfileFields(ctx context.Context, env *engine.Env, d *v1alpha1.SignInExperience) error {
	if d.SignUpProfileFields == nil {
		return nil
	}
	known := map[string]bool{}
	for _, f := range env.Spec.CustomProfileFields {
		known[f.Name] = true
	}
	missing := func(name string) bool { return !known[name] }
	if !slices.ContainsFunc(*d.SignUpProfileFields, missing) {
		return nil
	}
	req, err := mgmt.NewListCustomProfileFieldsRequest(env.Client.Endpoint())
	if err != nil {
		return err
	}
	var held []profileField
	if err := env.Client.Do(ctx, req, &held); err != nil {
		return err
	}
	for _, f := range held {
		known[f.Name] = true
	}
	if i := slices.IndexFunc(*d.SignUpProfileFields, missing); i >= 0 {
		return fmt.Errorf("spec.signInExperience.signUpProfileFields[%d]: no profile field is named %q; "+
			"declare it in spec.customProfileFields", i, (*d.SignUpProfileFields)[i])
	}
	return nil
}
