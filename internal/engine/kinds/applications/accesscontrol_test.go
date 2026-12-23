package applications_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Aliud-Corp/logto-operator/internal/engine"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/applications"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindtest"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/resources"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/roles"
	"github.com/Aliud-Corp/logto-operator/internal/logto/client"
	"github.com/Aliud-Corp/logto-operator/internal/logto/logtofake"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

const restricted = `  roles:
    admin: {name: platform_admin, description: Administers, type: User}
  applications:
    admin:
      name: Example Admin
      type: SPA
      accessControl: {enabled: true, roles: [{name: platform_admin}]}
`

// onlyApplications is restricted without its roles.
var onlyApplications = "  applications:" + strings.SplitN(restricted, "  applications:", 2)[1]

var seededAdmin = logtofake.Application{ID: "admin", Name: "Example Admin", Type: "SPA"}

var withRoles = []engine.Kind{resources.Kind{}, roles.Kind{}, applications.Kind{}}

func putRules(t *testing.T, c *client.Client, id, body string) {
	t.Helper()
	req, err := mgmt.NewReplaceApplicationAccessControlRequestWithBody(c.Endpoint(), id, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Do(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
}

// The role, the application and its restriction are created in one run: the rule comes before the switch, which Logto
// refuses without one. Turning it off and removing the rule goes the other way round.
func TestAnApplicationIsRestrictedToARole(t *testing.T) {
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, restricted), withRoles...)
	app := fake.Applications()[0]
	id := app["id"].(string)
	if n := len(fake.AccessRules(id)["userRoleIds"].([]any)); app["appLevelAccessControlEnabled"] != true || n != 1 {
		t.Fatalf("enabled = %v, %d roles", app["appLevelAccessControlEnabled"], n)
	}
	writes := fake.Writes()
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, restricted), withRoles...))
	if fake.Writes() != writes {
		t.Fatalf("the replay wrote %d times", fake.Writes()-writes)
	}
	open := strings.Replace(restricted, "{enabled: true, roles: [{name: platform_admin}]}", "{enabled: false, roles: []}", 1)
	kindtest.Apply(t, c, kindtest.Spec(t, open), withRoles...)
	if n := len(fake.AccessRules(id)["userRoleIds"].([]any)); fake.Applications()[0]["appLevelAccessControlEnabled"] != false || n != 0 {
		t.Fatalf("the restriction is still there (%d roles)", n)
	}
}

func TestTheRulesTheDocumentDoesNotManageSurvive(t *testing.T) {
	fake, c := kindtest.Fake(t)
	fake.SeedApplication(seededAdmin)
	putRules(t, c, "admin", `{"userIds":["u1"],"userRoleIds":["gone"],"organizationIds":["o1"],"organizationRoleRules":[{"organizationId":"o1","organizationRoleIds":["r1"]}]}`)
	kindtest.Apply(t, c, kindtest.Spec(t, restricted), withRoles...)
	r := fake.AccessRules("admin")
	if kindtest.JSON(r["userIds"]) != `["u1"]` || kindtest.JSON(r["organizationIds"]) != `["o1"]` || len(r["organizationRoleRules"].([]any)) != 1 || kindtest.JSON(r["userRoleIds"]) == `["gone"]` {
		t.Fatalf("rules = %v", r)
	}
}

func TestAnUndeclaredAccessControlIsLeftAlone(t *testing.T) {
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, restricted), withRoles...)
	doc := strings.Replace(restricted, "      accessControl: {enabled: true, roles: [{name: platform_admin}]}\n", "", 1)
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, doc), withRoles...))
	if fake.Applications()[0]["appLevelAccessControlEnabled"] != true {
		t.Fatal("the restriction was lifted")
	}
}

// A role that lets people in is never pruned, even when Logto holds it and the document does not declare it.
func TestARoleOfAnAccessControlIsNotPruned(t *testing.T) {
	fake, c := kindtest.Fake(t)
	kindtest.Apply(t, c, kindtest.Spec(t, restricted), withRoles...)
	doc := "  prune: {roles: true}\n" + onlyApplications
	kindtest.Unchanged(t, kindtest.Apply(t, c, kindtest.Spec(t, doc), withRoles...))
	if fake.Applications()[0]["appLevelAccessControlEnabled"] != true {
		t.Fatal("the restriction was lifted")
	}
}

func TestAnUnknownRoleIsRefusedBeforeAnyWrite(t *testing.T) {
	fake, c := kindtest.Fake(t)
	_, err := kindtest.Plan(c, kindtest.Spec(t, onlyApplications), withRoles...)
	if err == nil || !strings.Contains(err.Error(), `accessControl.roles[0]: Logto has no User role named "platform_admin"`) {
		t.Fatalf("err = %v", err)
	}
	if fake.Writes() != 0 {
		t.Fatalf("%d writes", fake.Writes())
	}
}
