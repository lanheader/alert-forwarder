package impl

import monitoringmodel "alert-forwarder/internal/apps/monitoring"

const (
	ModeForm = monitoringmodel.ModeForm
	ModeYAML = monitoringmodel.ModeYAML
)

type Config = monitoringmodel.Config
type StackSpec = monitoringmodel.StackSpec
type CommonConfigSpec = monitoringmodel.CommonConfigSpec
type CommonEnvironmentSpec = monitoringmodel.CommonEnvironmentSpec
type CommonDatabaseSpec = monitoringmodel.CommonDatabaseSpec
type RedisExporterSpec = monitoringmodel.RedisExporterSpec
type ModuleSpec = monitoringmodel.ModuleSpec
type StorageSpec = monitoringmodel.StorageSpec
type ImageSpec = monitoringmodel.ImageSpec
type ComponentLimits = monitoringmodel.ComponentLimits
type ResourceSpec = monitoringmodel.ResourceSpec
type ApplicationSpec = monitoringmodel.ApplicationSpec
type ApplicationParameter = monitoringmodel.ApplicationParameter
type VictoriaMetricsSpec = monitoringmodel.VictoriaMetricsSpec
type ScrapeJob = monitoringmodel.ScrapeJob
type RuleGroup = monitoringmodel.RuleGroup
type AlertRule = monitoringmodel.AlertRule
type LokiSpec = monitoringmodel.LokiSpec
type AlertmanagerSpec = monitoringmodel.AlertmanagerSpec
type AMReceiver = monitoringmodel.AMReceiver
type AMRoute = monitoringmodel.AMRoute
type Matcher = monitoringmodel.Matcher
type InhibitRule = monitoringmodel.InhibitRule
type Bundle = monitoringmodel.Bundle
type InstallSelection = monitoringmodel.InstallSelection
type Revision = monitoringmodel.Revision
type HTTPTargetGroup = monitoringmodel.HTTPTargetGroup
type Deployment = monitoringmodel.Deployment
type State = monitoringmodel.State
type ClusterCheck = monitoringmodel.ClusterCheck
type PermissionCheck = monitoringmodel.PermissionCheck
type ApplicationPreflightCheck = monitoringmodel.ApplicationPreflightCheck
type Preview = monitoringmodel.Preview
type SyncBundle = monitoringmodel.SyncBundle
type KubernetesAccess = monitoringmodel.KubernetesAccess
type ResourceResult = monitoringmodel.ResourceResult
type MiddlewareProbeTarget = monitoringmodel.MiddlewareProbeTarget
type PrometheusAccess = monitoringmodel.PrometheusAccess
type PromQLCheck = monitoringmodel.PromQLCheck
type MetricsQLSuggestions = monitoringmodel.MetricsQLSuggestions
type SyncOptions = monitoringmodel.SyncOptions
type ResourceDocument = monitoringmodel.ResourceDocument
type resourceDocument = monitoringmodel.ResourceDocument
type resourceMapping = monitoringmodel.ResourceMapping

var DefaultConfig = monitoringmodel.DefaultConfig
var NormalizeConfig = monitoringmodel.NormalizeConfig
var ValidateConfig = monitoringmodel.ValidateConfig
var Render = monitoringmodel.Render
var RenderApplicationManifest = monitoringmodel.RenderApplicationManifest
var RenderSelectedManifest = monitoringmodel.RenderSelectedManifest
var IsApplicationManifestKey = monitoringmodel.IsApplicationManifestKey
var ParameterizeApplicationYAML = monitoringmodel.ParameterizeApplicationYAML
var ImportRuleGroups = monitoringmodel.ImportRuleGroups
var randomToken = monitoringmodel.NewSyncToken
var ensureBuiltInApplicationsSeeded = monitoringmodel.EnsureBuiltInApplicationsSeeded
var catalogApplications = monitoringmodel.CatalogApplications
var reconcileManagedScrapeJobs = monitoringmodel.ReconcileManagedScrapeJobs
var setApplicationEnabled = monitoringmodel.SetApplicationEnabled
var cloneStringMap = monitoringmodel.CloneStringMap
var isLegacyStaticRedisExporterJob = monitoringmodel.IsLegacyStaticRedisExporterJob
var isLegacyMicroserviceScrapeJob = monitoringmodel.IsLegacyMicroserviceScrapeJob
var vmagentYAMLHasLegacyMicroserviceJob = monitoringmodel.VMAgentYAMLHasLegacyMicroserviceJob
var seededApplicationCatalog = monitoringmodel.SeededApplicationCatalog
var ErrInvalidSyncToken = monitoringmodel.ErrInvalidSyncToken
var ErrDiscoveryJobNotFound = monitoringmodel.ErrDiscoveryJobNotFound
var ErrInstallSelectionRequired = monitoringmodel.ErrInstallSelectionRequired
var parseResourceDocuments = monitoringmodel.ParseResourceDocuments
var removedResourceYAML = monitoringmodel.RemovedResourceYAML
var lookupResourceMapping = monitoringmodel.LookupResourceMapping
