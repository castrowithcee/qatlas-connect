package github

import "github.com/castrowithcee/qatlas-connect/internal/capability"

// Expected tools of the "organization-admin" group: ID, output sample and risk contract, one tool per line in sorted order.
func init() {
	addExpectedTools("organization-admin", []expectedTool{
		{id: "github.app-installation-repositories.remove", allow: true, output: AppInstallationRepositoryRemoved{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyUnknown, accessGrantSensitivity)},
		{id: "github.app-installations.list", output: AppInstallationList{}, risk: readRisk},
		{id: "github.apps.get", output: AppDetails{}, risk: readRisk},
		{id: "github.audit-log.list", output: AuditLogList{}, risk: auditLogRisk},
		{id: "github.billing-ai-credits.get", output: BillingModelReport{}, risk: billingRisk},
		{id: "github.billing-budgets.get", output: BillingBudget{}, risk: billingRisk},
		{id: "github.billing-budgets.list", output: BillingBudgetList{}, risk: billingRisk},
		{id: "github.billing-premium-requests.get", output: BillingModelReport{}, risk: billingRisk},
		{id: "github.billing-usage-summary.get", output: BillingSummary{}, risk: billingRisk},
		{id: "github.billing-usage.get", output: BillingUsage{}, risk: billingRisk},
		{id: "github.network-configurations.create", allow: true, output: NetworkConfiguration{}, risk: guardedRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent, networkConfigurationSensitivity)},
		{id: "github.network-configurations.delete", allow: true, output: NetworkConfigurationDeleted{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyUnknown, networkConfigurationSensitivity)},
		{id: "github.network-configurations.get", output: NetworkConfiguration{}, risk: networkReadRisk},
		{id: "github.network-configurations.list", output: NetworkConfigurationList{}, risk: networkReadRisk},
		{id: "github.network-configurations.update", allow: true, output: NetworkConfigurationUpdated{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, networkConfigurationSensitivity)},
		{id: "github.network-settings.get", output: NetworkSettings{}, risk: networkReadRisk},
	})
}
