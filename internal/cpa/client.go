package cpa

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"cpa-usage/internal/cpa/dto/apicall"
	"cpa-usage/internal/cpa/dto/authfiles"
	"cpa-usage/internal/cpa/dto/providerconfig"
	"cpa-usage/internal/cpa/dto/response"
)

type Client struct {
	baseURL       string
	managementKey string
	httpClient    *http.Client
	// instanceGuard admits every successful response against the bound CPA
	// server identity; nil disables the check (tests and one-off clients).
	instanceGuard *InstanceGuard
}

// WithInstanceGuard makes every successful CPA response pass the shared
// instance guard before its body is used. It returns the same client.
func (c *Client) WithInstanceGuard(guard *InstanceGuard) *Client {
	if c != nil {
		c.instanceGuard = guard
	}
	return c
}

// managementStatusError keeps the CPA status and body of a non-2xx response so
// callers can tell a missing v8 config node or route from other failures.
type managementStatusError struct {
	kind       string
	statusCode int
	body       []byte
}

func (e *managementStatusError) Error() string {
	return fmt.Sprintf("%s request returned status %d", e.kind, e.statusCode)
}

// isV8ConfigNodeMissing reports CPA v8's answer for an unset config node:
// 404 with {"error":"not_found"}. An unregistered route also answers 404 but
// with gin's plain-text body, so a pre-v8 CPA is not mistaken for empty config.
func isV8ConfigNodeMissing(err error) bool {
	var statusErr *managementStatusError
	if !errors.As(err, &statusErr) || statusErr.statusCode != http.StatusNotFound {
		return false
	}
	var payload struct {
		Error string `json:"error"`
	}
	return json.Unmarshal(statusErr.body, &payload) == nil && payload.Error == "not_found"
}

// ginRouteNotFoundBody is gin's default body for an unregistered route. CPA
// answers a disabled management surface (Home mode, management off) with an
// empty 404 instead, which must not be mistaken for an older CPA.
const ginRouteNotFoundBody = "404 page not found"

// isManagementRouteMissing reports that this CPA has no such route at all, used
// for endpoints newer than the minimum supported CPA version.
func isManagementRouteMissing(err error) bool {
	var statusErr *managementStatusError
	return errors.As(err, &statusErr) && statusErr.statusCode == http.StatusNotFound &&
		strings.TrimSpace(string(statusErr.body)) == ginRouteNotFoundBody
}

func (c *Client) doJSONRequest(ctx context.Context, path string, target any, kind string, configure func(*http.Request)) (int, []byte, error) {
	return c.doJSONRequestWithBody(ctx, http.MethodGet, path, nil, target, kind, configure)
}

func (c *Client) doJSONRequestWithBody(ctx context.Context, method string, path string, body []byte, target any, kind string, configure func(*http.Request)) (int, []byte, error) {
	if c == nil {
		return 0, nil, fmt.Errorf("cpa client is nil")
	}
	if c.baseURL == "" {
		return 0, nil, fmt.Errorf("cpa base url is required")
	}

	if c.instanceGuard != nil {
		// A latched mismatch stops requests before they are sent, so writes such
		// as account toggles never reach the other instance.
		if err := c.instanceGuard.Blocked(); err != nil {
			return 0, nil, fmt.Errorf("%s: %w", kind, err)
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, fmt.Errorf("build %s request: %w", kind, err)
	}
	if configure != nil {
		configure(req)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("request %s: %w", kind, err)
	}
	defer resp.Body.Close()

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("read %s response: %w", kind, err)
	}

	// Admit before interpreting the status: CPA sets the identity header on
	// authenticated error responses too, and a "config node not set" 404 from
	// another instance would otherwise read as an empty snapshot.
	if c.instanceGuard != nil {
		if err := c.instanceGuard.AdmitResponse(ctx, resp.Header.Get(ServerIDHeader)); err != nil {
			return resp.StatusCode, nil, fmt.Errorf("%s: %w", kind, err)
		}
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return resp.StatusCode, responseBody, &managementStatusError{kind: kind, statusCode: resp.StatusCode, body: responseBody}
	}
	if err := json.Unmarshal(responseBody, target); err != nil {
		return resp.StatusCode, responseBody, fmt.Errorf("decode %s json: %w", kind, err)
	}
	return resp.StatusCode, responseBody, nil
}

