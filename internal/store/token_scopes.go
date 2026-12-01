package store

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// These identifiers are also the first resource segment of the admin API.
// Scopes only narrow an employee's existing role; they cannot grant a role.
var TokenResources = []string{"agent-connections", "monitor-storage", "network-alerts", "route-watch", "infra-analytics", "admin-log", "agent-https", "articles", "audit-log", "audit-rules", "certificates", "coupons", "config-presets", "dashboard", "domains", "entries", "entry-categories", "external", "forward-paths", "gifts", "groups", "inbounds", "infrastructure", "ingresses", "keys", "line-changes", "line-rollouts", "me", "metrics", "monitoring", "node-access", "node-diagnostics", "node-dns-sync", "node-probe-plan", "node-service-control", "nodes", "operations", "orders", "path-health", "path-routes", "path-rollouts", "ping-tasks", "plans", "renewals", "rendered-config", "settings", "speedtest", "system", "tickets", "tokens", "topology-changesets", "traffic-history", "users", "withdrawals"}

var endpointGrant = regexp.MustCompile(`^(GET|POST|PUT|PATCH|DELETE) /api/admin/[A-Za-z0-9_{}/-]+$`)

// nil means the pre-existing role + full/read token. [] is a restricted token
// with no resource access. Never normalize an empty restriction into full.
func ValidateTokenScopes(scopes []string) error {
	if len(scopes) > 100 {
		return fmt.Errorf("at most 100 token permissions are allowed")
	}
	for _, s := range scopes {
		if len(s) > 200 {
			return fmt.Errorf("token permission is too long")
		}
		if s == "*" || endpointGrant.MatchString(s) {
			continue
		}
		resource, action, ok := strings.Cut(s, ":")
		if !ok || !slices.Contains(TokenResources, resource) || (action != "read" && action != "write" && action != "*") {
			return fmt.Errorf("invalid token permission: %s", s)
		}
	}
	return nil
}

func tokenPolicy(base string, scopes []string) string {
	if scopes == nil {
		return base
	}
	raw, _ := json.Marshal(scopes)
	return base + "|" + string(raw)
}

// TokenAllowsRequest is shared by REST and MCP, whose tools declare the same
// route contracts. Endpoint grants use router patterns, never actual IDs.
func TokenAllowsRequest(policy, method, path, pattern string) bool {
	base, raw, restricted := strings.Cut(policy, "|")
	if method == "HEAD" {
		method = "GET"
	}
	if base != "full" && base != ScopeRead {
		return false
	}
	domainSuggestion := method == "POST" && (path == "/api/admin/nodes/domain-suggestion" || path == "/api/admin/ingresses/domain-suggestion")
	if base == ScopeRead && method != "GET" && !domainSuggestion {
		return false
	}
	if !restricted {
		return true
	}
	var scopes []string
	if json.Unmarshal([]byte(raw), &scopes) != nil || scopes == nil || ValidateTokenScopes(scopes) != nil {
		return false
	}
	resource := strings.Split(strings.TrimPrefix(path, "/api/admin/"), "/")[0]
	if domainSuggestion {
		resource = "domains"
	}
	if strings.HasPrefix(path, "/api/admin/settings/agent-endpoints") {
		resource = "agent-https"
	}
	if resource == "nodes" && (strings.HasSuffix(path, "/agent-connection") || strings.HasSuffix(path, "/agent-transport")) {
		resource = "agent-connections"
	}
	if path == "/api/admin/settings/agent-https" || path == "/api/admin/settings/agent-https/check" {
		resource = "agent-https"
	}
	if resource == "nodes" && strings.HasSuffix(path, "/rendered-config") {
		resource = "rendered-config"
	}
	if resource == "nodes" && strings.HasSuffix(path, "/traffic-history") {
		resource = "traffic-history"
	}
	if resource == "path-routes" && strings.HasSuffix(path, "/health") {
		resource = "path-health"
	}
	if resource == "nodes" && strings.HasSuffix(path, "/dns-sync") {
		resource = "node-dns-sync"
	}
	if resource == "nodes" && strings.HasSuffix(path, "/service-control") {
		resource = "node-service-control"
	}
	if strings.HasSuffix(path, "/probe-plan") && (resource == "nodes" || strings.HasPrefix(path, "/api/admin/settings/nodes/")) {
		resource = "node-probe-plan"
	}
	if strings.HasPrefix(path, "/api/admin/settings/monitor-storage") {
		resource = "monitor-storage"
	}
	if strings.HasPrefix(path, "/api/admin/settings/nodes/") && strings.HasSuffix(path, "/network-alerts") {
		resource = "network-alerts"
	}
	if strings.HasPrefix(path, "/api/admin/settings/nodes/") && strings.HasSuffix(path, "/route-watch") {
		resource = "route-watch"
	}
	if path == "/api/admin/settings/infrastructure/analytics" || strings.HasPrefix(path, "/api/admin/settings/infrastructure/expenses") {
		resource = "infra-analytics"
	}
	// A narrowed token cannot mint an unrestricted successor or enroll login
	// credentials. Interactive sessions retain their existing management APIs.
	if method != "GET" && (resource == "tokens" || resource == "2fa" || resource == "passkeys" || resource == "admins") {
		return false
	}
	action := "write"
	if method == "GET" || domainSuggestion {
		action = "read"
	}
	for _, s := range scopes {
		if s == "*" || s == resource+":*" || s == resource+":"+action || (pattern != "" && s == pattern) {
			return true
		}
	}
	return false
}
