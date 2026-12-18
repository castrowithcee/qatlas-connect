package tui

import (
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider/aws"
	"github.com/castrowithcee/qatlas-connect/internal/provider/baserow"
	"github.com/castrowithcee/qatlas-connect/internal/provider/bookstack"
	"github.com/castrowithcee/qatlas-connect/internal/provider/brave"
	"github.com/castrowithcee/qatlas-connect/internal/provider/excalidrawplus"
	"github.com/castrowithcee/qatlas-connect/internal/provider/forge"
	"github.com/castrowithcee/qatlas-connect/internal/provider/github"
	"github.com/castrowithcee/qatlas-connect/internal/provider/googleads"
	"github.com/castrowithcee/qatlas-connect/internal/provider/googleanalytics"
	"github.com/castrowithcee/qatlas-connect/internal/provider/googlebusinessprofile"
	"github.com/castrowithcee/qatlas-connect/internal/provider/googlecloud"
	"github.com/castrowithcee/qatlas-connect/internal/provider/googlemaps"
	"github.com/castrowithcee/qatlas-connect/internal/provider/googlemeasurementprotocol"
	"github.com/castrowithcee/qatlas-connect/internal/provider/googlemerchant"
	"github.com/castrowithcee/qatlas-connect/internal/provider/googlepagespeed"
	"github.com/castrowithcee/qatlas-connect/internal/provider/googleroute"
	"github.com/castrowithcee/qatlas-connect/internal/provider/googlesearchconsole"
	"github.com/castrowithcee/qatlas-connect/internal/provider/googletagmanager"
	"github.com/castrowithcee/qatlas-connect/internal/provider/infomaniakchat"
	"github.com/castrowithcee/qatlas-connect/internal/provider/infomaniakdav"
	"github.com/castrowithcee/qatlas-connect/internal/provider/infomaniakdrive"
	"github.com/castrowithcee/qatlas-connect/internal/provider/infomaniakmail"
	"github.com/castrowithcee/qatlas-connect/internal/provider/lexware"
	makeapi "github.com/castrowithcee/qatlas-connect/internal/provider/make"
	"github.com/castrowithcee/qatlas-connect/internal/provider/matomo"
	"github.com/castrowithcee/qatlas-connect/internal/provider/n8n"
	"github.com/castrowithcee/qatlas-connect/internal/provider/nextcloud"
	"github.com/castrowithcee/qatlas-connect/internal/provider/penpot"
	"github.com/castrowithcee/qatlas-connect/internal/provider/seatable"
	"github.com/castrowithcee/qatlas-connect/internal/provider/seatableaccount"
	"github.com/castrowithcee/qatlas-connect/internal/provider/telegram"
	"github.com/castrowithcee/qatlas-connect/internal/provider/todoist"
	"github.com/castrowithcee/qatlas-connect/internal/provider/twentycrm"
)

// fullCatalog registers every provider this build ships, as the command does.
func fullCatalog(t *testing.T) *capability.Registry {
	t.Helper()
	reg := capability.NewRegistry()
	for _, register := range []func(*capability.Registry) error{
		bookstack.Register,
		telegram.Register,
		lexware.Register,
		twentycrm.Register,
		seatable.Register,
		nextcloud.Register,
		github.Register,
		todoist.Register,
		infomaniakdrive.Register,
		infomaniakchat.Register,
		n8n.Register,
		makeapi.Register,
		infomaniakdav.Register,
		infomaniakmail.Register,
		seatableaccount.Register,
		baserow.Register,
		penpot.Register,
		excalidrawplus.Register,
		forge.Register,
		matomo.Register,
		brave.Register,
		func(r *capability.Registry) error { return aws.Register(r, "test") },
		googlecloud.Register,
		googlemaps.Register,
		googlemeasurementprotocol.Register,
		googlepagespeed.Register,
		googleroute.Register,
		googlesearchconsole.Register,
		googleanalytics.Register,
		googletagmanager.Register,
		googlebusinessprofile.Register,
		googleads.Register,
		googlemerchant.Register,
	} {
		if err := register(reg); err != nil {
			t.Fatalf("register provider: %v", err)
		}
	}
	return reg
}

// fullCatalogModel is an editor over an empty configuration that knows the providers of the catalog.
func fullCatalogModel(t *testing.T, catalog *capability.Registry) *Model {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qconnect")
	secrets, _ := newResolver(t, dir, nil)
	m, err := buildModel(config.NewStore(filepath.Join(dir, "config.yaml"), catalog), nil, secrets, nil)
	if err != nil {
		t.Fatalf("New() = %v", err)
	}
	return sizedModel(m, 140, 40)
}