func (c *Client) doManagementJSONRequest(ctx context.Context, path string, target any, kind string) (int, []byte, error) {
	if c == nil {
		return 0, nil, fmt.Errorf("cpa client is nil")
	}
	if c.managementKey == "" {
		return 0, nil, fmt.Errorf("cpa management key is required")
	}
	return c.doJSONRequest(ctx, path, target, "management "+kind, func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+c.managementKey)
	})
}

func (c *Client) doManagementJSONPostRequest(ctx context.Context, path string, requestBody any, target any, kind string) (int, []byte, error) {
	return c.doManagementJSONBodyRequest(ctx, http.MethodPost, path, requestBody, target, kind)
}

func (c *Client) doManagementJSONBodyRequest(ctx context.Context, method string, path string, requestBody any, target any, kind string) (int, []byte, error) {
	if c == nil {
		return 0, nil, fmt.Errorf("cpa client is nil")
	}
	if c.managementKey == "" {
		return 0, nil, fmt.Errorf("cpa management key is required")
	}
	body, err := json.Marshal(requestBody)
	if err != nil {
		return 0, nil, fmt.Errorf("encode management %s json: %w", kind, err)
	}
	return c.doJSONRequestWithBody(ctx, method, path, body, target, "management "+kind, func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+c.managementKey)
		req.Header.Set("Content-Type", "application/json")
	})
}

func NewClient(baseURL, managementKey string, timeout time.Duration, tlsSkipVerify bool) *Client {
	httpClient := &http.Client{
		Timeout: timeout,
	}
	if tlsSkipVerify {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
		httpClient.Transport = transport
	}
	return &Client{
		baseURL:       strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		managementKey: strings.TrimSpace(managementKey),
		httpClient:    httpClient,
	}
}

// FetchExternalAPIKeys reads the client API keys CPA accepts on /v1/* from the
// v8 config node access.api-keys. An unset node is an empty, successful list.
func (c *Client) FetchExternalAPIKeys(ctx context.Context) (*response.ExternalAPIKeysResult, error) {
	result := &response.ExternalAPIKeysResult{}
	statusCode, body, err := c.doManagementJSONRequest(ctx, cpaManagementClientAPIKeysEndpoint, &result.Payload.ExternalAPIKeys, "client api keys")
	result.StatusCode = statusCode
	result.Body = body
	if err != nil {
		if isV8ConfigNodeMissing(err) {
			result.Payload.ExternalAPIKeys = nil
			return result, nil
		}
		return result, err
	}
	return result, nil
}

func (c *Client) FetchUsageQueue(ctx context.Context, count int) (*response.UsageQueueResult, error) {
	result := &response.UsageQueueResult{}
	if count <= 0 {
		return result, fmt.Errorf("usage queue count must be positive")
	}
	queryPath := cpaManagementUsageQueueEndpoint + "?count=" + url.QueryEscape(strconv.Itoa(count))
	statusCode, body, err := c.doManagementJSONRequest(ctx, queryPath, &result.Payload, "usage queue")
	result.StatusCode = statusCode
	result.Body = body
	if err != nil {
		return result, err
	}
	return result, nil
}

func (c *Client) FetchModels(ctx context.Context) (*response.ModelsResult, error) {
	externalAPIKeys, err := c.FetchExternalAPIKeys(ctx)
	if err != nil {
		return &response.ModelsResult{}, err
	}
	externalAPIKey := firstNonEmptyString(externalAPIKeys.Payload.ExternalAPIKeys)
	if externalAPIKey == "" {
		return &response.ModelsResult{}, fmt.Errorf("cpa external api keys are required")
	}

	result := &response.ModelsResult{}
	statusCode, body, err := c.doJSONRequest(ctx, cpaModelsEndpoint, &result.Payload, "models", func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+externalAPIKey)
	})
	result.StatusCode = statusCode
	result.Body = body
	if err != nil {
		return result, err
	}
	return result, nil
}

