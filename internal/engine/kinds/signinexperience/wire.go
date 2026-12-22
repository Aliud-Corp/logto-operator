package signinexperience

import "github.com/Aliud-Corp/logto-operator/api/v1alpha1"

// The kind's own wire types. Logto's PATCH requires color, languageInfo, signUp and each sign-in method whole (read
// in the spec), which is why their fields carry no omitempty.

type color struct {
	PrimaryColor      string `json:"primaryColor"`
	IsDarkModeEnabled bool   `json:"isDarkModeEnabled"`
	DarkPrimaryColor  string `json:"darkPrimaryColor"`
}

type languageInfo struct {
	AutoDetect       bool   `json:"autoDetect"`
	FallbackLanguage string `json:"fallbackLanguage"`
}

type branding struct {
	LogoURL     string `json:"logoUrl,omitempty"`
	DarkLogoURL string `json:"darkLogoUrl,omitempty"`
	Favicon     string `json:"favicon,omitempty"`
	DarkFavicon string `json:"darkFavicon,omitempty"`
}

type signUp struct {
	Identifiers []string `json:"identifiers"`
	Password    bool     `json:"password"`
	Verify      bool     `json:"verify"`
	// nil: not declared, left as Logto has it.
	SecondaryIdentifiers *[]secondaryIdentifier `json:"secondaryIdentifiers,omitempty"`
}

type secondaryIdentifier struct {
	Identifier string `json:"identifier"`
	Verify     bool   `json:"verify"`
}

type socialSignIn struct {
	AutomaticAccountLinking *bool `json:"automaticAccountLinking,omitempty"`
	SkipRequiredIdentifiers *bool `json:"skipRequiredIdentifiers,omitempty"`
}

// passwordPolicy: each part is sent whole (Logto's spec requires every field of a part it is given).
type passwordPolicy struct {
	Length         *passwordLength         `json:"length,omitempty"`
	CharacterTypes *passwordCharacterTypes `json:"characterTypes,omitempty"`
	Rejects        *passwordRejects        `json:"rejects,omitempty"`
}

type passwordLength struct {
	Min int32 `json:"min"`
	Max int32 `json:"max"`
}

type passwordCharacterTypes struct {
	Min int32 `json:"min"`
}

type passwordRejects struct {
	Pwned                 bool     `json:"pwned"`
	RepetitionAndSequence bool     `json:"repetitionAndSequence"`
	UserInfo              bool     `json:"userInfo"`
	Words                 []string `json:"words"`
}

type mfa struct {
	Factors                       []v1alpha1.MFAFactor `json:"factors"`
	Policy                        string               `json:"policy"`
	OrganizationRequiredMFAPolicy string               `json:"organizationRequiredMfaPolicy,omitempty"`
}

type trustedDevice struct {
	Enabled      bool  `json:"enabled"`
	DurationDays int32 `json:"durationDays,omitempty"`
}

type passkeySignIn struct {
	Enabled           bool  `json:"enabled"`
	ShowPasskeyButton *bool `json:"showPasskeyButton,omitempty"`
	AllowAutofill     *bool `json:"allowAutofill,omitempty"`
}

type captchaPolicy struct {
	Enabled bool `json:"enabled"`
}

type profileField struct {
	Name string `json:"name"`
}

type signInMethod struct {
	Identifier        string `json:"identifier"`
	Password          bool   `json:"password"`
	VerificationCode  bool   `json:"verificationCode"`
	IsPasswordPrimary bool   `json:"isPasswordPrimary"`
}

type signIn struct {
	Methods []signInMethod `json:"methods"`
}

