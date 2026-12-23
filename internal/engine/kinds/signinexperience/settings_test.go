package signinexperience_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/logto/client"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

const google = `    google:
      id: google
      connectorId: google-universal
      google: {clientId: {value: cid}, clientSecret: {valueFrom: {env: TEST_GOOGLE_SECRET}}, scope: openid profile email}
`

const provider = `  customProfileFields:
    name: {name: name, type: Text, label: Name, required: true}
  captchaProvider:
    cap: {endpoint: https://cap.example.test, siteKey: {value: site}, secretKey: {valueFrom: {env: TEST_CAP_SECRET}}}
`

const settings = `    signInMode: SignIn
    signUpProfileFields: [name]
    termsOfUseUrl: https://example.test/terms
    privacyPolicyUrl: https://example.test/privacy
    agreeToTermsPolicy: ManualRegistrationOnly
    singleSignOnEnabled: true
    socialSignIn: {automaticAccountLinking: true}
    socialSignInConnectorTargets: [google]
    forgotPasswordMethods: [EmailVerificationCode]
    passwordPolicy: {length: {min: 12}, characterTypes: {min: 2}, rejects: {userInfo: false}}
    mfa: {factors: [Totp, WebAuthn, BackupCode], policy: PromptAtSignInAndSignUp, organizationRequiredMfaPolicy: Mandatory}
    trustedDevice: {enabled: true, durationDays: 30}
    passkeySignIn: {enabled: true, showPasskeyButton: true, allowAutofill: true}
    captchaPolicy: {enabled: true}
`

const everything = smtp + google + provider + sie + settings

func setSecrets(t *testing.T) {
	t.Helper()
	t.Setenv("TEST_SMTP_PASS", "pass-value")
	t.Setenv("TEST_GOOGLE_SECRET", "google-value")
	t.Setenv("TEST_CAP_SECRET", "cap-value")
}

func patch(t *testing.T, c *client.Client, body string) {
	t.Helper()
	req, err := mgmt.NewUpdateSignInExpRequestWithBody(c.Endpoint(), &mgmt.UpdateSignInExpParams{}, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Do(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
}

func TestEverySettingIsAppliedAndAReplayWritesNothing(t *testing.T) {
	setSecrets(t)
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, everything), kinds...)
	got := fake.SignInExperience()
	for key, want := range map[string]string{
		"signInMode":                   `"SignIn"`,
		"signUpProfileFields":          `[{"name":"name"}]`,
		"termsOfUseUrl":                `"https://example.test/terms"`,
		"privacyPolicyUrl":             `"https://example.test/privacy"`,
		"agreeToTermsPolicy":           `"ManualRegistrationOnly"`,
		"singleSignOnEnabled":          `true`,
		"socialSignIn":                 `{"automaticAccountLinking":true}`,
		"socialSignInConnectorTargets": `["google"]`,
		"forgotPasswordMethods":        `["EmailVerificationCode"]`,
		// The parts left out are Logto's own defaults: it only accepts a part whole.
		"passwordPolicy": `{"characterTypes":{"min":2},"length":{"max":256,"min":12},"rejects":{"pwned":true,"repetitionAndSequence":true,"userInfo":false,"words":[]}}`,
		"mfa":            `{"factors":["Totp","WebAuthn","BackupCode"],"organizationRequiredMfaPolicy":"Mandatory","policy":"PromptAtSignInAndSignUp"}`,
		"trustedDevice":  `{"durationDays":30,"enabled":true}`,
		"passkeySignIn":  `{"allowAutofill":true,"enabled":true,"showPasskeyButton":true}`,
		"captchaPolicy":  `{"enabled":true}`,
	} {
		if s := kindtest.JSON(got[key]); s != want {
			t.Errorf("%s = %s, want %s", key, s, want)
		}
	}
	writes := fake.Writes()
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, everything), kinds...))
	if fake.Writes() != writes {
		t.Fatalf("the replay wrote %d times", fake.Writes()-writes)
	}
}

