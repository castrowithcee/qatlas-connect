package matomo

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

const pageViewTool = "matomo.tracking.record-page-view"

func pageViewWith(product string) string {
	return `{"idSite":1,"url":"https://example.org/shop/mug","product":` + product + `}`
}

func TestPageViewSendsTheProductView(t *testing.T) {
	for _, tc := range []struct {
		product string
		want    map[string]string
	}{
		{`{"sku":"SKU-1","name":"Mug <L>","categories":["Kitchen"],"price":24.9}`,
			map[string]string{"_pks": "SKU-1", "_pkn": "Mug <L>", "_pkc": "Kitchen", "_pkp": "24.9"}},
		{`{"categories":["Kitchen","Mugs & cups"]}`, map[string]string{"_pkc": `["Kitchen","Mugs & cups"]`}},
		{`{"sku":"SKU-1","price":0}`, map[string]string{"_pks": "SKU-1", "_pkp": "0"}},
	} {
		var calls []call
		env := newTrackingEnvironment(t, &calls, noContent)
		if _, err := env.change(pageViewTool, "trk", pageViewWith(tc.product)); err != nil {
			t.Fatalf("%s: %v", tc.product, err)
		}
		for _, name := range []string{"_pks", "_pkn", "_pkc", "_pkp"} {
			if got := calls[0].form.Get(name); got != tc.want[name] || calls[0].form.Has(name) != (tc.want[name] != "") {
				t.Errorf("%s: %s = %q, want %q", tc.product, name, got, tc.want[name])
			}
		}
		if calls[0].form.Has("idgoal") || *env.reads != 0 {
			t.Errorf("%s: idgoal = %q, reads = %d", tc.product, calls[0].form.Get("idgoal"), *env.reads)
		}
	}
}

func TestPageViewWithoutAProductSendsNoProductParameter(t *testing.T) {
	var calls []call
	env := newTrackingEnvironment(t, &calls, noContent)
	if _, err := env.change(pageViewTool, "trk", `{"idSite":1,"url":"https://example.org/shop/mug"}`); err != nil {
		t.Fatal(err)
	}
	for name := range calls[0].form {
		if strings.HasPrefix(name, "_pk") {
			t.Errorf("%s was sent", name)
		}
	}
}

func TestBatchPageViewSendsTheProductView(t *testing.T) {
	var calls []call
	env := newTrackingEnvironment(t, &calls, batchAnswering(200, batchAnswerOf(1, 0)))
	entry := `{"type":"page-view","url":"https://example.org/shop/mug","product":{"sku":"SKU-1","categories":["A","B"]}}`
	if _, err := env.change(batchTool, "trk", batchArguments(`"idSite":1,`, entry)); err != nil {
		t.Fatal(err)
	}
	var body struct {
		Requests []string `json:"requests"`
	}
	if len(calls) != 1 || json.Unmarshal([]byte(calls[0].body), &body) != nil || len(body.Requests) != 1 {
		t.Fatalf("calls = %+v", calls)
	}
	form, err := url.ParseQuery(strings.TrimPrefix(body.Requests[0], "?"))
	if err != nil || form.Get("_pks") != "SKU-1" || form.Get("_pkc") != `["A","B"]` || form.Has("_pkn") {
		t.Errorf("err = %v, form = %v", err, form)
	}
}

func TestProductViewIsRefusedBeforeSecretAndNetwork(t *testing.T) {
	var calls []call
	env := newTrackingEnvironment(t, &calls, noContent)
	for name, product := range map[string]string{
		"empty":           `{}`,
		"price alone":     `{"price":1}`,
		"blank sku":       `{"sku":" "}`,
		"long name":       `{"name":"` + strings.Repeat("x", maxTrackingShort+1) + `"}`,
		"six categories":  `{"categories":["a","b","c","d","e","f"]}`,
		"category text":   `{"categories":"a"}`,
		"negative price":  `{"sku":"A","price":-1}`,
		"item quantity":   `{"sku":"A","quantity":1}`,
		"text as product": `"A"`,
	} {
		// The override makes the call need the token, so a late check would read it.
		single := strings.TrimSuffix(pageViewWith(product), "}") + `,"clientIp":"192.0.2.7"}`
		if _, err := env.change(pageViewTool, "trk", single); !isInvalidRequest(err) {
			t.Errorf("%s: err = %v", name, err)
		}
		entry := `{"type":"page-view","url":"https://example.org/a","product":` + product + `}`
		if _, err := env.change(batchTool, "trk", batchArguments(`"idSite":1,`, entry)); !isInvalidRequest(err) {
			t.Errorf("batch %s: err = %v", name, err)
		}
	}
	event := `{"type":"event","url":"https://example.org/a","category":"c","action":"a","product":{"sku":"A"}}`
	if _, err := env.change(batchTool, "trk", batchArguments(`"idSite":1,`, event)); !isInvalidRequest(err) {
		t.Errorf("event with product: err = %v", err)
	}
	if len(calls) != 0 || *env.reads != 0 {
		t.Errorf("calls = %d, reads = %d", len(calls), *env.reads)
	}
}