// wireSIE is what the kind reads from GET /api/sign-in-exp, and also the desired value of the declared keys.
type wireSIE struct {
	Color                     *color        `json:"color,omitempty"`
	LanguageInfo              *languageInfo `json:"languageInfo,omitempty"`
	Branding                  *branding     `json:"branding,omitempty"`
	CustomCSS                 *string       `json:"customCss,omitempty"`
	SignUp                    *signUp       `json:"signUp,omitempty"`
	SignIn                    *signIn       `json:"signIn,omitempty"`
	UnknownSessionRedirectURL *string       `json:"unknownSessionRedirectUrl,omitempty"`

	SignInMode                   *string                          `json:"signInMode,omitempty"`
	SignUpProfileFields          *[]profileField                  `json:"signUpProfileFields,omitempty"`
	TermsOfUseURL                *string                          `json:"termsOfUseUrl,omitempty"`
	PrivacyPolicyURL             *string                          `json:"privacyPolicyUrl,omitempty"`
	AgreeToTermsPolicy           *string                          `json:"agreeToTermsPolicy,omitempty"`
	SingleSignOnEnabled          *bool                            `json:"singleSignOnEnabled,omitempty"`
	SocialSignIn                 *socialSignIn                    `json:"socialSignIn,omitempty"`
	SocialSignInConnectorTargets *[]string                        `json:"socialSignInConnectorTargets,omitempty"`
	ForgotPasswordMethods        *[]v1alpha1.ForgotPasswordMethod `json:"forgotPasswordMethods,omitempty"`
	PasswordPolicy               *passwordPolicy                  `json:"passwordPolicy,omitempty"`
	MFA                          *mfa                             `json:"mfa,omitempty"`
	TrustedDevice                *trustedDevice                   `json:"trustedDevice,omitempty"`
	PasskeySignIn                *passkeySignIn                   `json:"passkeySignIn,omitempty"`
	CaptchaPolicy                *captchaPolicy                   `json:"captchaPolicy,omitempty"`
}

// desired builds the declared keys, the parts the document leaves out taken from what Logto holds.
func desired(d *v1alpha1.SignInExperience, have wireSIE) wireSIE {
	var w wireSIE
	if d.Color != nil {
		c := color{PrimaryColor: d.Color.PrimaryColor, IsDarkModeEnabled: d.Color.IsDarkModeEnabled, DarkPrimaryColor: d.Color.DarkPrimaryColor}
		if c.DarkPrimaryColor == "" {
			c.DarkPrimaryColor = c.PrimaryColor
			if have.Color != nil {
				c.DarkPrimaryColor = have.Color.DarkPrimaryColor
			}
		}
		w.Color = &c
	}
	if d.LanguageInfo != nil {
		l := languageInfo{AutoDetect: d.LanguageInfo.AutoDetect, FallbackLanguage: d.LanguageInfo.FallbackLanguage}
		if l.FallbackLanguage == "" {
			l.FallbackLanguage = "en"
			if have.LanguageInfo != nil {
				l.FallbackLanguage = have.LanguageInfo.FallbackLanguage
			}
		}
		w.LanguageInfo = &l
	}
	if b := d.Branding; b != nil {
		w.Branding = &branding{LogoURL: text(b.LogoURL), DarkLogoURL: text(b.DarkLogoURL), Favicon: text(b.Favicon), DarkFavicon: text(b.DarkFavicon)}
	}
	if d.CustomCSS != nil {
		css := d.CustomCSS.Value
		w.CustomCSS = &css
	}
	if su := d.SignUp; su != nil {
		w.SignUp = &signUp{Identifiers: append([]string{}, su.Identifiers...), Password: su.Password, Verify: su.Verify}
		if su.SecondaryIdentifiers != nil {
			list := []secondaryIdentifier{}
			for _, i := range *su.SecondaryIdentifiers {
				list = append(list, secondaryIdentifier{Identifier: i.Identifier, Verify: i.Verify})
			}
			w.SignUp.SecondaryIdentifiers = &list
		}
	}
	if si := d.SignIn; si != nil {
		w.SignIn = &signIn{Methods: []signInMethod{}}
		for _, m := range si.Methods {
			w.SignIn.Methods = append(w.SignIn.Methods, signInMethod{
				Identifier: m.Identifier, Password: m.Password, VerificationCode: m.VerificationCode, IsPasswordPrimary: m.IsPasswordPrimary,
			})
		}
	}
	if d.UnknownSessionRedirectURL != "" {
		u := d.UnknownSessionRedirectURL
		w.UnknownSessionRedirectURL = &u
	}
	w.SignInMode = declared(d.SignInMode)
	w.TermsOfUseURL = declared(d.TermsOfUseURL)
	w.PrivacyPolicyURL = declared(d.PrivacyPolicyURL)
	w.AgreeToTermsPolicy = declared(d.AgreeToTermsPolicy)
	w.SingleSignOnEnabled = d.SingleSignOnEnabled
	w.SocialSignInConnectorTargets = d.SocialSignInConnectorTargets
	w.ForgotPasswordMethods = d.ForgotPasswordMethods
	if d.SignUpProfileFields != nil {
		list := []profileField{}
		for _, name := range *d.SignUpProfileFields {
			list = append(list, profileField{Name: name})
		}
		w.SignUpProfileFields = &list
	}
	if s := d.SocialSignIn; s != nil {
		w.SocialSignIn = &socialSignIn{AutomaticAccountLinking: s.AutomaticAccountLinking, SkipRequiredIdentifiers: s.SkipRequiredIdentifiers}
	}
	if p := d.PasswordPolicy; p != nil {
		w.PasswordPolicy = desiredPasswordPolicy(p, have.PasswordPolicy)
	}
	if m := d.MFA; m != nil {
		w.MFA = &mfa{Factors: append([]v1alpha1.MFAFactor{}, m.Factors...), Policy: m.Policy, OrganizationRequiredMFAPolicy: m.OrganizationRequiredMFAPolicy}
	}
	if t := d.TrustedDevice; t != nil {
		w.TrustedDevice = &trustedDevice{Enabled: t.Enabled, DurationDays: t.DurationDays}
	}
	if p := d.PasskeySignIn; p != nil {
		w.PasskeySignIn = &passkeySignIn{Enabled: p.Enabled, ShowPasskeyButton: p.ShowPasskeyButton, AllowAutofill: p.AllowAutofill}
	}
	if c := d.CaptchaPolicy; c != nil {
		w.CaptchaPolicy = &captchaPolicy{Enabled: c.Enabled}
	}
	return w
}