func (c *Client) FetchAuthFiles(ctx context.Context) (*response.AuthFilesResult, error) {
	result := &response.AuthFilesResult{}
	statusCode, body, err := c.doManagementJSONRequest(ctx, cpaManagementAuthFilesEndpoint, &result.Payload, "auth files")
	result.StatusCode = statusCode
	result.Body = body
	if err != nil {
		return result, err
	}
	return result, nil
}

func (c *Client) FetchAuthFileModels(ctx context.Context, name string) (*response.AuthFileModelsResult, error) {
	result := &response.AuthFileModelsResult{}
	name = strings.TrimSpace(name)
	if name == "" {
		return result, fmt.Errorf("auth file name is required")
	}
	queryPath := cpaManagementAuthFileModelsEndpoint + "?name=" + url.QueryEscape(name)
	_, _, err := c.doManagementJSONRequest(ctx, queryPath, &result.Payload, "auth file models")
	if err != nil {
		return result, err
	}
	return result, nil
}

func (c *Client) FetchStaticModelDefinitions(ctx context.Context, channel string) (*response.StaticModelDefinitionsResult, error) {
	result := &response.StaticModelDefinitionsResult{}
	channel = strings.ToLower(strings.TrimSpace(channel))
	if channel == "" {
		return result, fmt.Errorf("model definition channel is required")
	}
	requestPath := cpaManagementModelDefinitionsEndpoint + url.PathEscape(channel)
	_, _, err := c.doManagementJSONRequest(ctx, requestPath, &result.Payload, "model definitions")
	if err != nil {
		return result, err
	}
	return result, nil
}

// FetchAuthFileByAuthIndex 按 auth_index 过滤查询单个 auth file，用于把账户开关请求
// 解析到 CPA 要求的 name（文件名或 auth ID）；found=false 表示 CPA 侧不存在该凭据。
func (c *Client) FetchAuthFileByAuthIndex(ctx context.Context, authIndex string) (authfiles.AuthFile, bool, error) {
	result := &response.AuthFilesResult{}
	queryPath := cpaManagementAuthFilesEndpoint + "?auth_index=" + url.QueryEscape(strings.TrimSpace(authIndex))
	statusCode, body, err := c.doManagementJSONRequest(ctx, queryPath, &result.Payload, "auth files by auth index")
	result.StatusCode = statusCode
	result.Body = body
	if err != nil {
		return authfiles.AuthFile{}, false, err
	}
	if len(result.Payload.Files) == 0 {
		return authfiles.AuthFile{}, false, nil
	}
	return result.Payload.Files[0], true, nil
}

// SetAuthFileDisabled 通过 CPA management API 启用或禁用指定 auth file。
func (c *Client) SetAuthFileDisabled(ctx context.Context, name string, disabled bool) error {
	request := authfiles.AuthFileStatusRequest{Name: strings.TrimSpace(name), Disabled: disabled}
	_, _, err := c.doManagementJSONBodyRequest(ctx, http.MethodPatch, cpaManagementAuthFilesStatusEndpoint, request, &struct{}{}, "auth file status")
	return err
}

func (c *Client) CallManagementAPI(ctx context.Context, request apicall.Request) (*apicall.Response, error) {
	result := &apicall.Response{}
	_, _, err := c.doManagementJSONPostRequest(ctx, cpaManagementAPICallEndpoint, request, result, "api call")
	if err != nil {
		return result, err
	}
	return result, nil
}

func (c *Client) FetchGeminiAPIKeys(ctx context.Context) (*response.ProviderKeyConfigResult, error) {
	return c.fetchProviderKeyConfig(ctx, cpaProviderFamilyGemini)
}

func (c *Client) FetchClaudeAPIKeys(ctx context.Context) (*response.ProviderKeyConfigResult, error) {
	return c.fetchProviderKeyConfig(ctx, cpaProviderFamilyClaude)
}

