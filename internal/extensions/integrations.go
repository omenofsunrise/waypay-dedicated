package extensions

import (
	"bytes"
	"context"
	"database/sql"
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

	"waypay_dedicated/internal/background"
	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/modules/checks"
	"waypay_dedicated/sdk"
)

type Integration struct {
	HTTPURL             string `json:"http_url,omitempty"`
	RPCURL              string `json:"rpc_url,omitempty"`
	ReadyURL            string `json:"ready_url,omitempty"`
	processToken        string
	HookURL             string                             `json:"hook_url,omitempty"`
	EventURL            string                             `json:"event_url,omitempty"`
	WorkerURL           string                             `json:"worker_url,omitempty"`
	BackgroundTokenFile string                             `json:"background_token_file,omitempty"`
	HookTokenFile       string                             `json:"hook_token_file,omitempty"`
	SQLRole             string                             `json:"sql_role,omitempty"`
	SQLGrants           []migrator.SQLGrant                `json:"sql_grants,omitempty"`
	MigrationApprovals  map[int]migrator.MigrationApproval `json:"migration_approvals,omitempty"`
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
	for i := range packages {
		pkg := &packages[i]
		id := pkg.Manifest.ID
		settings := policy[id]
		if pkg.Manifest.UI != nil && len(pkg.Manifest.UI.RPC) > 0 {
			cb, err := newCallback(settings.RPCURL, settings.BackgroundTokenFile, 10*time.Second)
			if err != nil {
				return nil, nil, access, fmt.Errorf("extension %s rpc_url: %w", id, err)
			}
			if settings.processToken != "" {
				cb.token = settings.processToken
			}
			pkg.rpc = cb
		}
		module, err := makeExternalModule(pkg.Manifest, settings)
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

type externalModule struct {
	manifest                     Manifest
	http, hooks, events, workers *callback
}

func makeExternalModule(manifest Manifest, local Integration) (*externalModule, error) {
	if err := manifest.validateAccess(); err != nil {
		return nil, err
	}
	module := &externalModule{manifest: manifest}
	if len(manifest.Routes) > 0 {
		cb, err := httpCallback(local)
		if err != nil {
			return nil, fmt.Errorf("http_url: %w", err)
		}
		module.http = cb
	}
	if len(manifest.Hooks) > 0 {
		hooks, err := newCallback(local.HookURL, local.HookTokenFile, 3*time.Second)
		if err != nil {
			return nil, fmt.Errorf("hook_url: %w", err)
		}
		module.hooks = hooks
	}
	if len(manifest.Subscriptions) > 0 {
		events, err := newCallback(local.EventURL, local.BackgroundTokenFile, 10*time.Second)
		if err != nil {
			return nil, fmt.Errorf("event_url: %w", err)
		}
		module.events = events
	}
	if len(manifest.Workers) > 0 {
		workers, err := newCallback(local.WorkerURL, local.BackgroundTokenFile, 30*time.Second)
		if err != nil {
			return nil, fmt.Errorf("worker_url: %w", err)
		}
		module.workers = workers
	}
	if local.processToken != "" {
		for _, cb := range []*callback{module.hooks, module.events, module.workers} {
			if cb != nil {
				cb.token = local.processToken
			}
		}
	}
	return module, nil
}

type callback struct {
	endpoint string
	token    string
	client   *http.Client
}

func newCallback(rawURL, tokenFile string, timeout time.Duration) (*callback, error) {
	endpoint, err := url.Parse(rawURL)
	if err != nil || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.Fragment != "" || endpoint.RawQuery != "" ||
		(endpoint.Scheme != "https" && !(endpoint.Scheme == "http" && net.ParseIP(endpoint.Hostname()).IsLoopback())) {
		return nil, fmt.Errorf("callback URL must be HTTPS or HTTP on a loopback IP")
	}
	c := &callback{endpoint: endpoint.String()}
	if tokenFile != "" {
		file, err := os.Open(tokenFile)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		data, err := readRegular(file, maxManifestSize)
		if err != nil {
			return nil, err
		}
		c.token = strings.TrimSpace(string(data))
		if c.token == "" || strings.ContainsAny(c.token, " \t\r\n") {
			return nil, fmt.Errorf("invalid callback token")
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	c.client = &http.Client{
		Transport: transport, Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return c, nil
}

func (m *externalModule) Manifest() sdk.Manifest {
	var roles []sdk.Role
	for _, name := range m.manifest.Roles {
		roles = append(roles, sdk.Role{Name: name})
	}
	return sdk.Manifest{ContractStages: m.manifest.ContractStages, PaymentMethods: m.manifest.PaymentMethods, Transactions: m.manifest.Transactions, Roles: roles, Permissions: m.manifest.Rules,
		Name: m.manifest.ID, Version: m.manifest.Version,
		Requested: append([]string{}, m.manifest.Permissions...),
		DependsOn: slices.Sorted(maps.Keys(m.manifest.Requires)),
	}
}

func (m *externalModule) Register(ctx *sdk.Context) error {
	if err := m.manifest.registerAutomations(ctx); err != nil {
		return err
	}
	if err := m.manifest.entityRoutes(ctx, ctx.RegisterRoute); err != nil {
		return err
	}
	if err := m.registerHTTP(ctx); err != nil {
		return err
	}
	for _, hook := range m.manifest.Hooks {
		authorize := ctx.Authorize
		db := ctx.DB
		if err := ctx.RegisterHook(sdk.Hook{
			Name: hook.Name, Point: hook.Point, Order: hook.Order, OnError: hook.OnError,
			Handle: func(ctx context.Context, data json.RawMessage) (json.RawMessage, error) {
				if hook.Policy != nil && !authorize(ctx, *hook.Policy, sdk.Attributes{Environment: map[string]string{"hook": hook.Point}, Resource: map[string]string{"module": m.manifest.ID}}) {
					return nil, fmt.Errorf("hook access denied")
				}
				if hook.Point == "sales.v1.BeforeCheckContract" {
					return m.checkContract(ctx, db, hook, data)
				}
				return m.callHook(ctx, hook, data)
			},
		}); err != nil {
			return err
		}
	}
	for _, sub := range m.manifest.Subscriptions {
		if err := ctx.RegisterSubscription(sdk.Subscription{
			Name: sub.Name, Event: sub.Event,
			Handle: func(ctx context.Context, event sdk.Event) error {
				body, err := json.Marshal(event)
				if err != nil {
					return err
				}
				return m.events.accept(ctx, body, map[string]string{
					"Idempotency-Key": event.ID, "X-WayPay-Subscription": m.manifest.ID + "/" + sub.Name,
				})
			},
		}); err != nil {
			return err
		}
	}
	for _, worker := range m.manifest.Workers {
		if err := ctx.RegisterWorker(sdk.Worker{
			Name: worker.Name, Singleton: worker.Singleton,
			Run: func(ctx context.Context) error {
				return m.runWorker(ctx, worker)
			},
		}); err != nil {
			return err
		}
	}
	return nil
}

func (m *externalModule) checkContract(ctx context.Context, db *sql.DB, hook HookDeclaration, data json.RawMessage) (json.RawMessage, error) {
	records := map[string]json.RawMessage{}
	for name, e := range m.manifest.Entities {
		if e.Binding != "sales.investor" {
			continue
		}
		values, err := checks.InvestorValues(ctx, db, m.manifest.ID, name)
		if err != nil {
			return nil, err
		}
		records[name] = values
	}

	if len(records) == 0 {
		return m.callHook(ctx, hook, data)
	}
	// Only the owning hook sees these fields. Propagate its validation errors only.
	var original map[string]json.RawMessage
	if err := json.Unmarshal(data, &original); err != nil {
		return nil, err
	}
	original["investor_records"], _ = json.Marshal(records)
	payload, err := json.Marshal(original)
	if err != nil {
		return nil, err
	}
	out, err := m.callHook(ctx, hook, payload)
	if err != nil {
		return nil, err
	}
	var decision struct {
		Errors []string `json:"errors"`
	}
	if json.Unmarshal(out, &decision) != nil || decision.Errors == nil {
		return nil, fmt.Errorf("invalid investor check")
	}
	delete(original, "investor_records")
	original["errors"], _ = json.Marshal(decision.Errors)
	return json.Marshal(original)
}

func (m *externalModule) callHook(ctx context.Context, hook HookDeclaration, data json.RawMessage) (json.RawMessage, error) {
	response, err := m.hooks.post(ctx, data, map[string]string{
		"X-WayPay-Hook": hook.Point, "X-WayPay-Hook-Name": hook.Name,
	})
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNoContent && !strings.Contains(hook.Point, ".v1.Replace") {
		return data, nil
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("hook returned HTTP %d", response.StatusCode)
	}
	return readLimited(response.Body, 1<<20)
}

func (m *externalModule) runWorker(ctx context.Context, worker WorkerDeclaration) error {
	id := m.manifest.ID + "/" + worker.Name
	body, err := json.Marshal(struct {
		Worker string `json:"worker"`
	}{Worker: id})
	if err != nil {
		return err
	}
	for ctx.Err() == nil {
		if err := m.workers.accept(ctx, body, nil); err != nil {
			return err
		}
		if err := background.Wait(ctx, time.Duration(worker.IntervalSeconds)*time.Second); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (c *callback) accept(ctx context.Context, data []byte, headers map[string]string) error {
	response, err := c.post(ctx, data, headers)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("callback returned HTTP %d", response.StatusCode)
	}
	return nil
}

func (c *callback) post(ctx context.Context, data []byte, headers map[string]string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	if c.token != "" {
		request.Header.Set("Authorization", "Bearer "+c.token)
	}
	return c.client.Do(request)
}

func (p Package) CallRPC(ctx context.Context, req sdk.RPCRequest) (json.RawMessage, error) {
	if p.rpc == nil || p.Manifest.UI == nil || p.Manifest.UI.RPC[req.Method] == "" || req.Actor == "" {
		return nil, fmt.Errorf("RPC unavailable")
	}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	resp, err := p.rpc.post(ctx, data, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("RPC returned HTTP %d", resp.StatusCode)
	}
	raw, err := readLimited(resp.Body, 1<<20)
	if err != nil || !json.Valid(raw) {
		return nil, fmt.Errorf("invalid RPC response")
	}
	return raw, nil
}