// desiredPasswordPolicy completes each declared part from what Logto holds, else from Logto's own defaults (read in
// its spec): the policy of a new Logto is empty, and a part is only accepted whole.
func desiredPasswordPolicy(d *v1alpha1.PasswordPolicy, have *passwordPolicy) *passwordPolicy {
	if have == nil {
		have = &passwordPolicy{}
	}
	w := &passwordPolicy{}
	if l := d.Length; l != nil {
		w.Length = &passwordLength{Min: 8, Max: 256}
		if have.Length != nil {
			*w.Length = *have.Length
		}
		if l.Min != 0 {
			w.Length.Min = l.Min
		}
		if l.Max != 0 {
			w.Length.Max = l.Max
		}
	}
	if c := d.CharacterTypes; c != nil {
		w.CharacterTypes = &passwordCharacterTypes{Min: c.Min}
	}
	if r := d.Rejects; r != nil {
		w.Rejects = &passwordRejects{Pwned: true, RepetitionAndSequence: true, UserInfo: true}
		if have.Rejects != nil {
			*w.Rejects = *have.Rejects
		}
		set := func(to *bool, from *bool) {
			if from != nil {
				*to = *from
			}
		}
		set(&w.Rejects.Pwned, r.Pwned)
		set(&w.Rejects.RepetitionAndSequence, r.RepetitionAndSequence)
		set(&w.Rejects.UserInfo, r.UserInfo)
		if r.Words != nil {
			w.Rejects.Words = append([]string{}, *r.Words...)
		}
		if w.Rejects.Words == nil {
			w.Rejects.Words = []string{}
		}
	}
	return w
}

// declared is a scalar key of the document, nil when it leaves it out.
func declared(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func text(t *v1alpha1.TextSource) string {
	if t == nil {
		return ""
	}
	return t.Value
}
