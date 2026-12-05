package cpa

// CPA v8 management endpoints. Credentials, configuration tree, usage queue,
// generic API call and model definitions all exist since CPA v8.0.53, the
// minimum version already required by the credentials contract. In-flight
// requests (v8.0.70) and server identity (v8.1.0) are newer and are reported as
// unsupported on an older CPA instead of failing.
const (
	cpaManagementAuthFilesEndpoint        = "/v8/management/credentials"
	cpaManagementAuthFileModelsEndpoint   = "/v8/management/credentials/models"
	cpaManagementAuthFilesStatusEndpoint  = "/v8/management/credentials/status"
	cpaManagementModelDefinitionsEndpoint = "/v8/management/routing/model-definitions/"
	// cpaManagementClientAPIKeysEndpoint is the v8 config node access.api-keys:
	// the client keys CPA accepts on /v1/*, returned as a bare string array.
	cpaManagementClientAPIKeysEndpoint = "/v8/management/config/access/api-keys"
	// cpaManagementProviderKeyGroupsEndpoint is the v8 config node api-keys.<family>:
	// grouped upstream provider keys with CPA-injected auth_index on each key.
	cpaManagementProviderKeyGroupsEndpoint = "/v8/management/config/api-keys/"
	cpaManagementUsageQueueEndpoint        = "/v8/management/observability/usage/queue"
	cpaManagementInFlightEndpoint          = "/v8/management/observability/requests/in-flight"
	cpaManagementServerIDEndpoint          = "/v8/management/server/server-id"
	cpaManagementAPICallEndpoint           = "/v8/management/requests/api-call"
	cpaModelsEndpoint                      = "/v1/models"

	cpaProviderFamilyGemini              = "gemini"
	cpaProviderFamilyClaude              = "claude"
	cpaProviderFamilyCodex               = "codex"
	cpaProviderFamilyVertex              = "vertex"
	cpaProviderFamilyOpenAICompatibility = "openai-compatibility"

	cpaManagementRedisNetwork     = "tcp"
	ManagementRedisDefaultPort    = "8317"
	cpaManagementRedisAuthCommand = "AUTH"
	cpaManagementRedisPopCommand  = "LPOP"
	ManagementUsageQueueKey       = "usage"
)
