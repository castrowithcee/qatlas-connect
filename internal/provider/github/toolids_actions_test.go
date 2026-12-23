package github

import "github.com/castrowithcee/qatlas-connect/internal/capability"

// Expected tools of the "actions" group: ID, output sample and risk contract, one tool per line in sorted order.
func init() {
	addExpectedTools("actions", append(append(actionsSettingTools(), actionsDeploymentTools()...), actionsRunTools()...))
}

func actionsSettingTools() []expectedTool {
	return []expectedTool{
		{id: "github.action-cache-usage.get", output: ActionCacheUsage{}, risk: readRisk},
		{id: "github.action-caches.delete", allow: true, output: ActionCachesDeleted{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyIdempotent, dataSensitivity)},
		{id: "github.action-caches.list", output: ActionCacheList{}, risk: readRisk},
		{id: "github.action-secret-repositories.list", output: ActionSecretRepositoryList{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, secretSensitivity)},
		{id: "github.action-secrets.delete", allow: true, output: ActionSecretDeleted{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyUnknown, secretSensitivity)},
		{id: "github.action-secrets.get", output: ActionSecret{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, secretSensitivity)},
		{id: "github.action-secrets.list", output: ActionSecretList{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, secretSensitivity)},
		{id: "github.action-secrets.set", allow: true, output: ActionSecretSet{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, secretSetSensitivity)},
		{id: "github.action-variables.create", output: ActionVariableCreated{}, risk: guardedRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent, variableSensitivity)},
		{id: "github.action-variables.delete", allow: true, output: ActionVariableDeleted{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyUnknown, variableSensitivity)},
		{id: "github.action-variables.get", output: ActionVariable{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, variableSensitivity)},
		{id: "github.action-variables.list", output: ActionVariableList{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, variableSensitivity)},
		{id: "github.action-variables.update", output: ActionVariableUpdated{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, variableSensitivity)},
		{id: "github.actions-access.get", allow: true, output: ActionsAccess{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, actionsSettingSensitivity)},
		{id: "github.actions-access.set", allow: true, output: SettingChange[ActionsAccess]{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, actionsSettingSensitivity)},
		{id: "github.actions-fork-approval.get", allow: true, output: ActionsForkApproval{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, actionsSettingSensitivity)},
		{id: "github.actions-fork-approval.set", allow: true, output: SettingChange[ActionsForkApproval]{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, actionsSettingSensitivity)},
		{id: "github.actions-oidc.get", allow: true, output: ActionsOIDC{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, actionsSettingSensitivity)},
		{id: "github.actions-oidc.set", allow: true, output: SettingChange[ActionsOIDC]{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, actionsSettingSensitivity)},
		{id: "github.actions-oidc-properties.add", allow: true, output: OIDCPropertyInclusion{}, risk: guardedRisk(capability.EffectCreate, capability.IdempotencyUnknown, actionsSettingSensitivity)},
		{id: "github.actions-oidc-properties.list", output: OIDCPropertyInclusionList{}, risk: readRisk},
		{id: "github.actions-oidc-properties.remove", allow: true, output: OIDCPropertyRemoved{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyUnknown, actionsSettingSensitivity)},
		{id: "github.actions-permissions.get", allow: true, output: ActionsPermissionsRead{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, actionsSettingSensitivity)},
		{id: "github.actions-permissions.update", allow: true, output: SettingsChange[ActionsPermissions]{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, actionsSettingSensitivity)},
		{id: "github.actions-retention.get", allow: true, output: ActionsRetention{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, actionsSettingSensitivity)},
		{id: "github.actions-retention.set", allow: true, output: SettingChange[RetentionDays]{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, actionsSettingSensitivity)},
		{id: "github.actions-selected.get", allow: true, output: ActionsSelected{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, actionsSettingSensitivity)},
		{id: "github.actions-selected.set", allow: true, output: SettingChange[ActionsSelected]{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, actionsSettingSensitivity)},
		{id: "github.dependabot-secret-repositories.list", output: ActionSecretRepositoryList{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, secretSensitivity)},
		{id: "github.dependabot-secrets.delete", allow: true, output: ActionSecretDeleted{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyUnknown, secretSensitivity)},
		{id: "github.dependabot-secrets.get", output: ActionSecret{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, secretSensitivity)},
		{id: "github.dependabot-secrets.list", output: ActionSecretList{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, secretSensitivity)},
		{id: "github.dependabot-secrets.set", allow: true, output: ActionSecretSet{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, secretSetSensitivity)},
	}
}

