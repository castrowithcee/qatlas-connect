package matomo

import (
	"encoding/json"
	"net/url"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

func pageViewEntry() (any, *trackingContext, func(url.Values) error) {
	var args struct {
		trackingContext
		Performance    map[string]*int `json:"performance"`
		GenerationTime *int            `json:"generationTime"`
		Product        *productView    `json:"product"`
	}
	return &args, &args.trackingContext, func(form url.Values) error {
		timings := map[string]string{"network": "pf_net", "server": "pf_srv", "transfer": "pf_tfr",
			"domProcessing": "pf_dm1", "domCompletion": "pf_dm2", "onLoad": "pf_onl"}
		if len(args.Performance) > len(timings) {
			return invalidArgument("performance names only the six timings")
		}
		for name, value := range args.Performance {
			key, known := timings[name]
			if !known || value == nil || *value < 0 || *value > maxTrackingMillis {
				return invalidArgument("performance holds only the six timings, each 0 to 3600000 milliseconds")
			}
			form.Set(key, strconv.Itoa(*value))
		}
		if args.GenerationTime != nil {
			if *args.GenerationTime < 0 || *args.GenerationTime > maxTrackingMillis {
				return invalidArgument("generationTime must be 0 to 3600000 milliseconds")
			}
			form.Set("gt_ms", strconv.Itoa(*args.GenerationTime))
		}
		return args.Product.store(form)
	}
}

const productViewSchema = `"product":{"type":"object","properties":{` +
	`"sku":{"type":"string","minLength":1,"maxLength":255},"name":{"type":"string","minLength":1,"maxLength":255},` +
	`"categories":{"type":"array","minItems":1,"maxItems":5,"items":{"type":"string","minLength":1,"maxLength":255}},` +
	`"price":{"type":"number","minimum":0,"maximum":1000000000000}},"minProperties":1,"additionalProperties":false}`

var productViewExample = capability.Example{Description: "Record the view of a product page of website 1",
	Arguments: json.RawMessage(`{"idSite":1,"url":"https://example.org/shop/mug","product":{"sku":"SKU-1",` +
		`"name":"Mug","categories":["Kitchen"],"price":24.9}}`)}

func productViewArgument() capability.Argument {
	return capability.Argument{Name: "product", Description: "Product or category the page shows, for the e-commerce " +
		"product reports: any of sku (_pks), name (_pkn), categories (_pkc, at most 5), and price (_pkp, 0 or more); " +
		"at least one of sku, name, or categories, and a category page needs only categories"}
}

// productView is the product or category a viewed page shows.
type productView struct {
	SKU        *string  `json:"sku"`
	Name       *string  `json:"name"`
	Categories []string `json:"categories"`
	Price      *float64 `json:"price"`
}

func (p *productView) store(form url.Values) error {
	if p == nil {
		return nil
	}
	if p.SKU == nil && p.Name == nil && len(p.Categories) == 0 {
		return invalidArgument("product needs a sku, a name, or categories")
	}
	for _, text := range []struct {
		key, argument string
		given         *string
	}{{"_pks", "sku", p.SKU}, {"_pkn", "name", p.Name}} {
		if text.given == nil {
			continue
		}
		if err := commerceItemText(*text.given, text.argument); err != nil {
			return err
		}
		form.Set(text.key, *text.given)
	}
	if len(p.Categories) > 0 {
		category, err := commerceCategory(p.Categories)
		if err != nil {
			return err
		}
		value, single := category.(string)
		if !single {
			if value, err = commerceJSON(category); err != nil {
				return invalidArgument("categories could not be encoded")
			}
		}
		form.Set("_pkc", value)
	}
	return commerceAmount(form, "_pkp", "price", p.Price, false)
}
