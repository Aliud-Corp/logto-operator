package emailtemplates

import (
	"testing"

	"github.com/Aliud-Corp/logto-operator/api/v1alpha1"
	"github.com/Aliud-Corp/logto-operator/internal/logto/contract"
)

func TestTheWireBodiesAreValidForTheWholeWindow(t *testing.T) {
	d := v1alpha1.LocalizedEmailTemplate{LanguageTag: "fr", TemplateType: "SignIn", Subject: "s", ContentType: "text/html", Content: v1alpha1.TextSource{Value: "c"}}
	p, err := contract.Request("ReplaceEmailTemplates", wanted(d, nil))
	if err != nil {
		t.Fatal(err)
	}
	for v, problems := range p {
		t.Errorf("ReplaceEmailTemplates is invalid for Logto %s: %v", v, problems)
	}
	p, err = contract.ResponseFields("ListEmailTemplates", 200, wanted(d, nil).Templates)
	if err != nil {
		t.Fatal(err)
	}
	for v, problems := range p {
		t.Errorf("ListEmailTemplates response fields are invalid for Logto %s: %v", v, problems)
	}
}
