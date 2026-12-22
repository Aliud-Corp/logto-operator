package applications

import (
	"bytes"
	"context"
	"net/http"
	"strconv"

	"github.com/Aliud-Corp/logto-operator/api/v1alpha1"
	"github.com/Aliud-Corp/logto-operator/internal/engine"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/kindkit"
	"github.com/Aliud-Corp/logto-operator/internal/engine/kinds/roles"
	"github.com/Aliud-Corp/logto-operator/internal/engine/plan"
	"github.com/Aliud-Corp/logto-operator/internal/logto/capability"
	"github.com/Aliud-Corp/logto-operator/internal/logto/mgmt"
)

// accessRules are the rules of an application's access control. Logto's PUT takes the four lists whole: the ones the
// kind does not manage are sent back as Logto holds them.
type accessRules struct {
	UserIDs               []string `json:"userIds"`
	UserRoleIDs           []string `json:"userRoleIds"`
	OrganizationIDs       []string `json:"organizationIds"`
	OrganizationRoleRules []any    `json:"organizationRoleRules"`
}

type accessSwitch struct {
	Enabled bool `json:"appLevelAccessControlEnabled"`
}

type accessChange struct {
	toggle *bool         // the switch, when it changes
	rules  *accessRules  // the rules as held, when the roles change
	roles  []roles.Grant // the declared roles
}

func accessControlNeeds(d *v1alpha1.AccessControl, where string) ([]capability.Need, error) {
	needs := []capability.Need{{OperationID: "GetApplicationAccessControl", Where: where}}
	need, err := kindkit.Need("UpdateApplication", where, accessSwitch{})
	if err != nil {
		return nil, err
	}
	needs = append(needs, need)
	if d.Roles != nil {
		need, err := kindkit.Need("ReplaceApplicationAccessControl", where, accessRules{})
		if err != nil {
			return nil, err
		}
		needs = append(needs, need)
	}
	return needs, nil
}

// planAccessControl diffs the declared access control with the one of have, an application without id when this run
// creates it.
func planAccessControl(ctx context.Context, env *engine.Env, path string, d v1alpha1.Application, have wireApp, held map[string]roles.Held) (accessChange, []plan.Change, error) {
	ac := d.AccessControl
	if ac == nil {
		return accessChange{}, nil, nil
	}
	var c accessChange
	var changes []plan.Change
	if ac.Roles != nil {
		want, err := roles.Resolve(env, path+".accessControl", *ac.Roles, held, "User")
		if err != nil {
			return c, nil, err
		}
		rules := accessRules{UserIDs: []string{}, UserRoleIDs: []string{}, OrganizationIDs: []string{}, OrganizationRoleRules: []any{}}
		if have.ID != "" {
			req, err := mgmt.NewGetApplicationAccessControlRequest(env.Client.Endpoint(), have.ID)
			if err != nil {
				return c, nil, err
			}
			if err := env.Client.Do(ctx, req, &rules); err != nil {
				return c, nil, err
			}
		}
		names := map[string]string{}
		for name, r := range held {
			names[r.ID] = name
		}
		from, to := []string{}, []string{}
		for _, id := range rules.UserRoleIDs {
			if n, ok := names[id]; ok {
				id = n
			}
			from = append(from, id)
		}
		for _, g := range want {
			to = append(to, g.Name)
		}
		if !plan.SameSet(from, to) {
			c.rules, c.roles = &rules, want
			changes = append(changes, plan.Change{Field: "accessControl.roles", From: plan.List(from), To: plan.List(to)})
		}
	}
	if have.Restricted != ac.Enabled {
		enabled := ac.Enabled
		c.toggle = &enabled
		changes = append(changes, plan.Change{Field: "accessControl.enabled", From: strconv.FormatBool(have.Restricted), To: strconv.FormatBool(enabled)})
	}
	return c, changes, nil
}

// applyAccessControl writes the rules before turning the control on, and after turning it off: Logto refuses an enabled
// control without a rule, in both orders (422).
func applyAccessControl(ctx context.Context, env *engine.Env, id string, c accessChange) error {
	toggle := func(when bool) error {
		if c.toggle == nil || *c.toggle != when {
			return nil
		}
		return kindkit.Send(ctx, env, accessSwitch{Enabled: when}, nil, func(s, ct string, b *bytes.Reader) (*http.Request, error) {
			return mgmt.NewUpdateApplicationRequestWithBody(s, id, ct, b)
		})
	}
	if err := toggle(false); err != nil {
		return err
	}
	if c.rules != nil {
		ids, err := roles.IDs(env, c.roles)
		if err != nil {
			return err
		}
		c.rules.UserRoleIDs = ids
		if err := kindkit.Send(ctx, env, c.rules, nil, func(s, ct string, b *bytes.Reader) (*http.Request, error) {
			return mgmt.NewReplaceApplicationAccessControlRequestWithBody(s, id, ct, b)
		}); err != nil {
			return err
		}
	}
	return toggle(true)
}