func (c *Client) FetchCodexAPIKeys(ctx context.Context) (*response.ProviderKeyConfigResult, error) {
	return c.fetchProviderKeyConfig(ctx, cpaProviderFamilyCodex)
}

func (c *Client) FetchVertexAPIKeys(ctx context.Context) (*response.ProviderKeyConfigResult, error) {
	return c.fetchProviderKeyConfig(ctx, cpaProviderFamilyVertex)
}

func (c *Client) fetchProviderKeyConfig(ctx context.Context, family string) (*response.ProviderKeyConfigResult, error) {
	result := &response.ProviderKeyConfigResult{}
	raw, statusCode, body, err := c.fetchProviderKeyGroups(ctx, family)
	result.StatusCode = statusCode
	result.Body = body
	if err != nil {
		return result, err
	}
	payload, err := providerconfig.DecodeV8ProviderKeyGroups(raw)
	if err != nil {
		return result, fmt.Errorf("decode management %s api keys json: %w", family, err)
	}
	result.Payload = payload
	return result, nil
}

func (c *Client) FetchOpenAICompatibility(ctx context.Context) (*response.OpenAICompatibilityResult, error) {
	result := &response.OpenAICompatibilityResult{}
	raw, statusCode, body, err := c.fetchProviderKeyGroups(ctx, cpaProviderFamilyOpenAICompatibility)
	result.StatusCode = statusCode
	result.Body = body
	if err != nil {
		return result, err
	}
	payload, err := providerconfig.DecodeV8OpenAICompatibilityGroups(raw)
	if err != nil {
		return result, fmt.Errorf("decode management openai compatibility json: %w", err)
	}
	result.Payload = payload
	return result, nil
}

// fetchProviderKeyGroups reads one family of the v8 config node api-keys. An
// unset family is a successful empty snapshot, so its identities are replaced
// by nothing just like an empty v0 list was.
func (c *Client) fetchProviderKeyGroups(ctx context.Context, family string) (json.RawMessage, int, []byte, error) {
	var raw json.RawMessage
	statusCode, body, err := c.doManagementJSONRequest(ctx, cpaManagementProviderKeyGroupsEndpoint+family, &raw, family+" api keys")
	if err != nil {
		if isV8ConfigNodeMissing(err) {
			return nil, statusCode, body, nil
		}
		return nil, statusCode, body, err
	}
	return raw, statusCode, body, nil
}

func firstNonEmptyString(values []string) string {
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// FetchInFlightRequests reads CPA's live in-flight request counts (CPA >= v8.0.70).
// Supported=false means this CPA has no such route; it is not a zero reading.
func (c *Client) FetchInFlightRequests(ctx context.Context) (*response.InFlightRequestsResult, error) {
	result := &response.InFlightRequestsResult{}
	statusCode, _, err := c.doManagementJSONRequest(ctx, cpaManagementInFlightEndpoint, &result.Payload, "in-flight requests")
	result.StatusCode = statusCode
	if err != nil {
		if isManagementRouteMissing(err) {
			return result, nil
		}
		return result, err
	}
	result.Supported = true
	return result, nil
}

// FetchServerID reads CPA's stable instance identity (CPA >= v8.1.0) without
// passing the instance guard, because the guard itself uses it to verify the
// binding. supported=false means this CPA predates server identity.
func (c *Client) FetchServerID(ctx context.Context) (serverID string, supported bool, err error) {
	if c == nil {
		return "", false, fmt.Errorf("cpa client is nil")
	}
	if c.managementKey == "" {
		return "", false, fmt.Errorf("cpa management key is required")
	}
	unguarded := *c
	unguarded.instanceGuard = nil
	var payload struct {
		ServerID string `json:"server-id"`
	}
	_, _, err = unguarded.doManagementJSONRequest(ctx, cpaManagementServerIDEndpoint, &payload, "server id")
	if err != nil {
		if isManagementRouteMissing(err) {
			return "", false, nil
		}
		return "", false, err
	}
	serverID = strings.TrimSpace(payload.ServerID)
	if serverID == "" {
		return "", true, fmt.Errorf("management server id response is empty")
	}
	return serverID, true, nil
}
