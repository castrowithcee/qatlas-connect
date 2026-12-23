package aws

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// Rules the SES API states for members of the create and update tools that the input schema does not carry.

func init() {
	registerGuard("ses-message-threading", checkSESMessageThreading)
	registerGuard("ses-attributes-schema", checkSESAttributesSchema)
	registerGuard("ses-import-validation", checkSESImportValidation)
}

// checkSESMessageThreading requires what a new set with message threading needs, and accepts only a rule set
// of the bound account in the region of the call.
func checkSESMessageThreading(b binding, region string, args map[string]any) error {
	options, _ := args["tracking_options"].(map[string]any)
	threading, ok := options["message_threading"].(map[string]any)
	if !ok {
		return nil
	}
	const path = "tracking_options.message_threading."
	status, ok := threading["status"].(string)
	if !ok {
		return &provider.InvalidRequestError{Message: path + "status is required"}
	}
	arn, set := threading["reply_rule_set_arn"].(string)
	if !set {
		if status == "ENABLED" {
			return &provider.InvalidRequestError{Message: path + "reply_rule_set_arn is required when status is ENABLED"}
		}
		return nil
	}
	name := path + "reply_rule_set_arn"
	if err := checkARNRegion(b, false, name, arn); err != nil {
		return err
	}
	_, arnRegion, _, _ := parseARN(arn)
	parts := strings.SplitN(arn, ":", 6)
	if arnRegion != region || parts[2] != "ses" || !strings.HasPrefix(parts[5], "mailmanager-rule-set/") {
		return &provider.InvalidRequestError{Message: name + " must be the ARN of a Mail Manager rule set in the region of the call"}
	}
	return nil
}

// checkSESAttributesSchema applies the rules for attribute names of a contact list schema.
func checkSESAttributesSchema(_ binding, _ string, args map[string]any) error {
	schema, ok := args["attributes_schema"].(map[string]any)
	if !ok {
		return nil
	}
	if len(schema) > 20 {
		return &provider.InvalidRequestError{Message: "attributes_schema can have at most 20 attributes"}
	}
	for name := range schema {
		levels := strings.Split(name, ".")
		bad := name == "" || utf8.RuneCountInString(name) > 64 || name == "*" || strings.HasPrefix(name, "ses:") ||
			len(levels) > 5 || slices.Contains(levels, "") || strings.ContainsAny(name, `$[]\`) ||
			strings.ContainsFunc(name, func(r rune) bool {
				return unicode.Is(unicode.Z, r) || !unicode.IsGraphic(r)
			})
		if bad {
			return &provider.InvalidRequestError{Message: "attributes_schema has an attribute name SES does not accept"}
		}
		for i := 1; i < len(levels); i++ {
			if _, parent := schema[strings.Join(levels[:i], ".")]; parent {
				return &provider.InvalidRequestError{Message: "attributes_schema cannot name both an attribute and one nested in it"}
			}
		}
	}
	return nil
}

// checkSESImportValidation keeps address validation to the import action the API allows it for.
func checkSESImportValidation(_ binding, _ string, args map[string]any) error {
	destination, _ := args["import_destination"].(map[string]any)
	list, _ := destination["contact_list_destination"].(map[string]any)
	if _, set := list["email_address_validation"]; set && list["contact_list_import_action"] != "PUT" {
		return &provider.InvalidRequestError{Message: "email_address_validation needs contact_list_import_action PUT"}
	}
	return nil
}
