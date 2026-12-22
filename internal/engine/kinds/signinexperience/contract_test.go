package signinexperience

import (
	"testing"

	"github.com/Aliud-Corp/logto-operator/api/v1alpha1"
	"github.com/Aliud-Corp/logto-operator/internal/logto/contract"
)

func requireValid(t *testing.T, what string, p contract.Problems, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	for v, problems := range p {
		t.Errorf("%s is invalid for Logto %s: %v", what, v, problems)
	}
}

func TestTheWireBodiesAreValidForTheWholeWindow(t *testing.T) {
	yes := true
	full := &v1alpha1.SignInExperience{
		Color:        &v1alpha1.Color{PrimaryColor: "#101418"},
		LanguageInfo: &v1alpha1.LanguageInfo{FallbackLanguage: "fr"},
		Branding:     &v1alpha1.Branding{LogoURL: &v1alpha1.TextSource{Value: "data:image/svg+xml;base64,PHN2Zy8+"}, DarkFavicon: &v1alpha1.TextSource{Value: "https://x.test/f.svg"}},
		CustomCSS:    &v1alpha1.TextSource{Value: ".x{}"},
		SignUp:       &v1alpha1.SignUp{Identifiers: []string{"email"}, Password: true, Verify: true, SecondaryIdentifiers: &[]v1alpha1.SecondaryIdentifier{{Identifier: "username"}}},
		SignIn: &v1alpha1.SignIn{Methods: []v1alpha1.SignInMethod{
			{Identifier: "email", Password: true, VerificationCode: true, IsPasswordPrimary: true},
		}},
		UnknownSessionRedirectURL: "https://app.example.test",
		SignInMode:                "SignIn", SignUpProfileFields: &[]string{"name"},
		TermsOfUseURL: "https://x.test/t", PrivacyPolicyURL: "https://x.test/p", AgreeToTermsPolicy: "Manual",
		SingleSignOnEnabled: &yes, SocialSignIn: &v1alpha1.SocialSignIn{AutomaticAccountLinking: &yes, SkipRequiredIdentifiers: &yes},
		SocialSignInConnectorTargets: &[]string{"google"}, ForgotPasswordMethods: &[]v1alpha1.ForgotPasswordMethod{"EmailVerificationCode"},
		PasswordPolicy: &v1alpha1.PasswordPolicy{
			Length: &v1alpha1.PasswordLength{Min: 12}, CharacterTypes: &v1alpha1.PasswordCharacterTypes{Min: 1}, Rejects: &v1alpha1.PasswordRejects{Pwned: &yes},
		},
		MFA:           &v1alpha1.MFA{Factors: []v1alpha1.MFAFactor{"Totp"}, Policy: "PromptAtSignInAndSignUp", OrganizationRequiredMFAPolicy: "Mandatory"},
		TrustedDevice: &v1alpha1.TrustedDevice{Enabled: true, DurationDays: 30},
		PasskeySignIn: &v1alpha1.PasskeySignIn{Enabled: true, ShowPasskeyButton: &yes, AllowAutofill: &yes},
		CaptchaPolicy: &v1alpha1.CaptchaPolicy{Enabled: true},
	}
	have := wireSIE{Color: &color{DarkPrimaryColor: "#8C6CFF"}}
	p, err := contract.Request("UpdateSignInExp", desired(full, have))
	requireValid(t, "UpdateSignInExp (every managed key)", p, err)
	p, err = contract.Request("UpdateSignInExp", desired(&v1alpha1.SignInExperience{Color: &v1alpha1.Color{PrimaryColor: "#101418"}}, wireSIE{}))
	requireValid(t, "UpdateSignInExp (colour only, nothing observed)", p, err)
}

func TestTheDecodedFieldsExistInEveryVersion(t *testing.T) {
	p, err := contract.ResponseFields("GetSignInExp", 200, map[string]any{
		"color":        map[string]any{"primaryColor": "#6139F6", "isDarkModeEnabled": false, "darkPrimaryColor": "#8C6CFF"},
		"languageInfo": map[string]any{"autoDetect": true, "fallbackLanguage": "en"},
		"branding":     map[string]any{"logoUrl": "https://x.test/l.svg", "darkLogoUrl": "https://x.test/d.svg", "favicon": "https://x.test/f.ico"},
		"customCss":    nil,
		"signUp":       map[string]any{"identifiers": []any{"username"}, "password": true, "verify": false},
		"signIn": map[string]any{"methods": []any{map[string]any{
			"identifier": "username", "password": true, "verificationCode": false, "isPasswordPrimary": true,
		}}},
		"unknownSessionRedirectUrl": nil,
		"signInMode":                "SignIn", "signUpProfileFields": []any{map[string]any{"name": "name"}},
		"termsOfUseUrl": nil, "privacyPolicyUrl": nil, "agreeToTermsPolicy": "Automatic", "singleSignOnEnabled": true,
		"socialSignIn": map[string]any{}, "socialSignInConnectorTargets": []any{"google"}, "forgotPasswordMethods": []any{},
		"passwordPolicy": map[string]any{"length": map[string]any{"min": 12, "max": 256}}, "mfa": map[string]any{"factors": []any{"Totp"}, "policy": "NoPrompt"},
		"trustedDevice": map[string]any{"enabled": true, "durationDays": 30}, "passkeySignIn": map[string]any{"enabled": true}, "captchaPolicy": map[string]any{"enabled": true},
	})
	requireValid(t, "GetSignInExp response fields", p, err)
}