// What an application writes at run time in the sign-in experience (a blocklist of e-mail domains) and what an
// operator set in the console beside a declared part are neither drift nor overwritten.
func TestWhatTheDocumentLeavesOutSurvives(t *testing.T) {
	setSecrets(t)
	fake, c := kindtest.Fake(t)
	patch(t, c, `{"emailBlocklistPolicy":{"customBlocklist":["@corp.example.test"]},`+
		`"passwordPolicy":{"length":{"min":8,"max":100},"rejects":{"pwned":false,"repetitionAndSequence":true,"userInfo":true,"words":["example"]}},`+
		`"trustedDevice":{"enabled":false,"durationDays":7}}`)
	doc := strings.Replace(everything, "{enabled: true, durationDays: 30}", "{enabled: true}", 1)
	kindtest.Apply(t, c, kindtest.Spec(t, doc), kinds...)
	got := fake.SignInExperience()
	for key, want := range map[string]string{
		"emailBlocklistPolicy": `{"customBlocklist":["@corp.example.test"]}`,
		"passwordPolicy":       `{"characterTypes":{"min":2},"length":{"max":100,"min":12},"rejects":{"pwned":false,"repetitionAndSequence":true,"userInfo":false,"words":["example"]}}`,
		"trustedDevice":        `{"durationDays":7,"enabled":true}`,
	} {
		if s := kindtest.JSON(got[key]); s != want {
			t.Errorf("%s = %s, want %s", key, s, want)
		}
	}
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, doc), kinds...))
}

func TestAnEmptyListClearsWhatLogtoHolds(t *testing.T) {
	setSecrets(t)
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, everything), kinds...)
	doc := strings.NewReplacer("signUpProfileFields: [name]", "signUpProfileFields: []",
		"socialSignInConnectorTargets: [google]", "socialSignInConnectorTargets: []",
		"forgotPasswordMethods: [EmailVerificationCode]", "forgotPasswordMethods: []").Replace(everything)
	kindtest.Apply(t, c, kindtest.Spec(t, doc), kinds...)
	got := fake.SignInExperience()
	for _, key := range []string{"signUpProfileFields", "socialSignInConnectorTargets", "forgotPasswordMethods"} {
		if s := kindtest.JSON(got[key]); s != "[]" {
			t.Errorf("%s = %s, want []", key, s)
		}
	}
}

// Logto drops an unknown target or field without an error, and turns on a CAPTCHA nobody serves: the plan refuses.
func TestAReferenceToNothingIsRefusedBeforeAnyWrite(t *testing.T) {
	setSecrets(t)
	const head = "  signInExperience:\n    "
	for doc, want := range map[string]string{
		head + "socialSignInConnectorTargets: [google]\n":                                                       `socialSignInConnectorTargets[0]: no social connector has the target "google"`,
		head + "signUpProfileFields: [name]\n":                                                                  `signUpProfileFields[0]: no profile field is named "name"`,
		head + "captchaPolicy: {enabled: true}\n":                                                               "captchaPolicy: Logto has no CAPTCHA provider",
		head + "forgotPasswordMethods: [EmailVerificationCode]\n":                                               "forgotPasswordMethods: EmailVerificationCode needs an e-mail connector",
		head + "signUp: {identifiers: [username], secondaryIdentifiers: [{identifier: email, verify: true}]}\n": "signUp.secondaryIdentifiers[0]: an e-mail identifier with verify needs an e-mail connector",
	} {
		fake, c := kindtest.Fake(t)
		_, err := kindtest.Plan(c, kindtest.Spec(t, doc), kinds...)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
		if fake.Writes() != 0 {
			t.Errorf("%d writes before the refusal", fake.Writes())
		}
	}
}

// A reference may also name what Logto already holds and the document does not declare.
func TestAReferenceToWhatLogtoHoldsIsAccepted(t *testing.T) {
	setSecrets(t)
	_, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, everything), kinds...)
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, sie+settings), kinds...))
}
