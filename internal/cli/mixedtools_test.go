package cli

import (
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

func connectionOffers(c config.Connection, provider string, tool config.ToolMetadata) bool {
	c.Service = "s"
	cfg := &config.Config{
		Services:    map[string]config.Service{"s": {Provider: provider}},
		Connections: map[string]config.Connection{"c": c},
	}
	return cfg.ConnectionAllows("c", tool, time.Time{})
}

// A tool that deletes depending on its arguments counts as delete: the update effect does not offer it, a
// tools list that names it does.
func TestToolsThatCanDeleteNeedTheDeleteEffectOrTheToolsList(t *testing.T) {
	reg := defaultRegistry()
	for _, id := range []string{
		"aws.route53.record-set.change", "aws.route53.cidr-collection.change", "aws.ses.import-job.create",
		"google.cloud.changes.create", "gitea.pull-requests.merge", "forgejo.pull-requests.merge",
		"gitea.contents.change-files", "gitea.contents.apply-diff", "forgejo.contents.apply-diff", "github.gists.update",
		"excalidraw-plus.content.patch", "aws.s3.lifecycle.put", "google.analytics.data-retention.update",
		"matomo.branding.set", "matomo.raw-data.anonymize", "matomo.privacy-settings.set-delete-logs",
		"matomo.privacy-settings.set-delete-reports", "matomo.compliance.enforce", "matomo.compliance.set-status",
		"matomo.compliance.set-policy-settings", "bookstack.books.update", "bookstack.shelves.update",
	} {
		d, _, ok := reg.Lookup(id)
		if !ok {
			t.Fatalf("%s is not registered", id)
		}
		tool := config.ToolMetadata{ID: id, Effect: config.Effect(d.Risk.Effect), RequiresToolAllowList: d.RequiresToolAllowList}
		offered := func(c config.Connection) bool { return connectionOffers(c, d.Provider, tool) }
		if tool.Effect != config.EffectDelete {
			t.Errorf("%s effect = %s", id, tool.Effect)
		}
		if offered(config.Connection{Effects: []config.Effect{config.EffectRead, config.EffectUpdate}}) {
			t.Errorf("%s is offered by the effects read and update", id)
		}
		if !offered(config.Connection{Tools: []string{id}}) {
			t.Errorf("%s is not offered by a tools list that names it", id)
		}
	}
}

// A tool that can delete files or stored data for good, or delete widely, is offered by no effect, only by a tools
// list that names it, and no profile holds it.
func TestToolsThatCanEraseForGoodNeedTheToolsList(t *testing.T) {
	reg := defaultRegistry()
	for _, id := range []string{
		"aws.s3.lifecycle.put", "aws.ses.import-job.create", "bookstack.books.update", "bookstack.shelves.update",
		"matomo.branding.set", "matomo.compliance.set-policy-settings", "matomo.compliance.set-status",
		"matomo.data-purge.run", "github.pull-request-reviews.delete-pending", "seatable.base.rows.delete",
	} {
		d, _, ok := reg.Lookup(id)
		if !ok {
			t.Fatalf("%s is not registered", id)
		}
		tool := config.ToolMetadata{ID: id, Effect: config.Effect(d.Risk.Effect), RequiresToolAllowList: d.RequiresToolAllowList}
		if tool.Effect != config.EffectDelete {
			t.Errorf("%s effect = %s", id, tool.Effect)
		}
		if connectionOffers(config.Connection{Effects: config.Effects()}, d.Provider, tool) {
			t.Errorf("%s is offered by effects alone", id)
		}
		if !connectionOffers(config.Connection{Tools: []string{id}}, d.Provider, tool) {
			t.Errorf("%s is not offered by a tools list that names it", id)
		}
		metadata, _ := reg.ProviderMetadata(d.Provider)
		for _, profile := range metadata.Profiles {
			if slices.Contains(profile.Tools, id) {
				t.Errorf("profile %s holds %s", profile.ID, id)
			}
		}
	}
}