func actionsDeploymentTools() []expectedTool {
	return []expectedTool{
		{id: "github.deployment-branch-policies.create", output: DeploymentBranchPolicyResult{}, risk: changeRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent)},
		{id: "github.deployment-branch-policies.delete", allow: true, output: DeploymentBranchPolicyDeleted{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyUnknown, environmentSensitivity)},
		{id: "github.deployment-branch-policies.list", output: DeploymentBranchPolicyList{}, risk: readRisk},
		{id: "github.deployment-branch-policies.update", output: DeploymentBranchPolicyResult{}, risk: changeRisk(capability.EffectUpdate, capability.IdempotencyIdempotent)},
		{id: "github.deployment-protection-rules.delete", allow: true, output: DeploymentProtectionRuleDeleted{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyUnknown, environmentSensitivity)},
		{id: "github.deployment-protection-rules.get", output: DeploymentProtectionRuleResult{}, risk: readRisk},
		{id: "github.deployment-protection-rules.list", output: DeploymentProtectionRuleList{}, risk: readRisk},
		{id: "github.deployment-statuses.create", allow: true, output: DeploymentStatus{}, risk: guardedRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent, deploymentSensitivity)},
		{id: "github.deployment-statuses.get", output: DeploymentStatus{}, risk: readRisk},
		{id: "github.deployment-statuses.list", output: DeploymentStatusList{}, risk: readRisk},
		{id: "github.deployments.create", allow: true, output: DeploymentCreated{}, risk: guardedRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent, deploymentSensitivity)},
		{id: "github.deployments.delete", allow: true, output: DeploymentDeleted{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyUnknown, deploymentSensitivity)},
		{id: "github.deployments.get", output: Deployment{}, risk: readRisk},
		{id: "github.deployments.list", output: DeploymentList{}, risk: readRisk},
		{id: "github.environments.delete", allow: true, output: EnvironmentDeleted{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyUnknown, environmentSensitivity)},
		{id: "github.environments.get", output: Environment{}, risk: readRisk},
		{id: "github.environments.list", output: EnvironmentList{}, risk: readRisk},
		{id: "github.environments.set", allow: true, output: Environment{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, environmentSensitivity)},
		{id: "github.hosted-runners.list", allow: true, output: HostedRunnerList{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, actionsSettingSensitivity)},
		{id: "github.pending-deployments.review", allow: true, output: DeploymentReviewed{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyUnknown, gateSensitivity)},
	}
}

