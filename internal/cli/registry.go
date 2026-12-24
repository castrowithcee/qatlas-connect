package cli

import (
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider/aws"
	"github.com/castrowithcee/qatlas-connect/internal/provider/baserow"
	"github.com/castrowithcee/qatlas-connect/internal/provider/bookstack"
	"github.com/castrowithcee/qatlas-connect/internal/provider/brave"
	"github.com/castrowithcee/qatlas-connect/internal/provider/excalidrawplus"
	"github.com/castrowithcee/qatlas-connect/internal/provider/forge"
	"github.com/castrowithcee/qatlas-connect/internal/provider/genericdav"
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
	"github.com/castrowithcee/qatlas-connect/internal/provider/mail"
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

// defaultRegistry wires every provider implementation this build ships. Registration is static, so a
// failure here is a programming error rather than a runtime condition; TestDefaultRegistry proves it. Every
// provider wired here also runs through the shared conformance checks of TestProviderConformance.
func defaultRegistry() *capability.Registry {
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
		genericdav.Register,
		infomaniakmail.Register,
		mail.Register,
		seatableaccount.Register,
		baserow.Register,
		penpot.Register,
		excalidrawplus.Register,
		forge.Register,
		matomo.Register,
		brave.Register,
		func(r *capability.Registry) error { return aws.Register(r, version) },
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
		// Rename tables and tool profiles name registered tools, so they are checked once every provider has
		// registered its own.
		(*capability.Registry).ValidateRenames,
		(*capability.Registry).ValidateProfiles,
	} {
		if err := register(reg); err != nil {
			panic("provider registration is static and must not fail: " + err.Error())
		}
	}
	return reg
}
