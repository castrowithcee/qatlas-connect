package todoist

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// icons are the project icon names Todoist accepts.
var icons = strings.Fields("briefcase folder diagram headset microphone flag bullseye house heart airplane gift pin school_cap " +
	"lightbulb star command_prompt laptop envelope calendar person sofa cup_and_heat_waves paintpalette " +
	"broom sun_max moon beach_umbrella pizza checkmark_line_3 basketball face_smiling dog dollarsign " +
	"smartphone person_2 chart_line_uptrend_xyaxis_in_square laboratory_flask telescope book document " +
	"sparkles video paintbrush puzzlepiece_extension clock pills birthday_cake stethoscope apple")

var iconSchema = `{"type":"string","enum":["` + strings.Join(icons, `","`) + `"]}`

const (
	maxProjectOrderKey = 100
	orderKeySchema     = `{"type":"string","minLength":1,"maxLength":100,"pattern":"^[^\\x00-\\x1f\\x7f]+$"}`
)

// checkPlacing checks the icon and the ordering key of a new project; both may be omitted.
func checkPlacing(icon, orderKey string) error {
	if icon != "" && !slices.Contains(icons, icon) {
		return invalidRequest("icon is not a Todoist project icon name")
	}
	if orderKey != "" && !validText(orderKey, maxProjectOrderKey) {
		return invalidRequest("order_key must be 1 to 100 characters without control characters or padding")
	}
	return nil
}

var projectsCreate = changing(capability.EffectCreate, capability.IdempotencyNonIdempotent, descriptor("projects",
	"create", "Create a Todoist project",
	"Create one personal project, optionally below a personal parent project, on an explicit Todoist * account "+
		"connection; a project connection does not offer it, because the new project would lie outside its "+
		"projects. A repeated call creates a second project"+retryNote,
	[]string{"projects", "create"},
	`{"type":"object","properties":{"name":`+projectNameSchema+`,"parent_id":`+idSchema+`,`+projectFieldInput+`,`+
		`"icon":`+iconSchema+`,"order_key":`+orderKeySchema+`},`+
		`"required":["name"],"additionalProperties":false}`,
	json.RawMessage(projectSchema),
	append([]capability.Argument{
		{Name: "name", Description: "Project name, at most 120 characters on one line", Required: true},
		{Name: "parent_id", Description: "Personal project the new project becomes a subproject of"},
	}, append(append([]capability.Argument{}, projectFieldArguments...),
		capability.Argument{Name: "icon", Description: "Icon name such as lightbulb; the default icon when omitted"},
		capability.Argument{Name: "order_key", Description: "Ordering key among the sibling projects, at most 100 " +
			"characters; at the bottom when omitted"})...),
	projectFields,
	[]capability.Example{{Description: "Create a project",
		Arguments: json.RawMessage(`{"name":"Garden","color":"green","view_style":"board"}`)}}))

func prepareProjectsCreate(bound scope, arguments struct {
	ParentID string `json:"parent_id"`
	Icon     string `json:"icon"`
	OrderKey string `json:"order_key"`
	projectValues
}) (run, error) {
	const op = "create project"
	if arguments.Name == nil {
		return nil, invalidRequest("name is required")
	}
	if err := checkID("parent_id", arguments.ParentID); err != nil {
		return nil, err
	}
	if err := arguments.check(); err != nil {
		return nil, err
	}
	if err := checkPlacing(arguments.Icon, arguments.OrderKey); err != nil {
		return nil, err
	}
	if !bound.all && arguments.ParentID == "" {
		return nil, invalidRequest("name parent_id; a connection bound to a project tree creates subprojects only")
	}
	body := arguments.body()
	if arguments.Icon != "" {
		body["icon"] = arguments.Icon
	}
	if arguments.OrderKey != "" {
		body["order_key"] = arguments.OrderKey
	}
	return func(ctx context.Context, c *Client) (any, error) {
		if arguments.ParentID != "" {
			// A new project joins a bound project only below a project tree: a bare project ID binds that
			// project alone, so a project created below it would be outside the connection.
			if !c.scope.all {
				member, err := c.treeMember(ctx, op, arguments.ParentID)
				if err != nil {
					return nil, err
				}
				if !member {
					return nil, outsideScope("project")
				}
			}
			if _, err := c.personalProject(ctx, op, arguments.ParentID); err != nil {
				return nil, err
			}
			body["parent_id"] = arguments.ParentID
		}
		var raw rawProject
		if err := c.change(ctx, op, http.MethodPost, "/projects", body, &raw); err != nil {
			return nil, err
		}
		return c.changedProject(ctx, op, raw, "")
	}, nil
}
