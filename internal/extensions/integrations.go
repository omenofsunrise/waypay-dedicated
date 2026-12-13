package extensions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/sdk"
)

type Integration struct {
	HookURL            string                             `json:"hook_url,omitempty"`
	HookTokenFile      string                             `json:"hook_token_file,omitempty"`
	SQLRole            string                             `json:"sql_role,omitempty"`
	SQLGrants          []migrator.SQLGrant                `json:"sql_grants,omitempty"`
	MigrationApprovals map[int]migrator.MigrationApproval `json:"migration_approvals,omitempty"`
}

func LoadIntegrationPolicy(path string) (map[string]Integration, error) {
	if path == "" {
		return nil, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := readRegular(file, maxManifestSize)
	if err != nil {
		return nil, err
	}
	var policy map[string]Integration
	if err := decode(data, &policy); err != nil {
		return nil, fmt.Errorf("decode extension integration policy: %w", err)
	}
	return policy, nil
}

func PrepareIntegrations(packages []Package, policy map[string]Integration) ([]sdk.Module, []migrator.ModuleMigrations, migrator.ExtensionAccess, error) {
	var modules []sdk.Module
	var batch []migrator.ModuleMigrations
	access := migrator.ExtensionAccess{
		Approvals: make(map[sdk.MigrationID]migrator.MigrationApproval),
		Grants:    make(map[string][]migrator.SQLGrant),
	}
	for _, pkg := range packages {
		id := pkg.Manifest.ID
		settings := policy[id]
		module, err := makeHookModule(pkg.Manifest, settings)
		if err != nil {
			return nil, nil, migrator.ExtensionAccess{}, fmt.Errorf("extension %s: %w", id, err)
		}
		modules = append(modules, module)
		if len(pkg.migrations) > 0 {
			batch = append(batch, migrator.ModuleMigrations{Module: id, External: true, Migrations: pkg.migrations})
		}
		for version, approval := range settings.MigrationApprovals {
			if _, err := sdk.ParseMigrationID(id + "/" + strconv.Itoa(version)); err != nil || !digestPattern.MatchString(approval.SHA256) {
				return nil, nil, migrator.ExtensionAccess{}, fmt.Errorf("invalid migration approval for %s/%d", id, version)
			}
			access.Approvals[sdk.MigrationID{Module: id, Version: version}] = approval
		}
		if len(settings.SQLGrants) > 0 {
			if _, exists := access.Grants[settings.SQLRole]; exists || settings.SQLRole == "" {
				return nil, nil, migrator.ExtensionAccess{}, fmt.Errorf("extension %s must have a dedicated SQL role", id)
			}
			access.Grants[settings.SQLRole] = settings.SQLGrants
		}
	}
	return modules, batch, access, nil
}

type hookModule struct {
	manifest Manifest
	endpoint string
	token    string
}

func makeHookModule(manifest Manifest, local Integration) (*hookModule, error) {
	module := &hookModule{manifest: manifest}
	if len(manifest.Hooks) == 0 {
		return module, nil
	}
	endpoint, err := url.Parse(local.HookURL)
	if err != nil || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.Fragment != "" || endpoint.RawQuery != "" ||
		(endpoint.Scheme != "https" && !(endpoint.Scheme == "http" && net.ParseIP(endpoint.Hostname()).IsLoopback())) {
		return nil, fmt.Errorf("hook_url must be HTTPS or HTTP on a loopback IP")
	}
	module.endpoint = endpoint.String()
	if local.HookTokenFile != "" {
		file, err := os.Open(local.HookTokenFile)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		data, err := readRegular(file, maxManifestSize)
		if err != nil {
			return nil, err
		}
		module.token = strings.TrimSpace(string(data))
		if module.token == "" || strings.ContainsAny(module.token, " \t\r\n") {
			return nil, fmt.Errorf("invalid hook token")
		}
	}
	return module, nil
}

func (m *hookModule) Manifest() sdk.Manifest {
	return sdk.Manifest{
		Name: m.manifest.ID, Version: m.manifest.Version,
		DependsOn: slices.Sorted(maps.Keys(m.manifest.Requires)),
	}
}

func (m *hookModule) Register(ctx *sdk.Context) error {
	if len(m.manifest.Hooks) == 0 {
		return nil
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	client := &http.Client{
		Transport: transport, Timeout: 3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	for _, hook := range m.manifest.Hooks {
		if err := ctx.RegisterHook(sdk.Hook{
			Name: hook.Name, Point: hook.Point, Order: hook.Order, OnError: hook.OnError,
			Handle: func(ctx context.Context, data json.RawMessage) (json.RawMessage, error) {
				return m.callHook(ctx, client, hook, data)
			},
		}); err != nil {
			return err
		}
	}
	return nil
}

func (m *hookModule) callHook(ctx context.Context, client *http.Client, hook HookDeclaration, data json.RawMessage) (json.RawMessage, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, m.endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-WayPay-Hook", hook.Point)
	request.Header.Set("X-WayPay-Hook-Name", hook.Name)
	if m.token != "" {
		request.Header.Set("Authorization", "Bearer "+m.token)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNoContent {
		return data, nil
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("hook returned HTTP %d", response.StatusCode)
	}
	return readLimited(response.Body, 1<<20)
}
