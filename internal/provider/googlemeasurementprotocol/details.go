package googlemeasurementprotocol

import (
	"net/netip"
	"regexp"
	"strconv"
)

// Qatlas bounds for free text, because Google names none. The list sizes of user_data are Google's.
const (
	maxDetailLength    = 256
	maxUserAgentLength = 1024
	maxHashes          = 3
	maxAddresses       = 2
)

var hashPattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

var (
	detailText = `{"type":"string","minLength":1,"maxLength":` + strconv.Itoa(maxDetailLength) + `}`
	hashText   = `{"type":"string","pattern":"` + hashPattern.String() + `","x-form":"a SHA-256 hash as 64 hex characters"}`
	hashList   = `{"type":"array","minItems":1,"maxItems":` + strconv.Itoa(maxHashes) + `,"items":` + hashText + `}`
	countryID  = `{"type":"string","pattern":"^[A-Z]{2}$","x-form":"an ISO 3166-1 alpha-2 code"}`
	m49ID      = `{"type":"string","pattern":"^[0-9]{3}$","x-form":"a three-digit UN M49 code"}`
)

// detailSchema holds the input properties of the optional request details.
var detailSchema = `"user_data":{"type":"object","minProperties":1,"properties":{` +
	`"sha256_email_address":` + hashList + `,"sha256_phone_number":` + hashList + `,` +
	`"address":{"type":"array","minItems":1,"maxItems":` + strconv.Itoa(maxAddresses) + `,"items":{"type":"object",` +
	`"minProperties":1,"properties":{"sha256_first_name":` + hashText + `,"sha256_last_name":` + hashText +
	`,"sha256_street":` + hashText + `,"city":` + detailText + `,"region":` + detailText + `,"postal_code":` +
	detailText + `,"country":` + countryID + `},"additionalProperties":false}}},"additionalProperties":false},` +
	`"user_location":{"type":"object","minProperties":1,"properties":{"city":` + detailText +
	`,"region_id":{"type":"string","pattern":"^[A-Z]{2}-[A-Z0-9]{1,3}$","x-form":"an ISO 3166-2 code"},` +
	`"country_id":` + countryID + `,"subcontinent_id":` + m49ID + `,"continent_id":` + m49ID +
	`},"additionalProperties":false},` +
	`"ip_override":{"type":"string","minLength":2,"maxLength":45},` +
	`"device":{"type":"object","minProperties":1,"properties":{"category":` + detailText + `,"language":` + detailText +
	`,"screen_resolution":{"type":"string","pattern":"^[0-9]{1,5}x[0-9]{1,5}$","x-form":"WIDTHxHEIGHT"},` +
	`"operating_system":` + detailText + `,"operating_system_version":` + detailText + `,"model":` + detailText +
	`,"brand":` + detailText + `,"browser":` + detailText + `,"browser_version":` + detailText +
	`},"additionalProperties":false},` +
	`"user_agent":{"type":"string","minLength":1,"maxLength":` + strconv.Itoa(maxUserAgentLength) + `},` +
	`"validation_behavior":{"type":"string","enum":["RELAXED","ENFORCE_RECOMMENDATIONS"]}`

type address struct {
	FirstName  string `json:"sha256_first_name,omitempty"`
	LastName   string `json:"sha256_last_name,omitempty"`
	Street     string `json:"sha256_street,omitempty"`
	City       string `json:"city,omitempty"`
	Region     string `json:"region,omitempty"`
	PostalCode string `json:"postal_code,omitempty"`
	Country    string `json:"country,omitempty"`
}

type userData struct {
	Emails    []string  `json:"sha256_email_address,omitempty"`
	Phones    []string  `json:"sha256_phone_number,omitempty"`
	Addresses []address `json:"address,omitempty"`
}

type requestDetails struct {
	UserData           *userData         `json:"user_data"`
	UserLocation       map[string]string `json:"user_location"`
	IPOverride         string            `json:"ip_override"`
	Device             map[string]string `json:"device"`
	UserAgent          string            `json:"user_agent"`
	ValidationBehavior string            `json:"validation_behavior"`
}

// checkHashes keeps clear text off the wire. The message never quotes a value.
func (u *userData) checkHashes() error {
	values := append(append([]string(nil), u.Emails...), u.Phones...)
	for _, a := range u.Addresses {
		for _, v := range []string{a.FirstName, a.LastName, a.Street} {
			if v != "" {
				values = append(values, v)
			}
		}
	}
	for _, v := range values {
		if !hashPattern.MatchString(v) {
			return badRequest("user_data takes only SHA-256 hashes of 64 hex characters in its sha256_ fields")
		}
	}
	return nil
}

// addTo adds the given details to the body. Google itself ignores ip_override beside user_location and
// user_agent beside device, so both pairs are passed on as given.
func (d requestDetails) addTo(body map[string]any) error {
	if d.UserData != nil {
		if err := d.UserData.checkHashes(); err != nil {
			return err
		}
		body["user_data"] = d.UserData
	}
	if d.IPOverride != "" {
		if ip, err := netip.ParseAddr(d.IPOverride); err != nil || ip.Zone() != "" {
			return badRequest("ip_override must be an IPv4 or IPv6 address")
		}
		body["ip_override"] = d.IPOverride
	}
	if len(d.UserLocation) > 0 {
		body["user_location"] = d.UserLocation
	}
	if len(d.Device) > 0 {
		body["device"] = d.Device
	}
	if d.UserAgent != "" {
		body["user_agent"] = d.UserAgent
	}
	if d.ValidationBehavior != "" {
		body["validation_behavior"] = d.ValidationBehavior
	}
	return nil
}
