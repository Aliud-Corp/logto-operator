// Package signinexperience reconciles the declared keys of the sign-in experience, a singleton: every key the
// document does not declare is left as Logto has it. Logto's PATCH needs some sub-objects whole (color,
// languageInfo, signUp, each sign-in method): an undeclared part of such a key is taken from what Logto holds.
package signinexperience

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	"github.com/Aliud-Corp/logto-operator/internal/engine"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/captchaprovider"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/connectors"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindkit"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/profilefields"
	"github.com/Aliud-Corp/logto-operator/internal/engine/plan"
	"github.com/Aliud-Corp/logto-operator/internal/logto/capability"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

// Name of the kind.
const Name = "signInExperience"

// Kind reconciles spec.signInExperience.
type Kind struct{}

func (Kind) Name() string { return Name }
func (Kind) DependsOn() []string {
	return []string{connectors.Name, profilefields.Name, captchaprovider.Name}
}

// Needs lists the fields the PATCH can send.
func (Kind) Needs(env *engine.Env) ([]capability.Need, error) {
	d := env.Spec.SignInExperience
	if d == nil {
		return nil, nil
	}
	need, err := kindkit.Need("UpdateSignInExp", "spec.signInExperience", desired(d, wireSIE{}))
	if err != nil {
		return nil, err
	}
	return []capability.Need{need}, nil
}

// Plan observes the sign-in experience and diffs the declared keys.
func (Kind) Plan(ctx context.Context, env *engine.Env) ([]plan.Op, error) {
	d := env.Spec.SignInExperience
	if d == nil {
		return nil, nil
	}
	if err := checkReferences(ctx, env, d); err != nil {
		return nil, err
	}
	req, err := mgmt.NewGetSignInExpRequest(env.Client.Endpoint())
	if err != nil {
		return nil, err
	}
	var body json.RawMessage
	if err := env.Client.Do(ctx, req, &body); err != nil {
		return nil, err
	}
	var have wireSIE
	var raw map[string]any
	if err := json.Unmarshal(body, &have); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	want := desired(d, have)
	// The PATCH carries each changed key over what Logto holds in it (kindkit.Overlay): a sub-object is replaced
	// whole, and its fields the kind does not manage must survive.
	patch := map[string]any{}
	var changes []plan.Change
	// A key is in sync when writing the declared value over what Logto holds would change nothing: a field Logto
	// holds that the document does not declare (a default dark logo) is neither a drift nor overwritten.
	cmp := func(field string, w, h any, set func()) {
		if w == nil {
			return
		}
		if kindkit.InSync(raw[field], w) {
			return
		}
		changes = append(changes, plan.Change{Field: field, From: kindkit.JSON(h), To: kindkit.JSON(w)})
		set()
	}
	if want.Color != nil {
		cmp("color", want.Color, have.Color, func() { patch["color"] = kindkit.Overlay(raw["color"], want.Color) })
	}
	if want.LanguageInfo != nil {
		cmp("languageInfo", want.LanguageInfo, have.LanguageInfo, func() { patch["languageInfo"] = kindkit.Overlay(raw["languageInfo"], want.LanguageInfo) })
	}
	if want.Branding != nil {
		cmp("branding", want.Branding, have.Branding, func() { patch["branding"] = kindkit.Overlay(raw["branding"], want.Branding) })
	}
	if want.CustomCSS != nil {
		cmp("customCss", kindkit.Deref(want.CustomCSS), kindkit.Deref(have.CustomCSS), func() { patch["customCss"] = kindkit.Overlay(raw["customCss"], want.CustomCSS) })
	}
	if want.SignUp != nil {
		cmp("signUp", want.SignUp, have.SignUp, func() { patch["signUp"] = kindkit.Overlay(raw["signUp"], want.SignUp) })
	}
	if want.SignIn != nil {
		// Each sign-in method is written over the one Logto holds for the same identifier (fields per method a newer
		// Logto adds survive); the list of methods is the declared one.
		heldSignIn, _ := raw["signIn"].(map[string]any)
		signIn := map[string]any{"methods": kindkit.OverlayBy("identifier", heldSignIn["methods"], want.SignIn.Methods)}
		cmp("signIn", signIn, have.SignIn, func() { patch["signIn"] = kindkit.Overlay(raw["signIn"], signIn) })
	}
	if want.UnknownSessionRedirectURL != nil {
		cmp("unknownSessionRedirectUrl", kindkit.Deref(want.UnknownSessionRedirectURL), kindkit.Deref(have.UnknownSessionRedirectURL),
			func() {
				patch["unknownSessionRedirectUrl"] = kindkit.Overlay(raw["unknownSessionRedirectUrl"], want.UnknownSessionRedirectURL)
			})
	}
	// The other keys carry no completion of their own: each is compared and sent like the ones above.
	for _, k := range []struct {
		field    string
		declared bool
		want     any
	}{
		{"signInMode", want.SignInMode != nil, want.SignInMode},
		{"signUpProfileFields", want.SignUpProfileFields != nil, want.SignUpProfileFields},
		{"termsOfUseUrl", want.TermsOfUseURL != nil, want.TermsOfUseURL},
		{"privacyPolicyUrl", want.PrivacyPolicyURL != nil, want.PrivacyPolicyURL},
		{"agreeToTermsPolicy", want.AgreeToTermsPolicy != nil, want.AgreeToTermsPolicy},
		{"singleSignOnEnabled", want.SingleSignOnEnabled != nil, want.SingleSignOnEnabled},
		{"socialSignIn", want.SocialSignIn != nil, want.SocialSignIn},
		{"socialSignInConnectorTargets", want.SocialSignInConnectorTargets != nil, want.SocialSignInConnectorTargets},
		{"forgotPasswordMethods", want.ForgotPasswordMethods != nil, want.ForgotPasswordMethods},
		{"passwordPolicy", want.PasswordPolicy != nil, want.PasswordPolicy},
		{"mfa", want.MFA != nil, want.MFA},
		{"trustedDevice", want.TrustedDevice != nil, want.TrustedDevice},
		{"passkeySignIn", want.PasskeySignIn != nil, want.PasskeySignIn},
		{"captchaPolicy", want.CaptchaPolicy != nil, want.CaptchaPolicy},
	} {
		if k.declared {
			cmp(k.field, k.want, raw[k.field], func() { patch[k.field] = kindkit.Overlay(raw[k.field], k.want) })
		}
	}
	return []plan.Op{{Kind: Name, Key: "default", Action: kindkit.Action(changes), Changes: changes, Payload: patch}}, nil
}

// Apply sends the PATCH of the changed keys.
func (Kind) Apply(ctx context.Context, env *engine.Env, op plan.Op) error {
	return kindkit.Send(ctx, env, op.Payload, nil, func(s, ct string, b *bytes.Reader) (*http.Request, error) {
		return mgmt.NewUpdateSignInExpRequestWithBody(s, &mgmt.UpdateSignInExpParams{}, ct, b)
	})
}
