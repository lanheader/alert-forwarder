package monitoring

// The impl package consumes these domain operations through the App root
// contract, matching the root-contract + impl layout used by service-cmdb.
func NewSyncToken() string {
	return randomToken()
}

func EnsureBuiltInApplicationsSeeded(config Config) (Config, bool) {
	return ensureBuiltInApplicationsSeeded(config)
}

func CatalogApplications(values map[string]ApplicationSpec) map[string]ApplicationSpec {
	return catalogApplications(values)
}

func ReconcileManagedScrapeJobs(jobs, defaults []ScrapeJob) ([]ScrapeJob, bool) {
	return reconcileManagedScrapeJobs(jobs, defaults)
}

func SetApplicationEnabled(modules *ModuleSpec, application string, enabled bool) {
	setApplicationEnabled(modules, application, enabled)
}

func CloneStringMap(values map[string]string) map[string]string {
	return cloneStringMap(values)
}

func IsLegacyStaticRedisExporterJob(job ScrapeJob) bool {
	return isLegacyStaticRedisExporterJob(job)
}

func IsLegacyMicroserviceScrapeJob(job ScrapeJob) bool {
	return isLegacyMicroserviceScrapeJob(job)
}

func VMAgentYAMLHasLegacyMicroserviceJob(raw string) bool {
	return vmagentYAMLHasLegacyMicroserviceJob(raw)
}

func SeededApplicationCatalog() map[string]ApplicationSpec {
	return seededApplicationCatalog()
}
