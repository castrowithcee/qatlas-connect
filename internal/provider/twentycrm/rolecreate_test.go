package twentycrm

import (
	"net/http"
	"testing"
)

func TestRolesCreateSendsTheNewArguments(t *testing.T) {
	for name, test := range map[string]struct {
		args, key string
		want      any
	}{
		"icon":    {`"icon":"IconLock"`, "icon", "IconLock"},
		"inboxes": {`"can_access_all_inbox_channels":false`, "canAccessAllInboxChannels", false},
	} {
		t.Run(name, func(t *testing.T) {
			calls := serveRoleWrite(t, freeRole, refBody("createOneRole"))
			if _, err := runRole(invokeRolesCreate, `{"label":"Reader",`+test.args+`}`); err != nil {
				t.Fatal(err)
			}
			assertRoleCall(t, calls, 1, 0, wantRoleCreate,
				map[string]any{"createRoleInput": map[string]any{"label": "Reader", test.key: test.want}})
		})
	}
}

func TestRolesRefuseBadNewArgumentsBeforeAnyRequest(t *testing.T) {
	refuse(t)
	for name, test := range map[string]struct {
		update bool
		args   string
	}{
		"bad icon":       {false, `{"label":"Reader","icon":"lock"}`},
		"update icon":    {true, `{"id":"` + roleID + `","icon":"IconLock"}`},
		"update inboxes": {true, `{"id":"` + roleID + `","label":"A","can_access_all_inbox_channels":true}`},
	} {
		handler := invokeRolesCreate
		if test.update {
			handler = invokeRolesUpdate
		}
		if _, err := runRole(handler, test.args); !asInvalidOK(err) {
			t.Errorf("%s: err = %v, want invalid-request", name, err)
		}
	}
}

func TestRolesCreateRejectedInputFieldIsNotRepeatedOrDropped(t *testing.T) {
	calls := serveRoleWrite(t, freeRole, func() (*http.Response, error) {
		return jsonResponse(http.StatusOK,
			`{"errors":[{"message":"Field \"canAccessAllInboxChannels\" is not defined by type \"CreateRoleInput\"."}]}`), nil
	})
	_, err := runRole(invokeRolesCreate, `{"label":"Reader","can_access_all_inbox_channels":true}`)
	if err == nil || len(*calls) != 1 {
		t.Errorf("err = %v, calls = %+v", err, *calls)
	}
}
