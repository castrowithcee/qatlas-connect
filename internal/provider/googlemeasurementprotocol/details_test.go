package googlemeasurementprotocol

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

func hashOf(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func sentBody(t *testing.T, arguments string) string {
	t.Helper()
	env := newEnvironment(t, &fakeGoogle{})
	if _, err := env.invoke("listed", arguments, true); err != nil {
		t.Fatal(err)
	}
	requests := env.fake.recorded()
	if len(requests) != 1 {
		t.Fatalf("requests = %d", len(requests))
	}
	return requests[0].body
}

func TestCallWithoutDetailsSendsTheSameBytes(t *testing.T) {
	want := `{"client_id":"` + clientID + `","events":[{"name":"qatlas_example","params":{"step":1}}]}`
	if got := sentBody(t, oneEvent("")); got != want {
		t.Errorf("body = %s", got)
	}
}

func TestEveryDetailIsSentAsGiven(t *testing.T) {
	at := time.Now().Add(-time.Hour).UnixMicro()
	hash := hashOf("synthetic")
	details := map[string]string{
		"user_data": fmt.Sprintf(`{"sha256_email_address":["%[1]s","%[2]s"],"sha256_phone_number":["%[1]s"],`+
			`"address":[{"sha256_first_name":"%[1]s","sha256_last_name":"%[1]s","sha256_street":"%[1]s","city":"c",`+
			`"region":"r","postal_code":"p","country":"US"}]}`, hash, strings.ToUpper(hash)),
		"user_location": `{"city":"c","region_id":"US-CA","country_id":"US","subcontinent_id":"021","continent_id":"019"}`,
		"ip_override":   `"192.0.2.7"`,
		"device": `{"category":"mobile","language":"en","screen_resolution":"1280x2856","operating_system":"o",` +
			`"operating_system_version":"14","model":"m","brand":"b","browser":"w","browser_version":"5.0"}`,
		"user_agent":          `"synthetic-agent/1.0"`,
		"validation_behavior": `"ENFORCE_RECOMMENDATIONS"`,
	}
	for name, value := range details {
		var got map[string]any
		var want any
		_ = json.Unmarshal([]byte(sentBody(t, oneEvent(`,"`+name+`":`+value))), &got)
		_ = json.Unmarshal([]byte(value), &want)
		if len(got) != 3 || !reflect.DeepEqual(got[name], want) {
			t.Errorf("%s: body = %v", name, got)
		}
	}
	body := sentBody(t, `{"client_id":"c","ip_override":"2001:db8::1","events":[{"name":"a","timestamp_micros":`+
		fmt.Sprint(at)+`},{"name":"b"}]}`)
	want := fmt.Sprintf(`{"client_id":"c","events":[{"name":"a","timestamp_micros":%d},{"name":"b"}],`+
		`"ip_override":"2001:db8::1"}`, at)
	if body != want {
		t.Errorf("body = %s", body)
	}
}

func TestInvalidDetailsEndBeforeTheNetworkWithoutTheirValues(t *testing.T) {
	const canary = "canary-clear-text"
	hash := hashOf("synthetic")
	for name, extra := range map[string]string{
		"email clear":    `"user_data":{"sha256_email_address":["` + canary + `@example.com"]}`,
		"phone clear":    `"user_data":{"sha256_phone_number":["` + canary + `"]}`,
		"hash short":     `"user_data":{"sha256_email_address":["` + hash[:63] + `"]}`,
		"first name":     `"user_data":{"address":[{"sha256_first_name":"` + canary + `"}]}`,
		"last name":      `"user_data":{"address":[{"sha256_last_name":"` + canary + `"}]}`,
		"street":         `"user_data":{"address":[{"sha256_street":"` + canary + `"}]}`,
		"unhashed field": `"user_data":{"address":[{"first_name":"` + canary + `"}]}`,
		"four hashes":    `"user_data":{"sha256_email_address":["` + hash + `","` + hash + `","` + hash + `","` + hash + `"]}`,
		"three address":  `"user_data":{"address":[{"city":"a"},{"city":"b"},{"city":"c"}]}`,
		"empty data":     `"user_data":{}`,
		"country":        `"user_data":{"address":[{"country":"` + canary + `"}]}`,
		"region id":      `"user_location":{"region_id":"` + canary + `"}`,
		"location field": `"user_location":{"street":"` + canary + `"}`,
		"ip text":        `"ip_override":"` + canary + `"`,
		"ip range":       `"ip_override":"192.0.2.999"`,
		"ip zone":        `"ip_override":"2001:db8::1%` + canary + `"`,
		"resolution":     `"device":{"screen_resolution":"big"}`,
		"validation":     `"validation_behavior":"STRICT"`,
	} {
		env := newEnvironment(t, &fakeGoogle{})
		_, err := env.invoke("listed", oneEvent(","+extra), true)
		var invalid *application.InvalidRequestError
		if !errors.As(err, &invalid) {
			t.Errorf("%s: not an invalid request: %v", name, err)
			continue
		}
		if strings.Contains(err.Error(), canary) || strings.Contains(err.Error(), hash[:20]) ||
			strings.Contains(err.Error(), "192.0.2") {
			t.Errorf("%s: the error quotes a value: %v", name, err)
		}
		if len(env.fake.recorded()) != 0 || *env.reads != 0 {
			t.Errorf("%s: I/O happened", name)
		}
	}
	env := newEnvironment(t, &fakeGoogle{})
	for name, at := range map[string]int64{"old": 1, "future": time.Now().Add(time.Hour).UnixMicro()} {
		_, err := env.invoke("listed", fmt.Sprintf(`{"client_id":"c","events":[{"name":"a","timestamp_micros":%d}]}`, at), true)
		if err == nil || len(env.fake.recorded()) != 0 {
			t.Errorf("event timestamp %s: %v", name, err)
		}
	}
}

// The handler keeps clear text and a bad address out even without the schema.
func TestHandlerRefusesClearTextAlone(t *testing.T) {
	for _, d := range []requestDetails{
		{UserData: &userData{Emails: []string{"canary@example.com"}}},
		{UserData: &userData{Addresses: []address{{Street: "canary"}}}},
		{IPOverride: "canary"},
	} {
		if err := d.addTo(map[string]any{}); err == nil || strings.Contains(err.Error(), "canary") {
			t.Errorf("err = %v", err)
		}
	}
}

// The tool derives no confirmation summary, so no value reaches the question or its error.
func TestPersonalValuesStayOutOfTheConfirmation(t *testing.T) {
	hash := hashOf("synthetic")
	env := newEnvironment(t, &fakeGoogle{})
	_, err := env.invoke("listed", oneEvent(`,"user_data":{"sha256_email_address":["`+hash+`"]},`+
		`"user_location":{"city":"canary-place"},"ip_override":"192.0.2.7"`), false)
	var required *application.ConfirmationRequiredError
	if !errors.As(err, &required) || required.Summary != "" {
		t.Fatalf("err = %v", err)
	}
	for _, value := range []string{hash, "canary", "192.0.2.7"} {
		if strings.Contains(err.Error(), value) {
			t.Errorf("%q leaked", value)
		}
	}
}
