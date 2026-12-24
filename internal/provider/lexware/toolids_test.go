package lexware

import (
	"sort"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// currentToolIDs is the complete set of Lexware tool IDs.
var currentToolIDs = []string{
	"lexware.articles.create",
	"lexware.articles.delete",
	"lexware.articles.get",
	"lexware.articles.list",
	"lexware.articles.update",
	"lexware.contacts.create",
	"lexware.contacts.get",
	"lexware.contacts.list",
	"lexware.contacts.update",
	"lexware.countries.list",
	"lexware.credit-notes.create",
	"lexware.credit-notes.get",
	"lexware.credit-notes.issue",
	"lexware.delivery-notes.create",
	"lexware.delivery-notes.get",
	"lexware.delivery-notes.issue",
	"lexware.documents.download",
	"lexware.down-payment-invoices.get",
	"lexware.dunnings.create",
	"lexware.dunnings.get",
	"lexware.event-subscriptions.delete",
	"lexware.event-subscriptions.get",
	"lexware.event-subscriptions.list",
	"lexware.files.download",
	"lexware.files.upload",
	"lexware.invoices.create",
	"lexware.invoices.get",
	"lexware.invoices.issue",
	"lexware.invoices.list",
	"lexware.order-confirmations.create",
	"lexware.order-confirmations.get",
	"lexware.order-confirmations.issue",
	"lexware.payment-conditions.list",
	"lexware.payments.get",
	"lexware.posting-categories.list",
	"lexware.print-layouts.list",
	"lexware.profile.get",
	"lexware.quotations.create",
	"lexware.quotations.get",
	"lexware.quotations.issue",
	"lexware.recurring-templates.get",
	"lexware.recurring-templates.list",
	"lexware.voucher-list.list",
	"lexware.vouchers.attach",
	"lexware.vouchers.book",
	"lexware.vouchers.create",
	"lexware.vouchers.get",
	"lexware.vouchers.update",
}

func TestRegistryHoldsExactlyTheCurrentToolIDs(t *testing.T) {
	reg := capability.NewRegistry()
	if err := Register(reg); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range reg.All() {
		got = append(got, d.ID)
	}
	sort.Strings(got)
	want := append([]string(nil), currentToolIDs...)
	sort.Strings(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") || len(got) != 48 {
		t.Errorf("registry holds %d tools, differing from the expected %d IDs", len(got), len(want))
	}
}