func actionsRunTools() []expectedTool {
	return []expectedTool{
		{id: "github.runner-groups.get", allow: true, output: RunnerGroup{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, actionsSettingSensitivity)},
		{id: "github.runner-groups.list", allow: true, output: RunnerGroupList{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, actionsSettingSensitivity)},
		{id: "github.runner-groups.update", allow: true, output: RunnerGroupChange{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, actionsSettingSensitivity)},
		{id: "github.runner-labels.add", allow: true, output: RunnerLabels{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, runnerSensitivity)},
		{id: "github.runner-labels.list", allow: true, output: RunnerLabels{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, runnerSensitivity)},
		{id: "github.runner-labels.remove", allow: true, output: RunnerLabels{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, runnerSensitivity)},
		{id: "github.runner-labels.set", allow: true, output: RunnerLabels{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, runnerSensitivity)},
		{id: "github.runners.delete", allow: true, output: RunnerDeleted{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyUnknown, runnerSensitivity)},
		{id: "github.runners.get", allow: true, output: Runner{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, runnerSensitivity)},
		{id: "github.runners.list", allow: true, output: RunnerList{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, runnerSensitivity)},
		{id: "github.workflow-artifacts.delete", allow: true, output: ArtifactDeleted{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyIdempotent, dataSensitivity)},
		{id: "github.workflow-artifacts.list", output: ArtifactList{}, risk: readRisk},
		{id: "github.workflow-files.create", allow: true, output: WorkflowFileChange{}, risk: guardedRisk(capability.EffectCreate, capability.IdempotencyIdempotent, workflowFileSensitivity)},
		{id: "github.workflow-files.get", allow: true, output: WorkflowFile{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, workflowFileSensitivity)},
		{id: "github.workflow-files.list", allow: true, output: WorkflowFiles{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, workflowFileSensitivity)},
		{id: "github.workflow-files.update", allow: true, output: WorkflowFileChange{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, workflowFileSensitivity)},
		{id: "github.workflow-jobs.get", output: WorkflowJob{}, risk: readRisk},
		{id: "github.workflow-jobs.list", output: JobList{}, risk: readRisk},
		{id: "github.workflow-jobs.log", output: JobLog{}, risk: jobsLog.Risk},
		{id: "github.workflow-permissions.get", allow: true, output: WorkflowPermissions{}, risk: guardedRisk(capability.EffectRead, capability.IdempotencySafe, actionsSettingSensitivity)},
		{id: "github.workflow-permissions.update", allow: true, output: SettingsChange[WorkflowPermissions]{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, actionsSettingSensitivity)},
		{id: "github.workflow-run-approvals.list", output: RunApprovals{}, risk: readRisk},
		{id: "github.workflow-run-attempts.get", output: WorkflowRun{}, risk: readRisk},
		{id: "github.workflow-run-logs.delete", allow: true, output: RunLogsDeleted{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyIdempotent, logSensitivity)},
		{id: "github.workflow-runs.approve", allow: true, output: RunApproved{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyUnknown, gateSensitivity)},
		{id: "github.workflow-runs.cancel", output: RunCancel{}, risk: changeRisk(capability.EffectExecute, capability.IdempotencyIdempotent)},
		{id: "github.workflow-runs.delete", allow: true, output: RunDeleted{}, risk: guardedRisk(capability.EffectDelete, capability.IdempotencyIdempotent, dataSensitivity)},
		{id: "github.workflow-runs.force-cancel", allow: true, output: RunCancel{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, dataSensitivity)},
		{id: "github.workflow-runs.get", output: WorkflowRun{}, risk: readRisk},
		{id: "github.workflow-runs.list", output: RunList{}, risk: readRisk},
		{id: "github.workflow-runs.rerun", output: RunChange{}, risk: changeRisk(capability.EffectExecute, capability.IdempotencyNonIdempotent)},
		{id: "github.workflow-runs.rerun-failed", output: RunChange{}, risk: changeRisk(capability.EffectExecute, capability.IdempotencyNonIdempotent)},
		{id: "github.workflow-runs.usage", output: RunUsage{}, risk: readRisk},
		{id: "github.workflows.disable", allow: true, output: WorkflowState{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, workflowFileSensitivity)},
		{id: "github.workflows.dispatch", output: Dispatch{}, risk: changeRisk(capability.EffectExecute, capability.IdempotencyNonIdempotent)},
		{id: "github.workflows.enable", allow: true, output: WorkflowState{}, risk: guardedRisk(capability.EffectUpdate, capability.IdempotencyIdempotent, workflowFileSensitivity)},
		{id: "github.workflows.get", output: Workflow{}, risk: readRisk},
		{id: "github.workflows.list", output: WorkflowList{}, risk: readRisk},
	}
}
