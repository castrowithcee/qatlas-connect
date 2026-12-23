package googlecloud

import (
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

const (
	testCRC32C = "n03x6A=="
	testMD5    = "XUFAKrxLKna5cZ2REBfFkg=="
)

func createBody(t *testing.T, r seen) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal([]byte(r.body), &body); err != nil {
		t.Fatalf("body = %q: %v", r.body, err)
	}
	return body
}

func TestObjectsInsertSendsHoldsAndChecksumsInTheMetadata(t *testing.T) {
	e := writeStorage(t)
	if _, err := e.invokeConfirmed(objectsInsertID, `{"bucket":"example-bucket","name":"notes/readme.txt",`+
		`"content":"hello","temporary_hold":true,"event_based_hold":false,"crc32c":"`+testCRC32C+
		`","md5_hash":"`+testMD5+`"}`); err != nil {
		t.Fatal(err)
	}
	post := changes(e.fake.api())
	if len(post) != 1 {
		t.Fatalf("requests = %+v", post)
	}
	want := map[string]any{"name": "notes/readme.txt", "temporaryHold": true, "eventBasedHold": false,
		"crc32c": testCRC32C, "md5Hash": testMD5}
	if got := parseUpload(t, post[0]).metadata; !reflect.DeepEqual(got, want) {
		t.Errorf("metadata = %v", got)
	}
}

func TestObjectsInsertRefusesMalformedChecksumsBeforeIO(t *testing.T) {
	for _, argument := range []string{`"crc32c":"AAAA"`, `"crc32c":"AAAAAAA="`, `"crc32c":"n03x6B=="`,
		`"crc32c":"!!!!!!=="`, `"md5_hash":"` + testCRC32C + `"`, `"md5_hash":"XUFAKrxLKna5cZ2REBfFkgAA"`} {
		e := writeStorage(t)
		_, err := e.invokeConfirmed(objectsInsertID,
			`{"bucket":"example-bucket","name":"a","content":"x",`+argument+`}`)
		if err == nil || len(e.fake.api()) != 0 {
			t.Errorf("%s: err = %v, requests = %+v", argument, err, e.fake.api())
		}
	}
}

func TestObjectsComposeSendsTheDestinationMetadataAndHolds(t *testing.T) {
	e := writeStorage(t)
	e.fake.routes[bucketRoute+"/o/all/compose"] = okReply(objectBody("all"))
	if _, err := e.invokeConfirmed(objectsComposeID, `{"bucket":"example-bucket","destination_object":"all",`+
		`"source_objects":[{"name":"a"},{"name":"b"}],"cache_control":"no-cache","content_disposition":"inline",`+
		`"content_encoding":"gzip","content_language":"de","custom_time":"2026-12-31T00:00:00Z",`+
		`"metadata":{"k":"v"},"storage_class":"NEARLINE","temporary_hold":true,"event_based_hold":true}`); err != nil {
		t.Fatal(err)
	}
	post := changes(e.fake.api())
	if len(post) != 1 {
		t.Fatalf("requests = %+v", post)
	}
	want := map[string]any{"contentType": "application/octet-stream", "cacheControl": "no-cache",
		"contentDisposition": "inline", "contentEncoding": "gzip", "contentLanguage": "de",
		"customTime": "2026-12-31T00:00:00Z", "metadata": map[string]any{"k": "v"}, "storageClass": "NEARLINE",
		"temporaryHold": true, "eventBasedHold": true}
	if got := createBody(t, post[0])["destination"]; !reflect.DeepEqual(got, want) {
		t.Errorf("destination = %v", got)
	}
}

const sourceBody = `{"name":"a","bucket":"example-bucket","generation":"7","metageneration":"3",` +
	`"contentType":"text/plain","cacheControl":"no-cache","metadata":{"owner":"team"},"storageClass":"COLDLINE",` +
	`"temporaryHold":true,"crc32c":"` + testCRC32C + `","acl":[{"entity":"allUsers"}]}`

func TestObjectsCopyWithAHoldSendsTheMetadataOfTheSource(t *testing.T) {
	for _, destination := range []string{"example-bucket", "archive-bucket"} {
		e := writeStorage(t)
		e.fake.routes[bucketRoute+"/o/a"] = okReply(sourceBody)
		body := `{"name":"b","bucket":"` + destination + `"}`
		e.fake.routes[bucketRoute+"/o/a/copyTo/b/"+destination+"/o/b"] = okReply(body)
		if _, err := e.invokeConfirmed(objectsCopyID, `{"source_bucket":"example-bucket","source_object":"a",`+
			`"destination_bucket":"`+destination+`","destination_object":"b","event_based_hold":true}`); err != nil {
			t.Fatal(err)
		}
		api := e.fake.api()
		post := changes(api)
		if len(post) != 1 || len(api) != 4 || api[len(api)-1].method != http.MethodPost {
			t.Fatalf("requests = %+v", api)
		}
		want := map[string]any{"contentType": "text/plain", "cacheControl": "no-cache",
			"metadata": map[string]any{"owner": "team"}, "storageClass": "COLDLINE", "eventBasedHold": true}
		if got := createBody(t, post[0]); !reflect.DeepEqual(got, want) {
			t.Errorf("body = %v", got)
		}
		u, _ := url.Parse(post[0].url)
		if u.Query().Get("sourceGeneration") != "7" || u.Query().Get("ifSourceMetagenerationMatch") != "3" {
			t.Errorf("url = %s", post[0].url)
		}
	}
}

func TestObjectsCopyWithAHoldAndNewMetadataDoesNotReadTheSource(t *testing.T) {
	e := writeStorage(t)
	e.fake.routes[bucketRoute+"/o/a/copyTo/b/example-bucket/o/b"] = okReply(objectBody("b"))
	if _, err := e.invokeConfirmed(objectsCopyID, `{"source_bucket":"example-bucket","source_object":"a",`+
		`"destination_bucket":"example-bucket","destination_object":"b","temporary_hold":true,`+
		`"destination_metadata":{"content_type":"text/csv"}}`); err != nil {
		t.Fatal(err)
	}
	api := e.fake.api()
	if len(api) != 2 {
		t.Fatalf("requests = %+v", api)
	}
	want := map[string]any{"contentType": "text/csv", "temporaryHold": true}
	if got := createBody(t, api[1]); !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v", got)
	}
}

func TestObjectsCopyWithAHoldStopsWhenTheSourceCannotBeRead(t *testing.T) {
	e := writeStorage(t)
	e.fake.routes[bucketRoute+"/o/a"] = reply{status: 404, body: errorObject(404, "NOT_FOUND", "")}
	_, err := e.invokeConfirmed(objectsCopyID, `{"source_bucket":"example-bucket","source_object":"a",`+
		`"destination_bucket":"example-bucket","destination_object":"b","temporary_hold":true}`)
	if err == nil || len(changes(e.fake.api())) != 0 {
		t.Fatalf("err = %v, requests = %+v", err, e.fake.api())
	}
}

func TestObjectCreateConfirmationsNameTheHolds(t *testing.T) {
	hold := `"temporary_hold":true}`
	for _, summary := range []string{
		objectsInsertSummary(json.RawMessage(`{"bucket":"b","name":"a","content":"x",` + hold)),
		objectsCopySummary(json.RawMessage(`{"source_object":"a",` + hold)),
		objectsComposeSummary(json.RawMessage(`{"bucket":"b",` + hold)),
	} {
		if !strings.Contains(summary, "temporary_hold=true") {
			t.Errorf("summary = %s", summary)
		}
	}
}
