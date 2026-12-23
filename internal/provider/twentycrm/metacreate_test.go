package twentycrm

import (
	"strings"
	"testing"
)

const (
	metaObjectArgs = `"name_singular":"deal","name_plural":"deals","label_singular":"Deal","label_plural":"Deals"`
	metaFieldArgs  = `"object_id":"` + metaObjID + `","type":"NUMBER","name":"stage","label":"Stage"`
)

func TestMetaCreateSendsEveryNewArgument(t *testing.T) {
	object := metaObjectBody(metaObjID, true, false)
	field := metaFieldBody("NUMBER", true, false)
	tests := map[string]struct {
		field      bool
		args, want string
	}{
		"object icon":       {false, `"icon":"IconBolt"`, `"icon":"IconBolt"`},
		"object color":      {false, `"color":"blue"`, `"color":"blue"`},
		"object shortcut":   {false, `"shortcut":"D"`, `"shortcut":"D"`},
		"object name field": {false, `"skip_name_field":true`, `"skipNameField":true`},
		"object label sync": {false, `"is_label_synced_with_name":false`, `"isLabelSyncedWithName":false`},
		"field icon":        {true, `"icon":"IconBolt"`, `"icon":"IconBolt"`},
		"field default":     {true, `"default_value":5`, `"defaultValue":5`},
		"field text":        {true, `"default_value":"'new'"`, `"defaultValue":"'new'"`},
		"field settings":    {true, `"settings":{"type":"percentage","decimals":2}`, `"settings":{"type":"percentage","decimals":2}`},
		"field unique":      {true, `"is_unique":true`, `"isUnique":true`},
		"field searchable":  {true, `"is_searchable":true`, `"isSearchable":true`},
		"field label sync":  {true, `"is_label_synced_with_name":true`, `"isLabelSyncedWithName":true`},
		"field audit log":   {true, `"is_audit_logged":false`, `"isAuditLogged":false`},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			handler, args, answer := invokeMetaObjectsCreate, metaObjectArgs, object
			if test.field {
				handler, args, answer = invokeMetaFieldsCreate, metaFieldArgs, field
			}
			calls := serveMetaWrite(t, nil, metaAnswer(answer))
			if _, err := runMetaWrite(handler, "{"+args+","+test.args+"}"); err != nil {
				t.Fatal(err)
			}
			sent := metaWrites(calls)
			if len(sent) != 1 || !strings.Contains(sent[0].Body, test.want) {
				t.Errorf("writes = %+v, want %s", sent, test.want)
			}
		})
	}
}

func TestMetaCreateWithoutNewArgumentsSendsTheSameBody(t *testing.T) {
	calls := serveMetaWrite(t, nil, metaAnswer(metaObjectBody(metaObjID, true, false)))
	if _, err := runMetaWrite(invokeMetaObjectsCreate, "{"+metaObjectArgs+"}"); err != nil {
		t.Fatal(err)
	}
	want := `{"labelPlural":"Deals","labelSingular":"Deal","namePlural":"deals","nameSingular":"deal"}`
	if sent := metaWrites(calls); len(sent) != 1 || sent[0].Body != want {
		t.Errorf("object writes = %+v", sent)
	}
	calls = serveMetaWrite(t, nil, metaAnswer(metaFieldBody("NUMBER", true, false)))
	if _, err := runMetaWrite(invokeMetaFieldsCreate, "{"+metaFieldArgs+"}"); err != nil {
		t.Fatal(err)
	}
	want = `{"label":"Stage","name":"stage","objectMetadataId":"` + metaObjID + `","type":"NUMBER"}`
	if sent := metaWrites(calls); len(sent) != 1 || sent[0].Body != want {
		t.Errorf("field writes = %+v", sent)
	}
}

func TestMetaCreateRefusesBadNewArgumentsBeforeAnyRequest(t *testing.T) {
	relation := `"object_id":"` + metaObjID + `","type":"RELATION","name":"owner","label":"Owner",` +
		`"target_object_id":"` + metaObjID + `","relation_type":"MANY_TO_ONE","target_label":"Owned"`
	object, field := "{"+metaObjectArgs+",", "{"+metaFieldArgs+","
	for name, test := range map[string]struct {
		update bool
		kind   string
		args   string
	}{
		"object icon":          {false, "object", object + `"icon":"bolt"}`},
		"object color":         {false, "object", object + `"color":"black"}`},
		"object shortcut":      {false, "object", object + `"shortcut":" "}`},
		"object field option":  {false, "object", object + `"is_unique":true}`},
		"field icon":           {false, "field", field + `"icon":"bolt"}`},
		"field null default":   {false, "field", field + `"default_value":null}`},
		"field huge default":   {false, "field", field + `"default_value":"` + strings.Repeat("x", metaJSONMax) + `"}`},
		"field settings list":  {false, "field", field + `"settings":[1]}`},
		"field object option":  {false, "field", field + `"color":"blue"}`},
		"relation default":     {false, "field", "{" + relation + `,"default_value":1}`},
		"relation settings":    {false, "field", "{" + relation + `,"settings":{}}`},
		"object update create": {true, "object", `{"id":"` + metaObjID + `","icon":"IconBolt"}`},
		"field update create":  {true, "field", `{"id":"` + metaFieldID + `","default_value":1}`},
	} {
		t.Run(name, func(t *testing.T) {
			handler := invokeMetaObjectsCreate
			switch {
			case test.update && test.kind == "object":
				handler = invokeMetaObjectsUpdate
			case test.update:
				handler = invokeMetaFieldsUpdate
			case test.kind == "field":
				handler = invokeMetaFieldsCreate
			}
			calls := serveMetaWrite(t, nil, metaAnswer(`{}`))
			_, err := runMetaWrite(handler, test.args)
			if !asInvalidOK(err) {
				t.Errorf("err = %v, want invalid-request", err)
			}
			if len(*calls) != 0 {
				t.Errorf("calls = %+v", *calls)
			}
		})
	}
}

func TestMetaFieldsCreateNamesArgumentsAnOlderTwentyIgnored(t *testing.T) {
	for argument, member := range map[string]string{"is_searchable": "isSearchable", "is_audit_logged": "isAuditLogged"} {
		for name, test := range map[string]struct {
			answer  string
			ignored bool
		}{
			"missing": {metaFieldBody("NUMBER", true, false), true},
			"present": {strings.TrimSuffix(metaFieldBody("NUMBER", true, false), "}") + `,"` + member + `":null}`, false},
		} {
			t.Run(argument+" "+name, func(t *testing.T) {
				calls := serveMetaWrite(t, nil, metaAnswer(test.answer))
				out, err := runMetaWrite(invokeMetaFieldsCreate, "{"+metaFieldArgs+`,"`+argument+`":true}`)
				if err != nil || len(*calls) != 1 {
					t.Fatalf("err = %v, calls = %+v", err, *calls)
				}
				if strings.Contains(out, `"ignored":["`+argument+`"]`) != test.ignored ||
					strings.Contains(out, "ignored") != test.ignored {
					t.Errorf("result = %s", out)
				}
			})
		}
	}
}
