package extensions

import (
	"fmt"
	"math"
	"regexp"
	"runtime"
	"strings"

	"golang.org/x/mod/semver"

	"waypay_dedicated/sdk"
)

const formatVersion = 1

var (
	paymentCode    = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)
	functionName   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	hookPoint      = regexp.MustCompile(`^(.+)\.v[0-9]+\.[a-zA-Z][a-zA-Z0-9]*$`)
	identifier     = regexp.MustCompile(`^[a-z][a-z0-9_-]*(\.[a-z][a-z0-9_-]*)*$`)
	versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+($|[-+])`)
	migrationPath  = regexp.MustCompile(`^migrations/[a-zA-Z0-9_-]+\.sql$`)
	digestPattern  = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type Platform struct {
	OS   string `json:"os"`
	Arch string `json:"arch"`
}

func HostPlatform() Platform {
	return Platform{OS: runtime.GOOS, Arch: runtime.GOARCH}
}

func (p Platform) String() string {
	return p.OS + "/" + p.Arch
}

func (p Platform) supported() bool {
	return (p.OS == "linux" || p.OS == "darwin" || p.OS == "windows") &&
		(p.Arch == "amd64" || p.Arch == "arm64")
}

type Migration struct {
	Version      int      `json:"version"`
	Path         string   `json:"path"`
	After        []string `json:"after,omitempty"`
	SchemaOwners []string `json:"schema_owners,omitempty"`
}

type HookDeclaration struct {
	Policy  *sdk.Policy         `json:"policy,omitempty"`
	Point   string              `json:"point"`
	Name    string              `json:"name"`
	Order   int                 `json:"order"`
	OnError sdk.HookErrorPolicy `json:"on_error"`
}

type SubscriptionDeclaration struct {
	Name  string `json:"name"`
	Event string `json:"event"`
}

type WorkerDeclaration struct {
	Name            string `json:"name"`
	IntervalSeconds int    `json:"interval_seconds"`
	Singleton       bool   `json:"singleton,omitempty"`
}

type UI struct {
	RPC        map[string]string `json:"rpc,omitempty"`
	Fields     sdk.Fields        `json:"fields,omitempty"`
	Policy     *sdk.Policy       `json:"policy,omitempty"`
	API        int               `json:"api"`
	Title      string            `json:"title"`
	Permission string            `json:"permission"`
	CSS        bool              `json:"css,omitempty"`
	Settings   map[string]string `json:"settings,omitempty"`
}

func (m Manifest) uiFiles() []string {
	if m.UI == nil {
		return nil
	}
	if m.UI.CSS {
		return []string{"ui/index.js", "ui/style.css"}
	}
	return []string{"ui/index.js"}
}

type Manifest struct {
	Automations    map[string]Automation        `json:"automations,omitempty"`
	Entities       map[string]Entity            `json:"entities,omitempty"`
	ContractStages map[string]sdk.ContractStage `json:"contract_stages,omitempty"`
	PaymentMethods map[string]string            `json:"payment_methods,omitempty"`
	Transactions   map[string]string            `json:"transactions,omitempty"`
	Routes         []HTTPRoute                  `json:"routes,omitempty"`
	Roles          []string                     `json:"roles,omitempty"`
	Rules          []sdk.Permission             `json:"rules,omitempty"`
	UI             *UI                          `json:"ui,omitempty"`
	Format         int                          `json:"format"`
	ID             string                       `json:"id"`
	Version        string                       `json:"version"`
	KernelAPI      string                       `json:"kernel_api"`
	Platform       Platform                     `json:"platform"`
	Requires       map[string]string            `json:"requires"`
	Conflicts      map[string]string            `json:"conflicts"`
	Hooks          []HookDeclaration            `json:"hooks,omitempty"`
	Subscriptions  []SubscriptionDeclaration    `json:"subscriptions,omitempty"`
	Workers        []WorkerDeclaration          `json:"workers,omitempty"`
	Permissions    []string                     `json:"permissions"`
	Migrations     []Migration                  `json:"migrations"`
	Files          map[string]string            `json:"files,omitempty"`
}

func validVersion(version string) bool {
	return versionPattern.MatchString(version) && semver.IsValid("v"+version)
}

func rangeMatches(constraint, version string) (bool, error) {
	if constraint == "*" {
		return true, nil
	}
	terms := strings.Fields(constraint)
	if len(terms) == 0 {
		return false, fmt.Errorf("empty version range")
	}
	matches := true
	for _, term := range terms {
		value := strings.TrimLeft(term, "<>=")
		if !validVersion(value) {
			return false, fmt.Errorf("invalid version in range %q", constraint)
		}
		comparison := semver.Compare("v"+version, "v"+value)
		switch term[:len(term)-len(value)] {
		case "", "=":
			matches = matches && comparison == 0
		case ">":
			matches = matches && comparison > 0
		case ">=":
			matches = matches && comparison >= 0
		case "<":
			matches = matches && comparison < 0
		case "<=":
			matches = matches && comparison <= 0
		default:
			return false, fmt.Errorf("invalid operator in range %q", constraint)
		}
	}
	return matches, nil
}

func (m Manifest) validate() error {
	switch {
	case m.Format != formatVersion:
		return fmt.Errorf("unsupported package format %d", m.Format)
	case !identifier.MatchString(m.ID):
		return fmt.Errorf("invalid extension id %q", m.ID)
	case !validVersion(m.Version):
		return fmt.Errorf("invalid extension version %q", m.Version)
	case !m.Platform.supported():
		return fmt.Errorf("unsupported extension platform %s", m.Platform)
	}
	if _, err := rangeMatches(m.KernelAPI, "1.0.0"); err != nil {
		return fmt.Errorf("kernel_api: %w", err)
	}
	for _, relations := range []map[string]string{m.Requires, m.Conflicts} {
		for id, constraint := range relations {
			if id == m.ID || !identifier.MatchString(id) {
				return fmt.Errorf("invalid related extension id %q", id)
			}
			if _, err := rangeMatches(constraint, "1.0.0"); err != nil {
				return fmt.Errorf("extension %s: %w", id, err)
			}
		}
	}
	if err := m.validateAccess(); err != nil {
		return err
	}
	permissions := make(map[string]bool)
	for _, permission := range m.Permissions {
		if !identifier.MatchString(permission) || permissions[permission] || permission == "extensions.manage" {
			return fmt.Errorf("invalid or duplicate requested permission %q", permission)
		}
		permissions[permission] = true
	}

	if err := m.validateEntities(permissions); err != nil {
		return err
	}
	if len(m.ContractStages) > 0 {
		if !permissions["sales.create"] {
			return fmt.Errorf("contract stages require sales.create")
		}
		reachable := map[string]bool{"": true}
		for code, stage := range m.ContractStages {
			if stage.Permission != "" && !permissions[stage.Permission] {
				return fmt.Errorf("undeclared stage permission %q", stage.Permission)
			}
			if !paymentCode.MatchString(code) || strings.TrimSpace(stage.Label) == "" || len([]rune(stage.Label)) > 100 || strings.ContainsRune(stage.Label, 0) {
				return fmt.Errorf("invalid contract stage %q", code)
			}
			for _, from := range stage.From {
				if _, ok := m.ContractStages[from]; from == code || (from != "" && !ok) {
					return fmt.Errorf("invalid transition %q to %q", from, code)
				}
			}
		}
		for changed := true; changed; {
			changed = false
			for code, stage := range m.ContractStages {
				if reachable[code] {
					continue
				}
				for _, from := range stage.From {
					if reachable[from] {
						reachable[code] = true
						changed = true
						break
					}
				}
			}
		}
		if len(reachable) != len(m.ContractStages)+1 {
			return fmt.Errorf("unreachable contract stage")
		}
	}
	if len(m.ContractStages) > 0 || len(m.PaymentMethods) > 0 || len(m.Transactions) > 0 {
		if _, ok := m.Requires["sales"]; !ok || len(m.ID) > 59 {
			return fmt.Errorf("payment methods and transactions require sales and a module ID up to 59 bytes")
		}
	}
	for code, label := range m.PaymentMethods {
		if !permissions["sales.pay"] || !paymentCode.MatchString(code) || strings.TrimSpace(label) == "" || len([]rune(label)) > 100 || strings.ContainsRune(label, 0) {
			return fmt.Errorf("invalid payment method or missing sales.pay: %s", code)
		}
	}
	for event, fn := range m.Transactions {
		needed := map[string]string{"sales.cash.v1": "sales.cash", "sales.stage.v1": "sales.create", "sales.created.v1": "sales.create", "sales.payment.v1": "sales.pay", "sales.terminated.v1": "sales.terminate"}[event]
		if needed == "" || !permissions[needed] || !functionName.MatchString(fn) || len(m.Migrations) == 0 {
			return fmt.Errorf("invalid transaction handler, missing permission or migration: %s", event)
		}
	}
	if err := validateRoutes(m.Routes, permissions); err != nil {
		return err
	}
	if ui := m.UI; ui != nil {
		if (ui.API != 1 && ui.API != 2) || (ui.API == 1 && len(ui.RPC) > 0) || !permissions[ui.Permission] || strings.TrimSpace(ui.Title) == "" || len(ui.Title) > 180 || len(ui.Settings) > 20 {
			return fmt.Errorf("invalid UI, expected api 1 or 2 (RPC requires 2) and a requested permission")
		}
		for method, perm := range ui.RPC {
			if !identifier.MatchString(method) || len(method) > 100 || !permissions[perm] {
				return fmt.Errorf("invalid RPC method or permission %q", method)
			}
		}
		for k, label := range ui.Settings {
			if !identifier.MatchString(k) || len(k) > 64 || len(label) > 180 || strings.TrimSpace(label) == "" {
				return fmt.Errorf("invalid UI setting %q", k)
			}
		}
	}
	hookNames := make(map[[2]string]bool)
	for _, hook := range m.Hooks {
		parts := hookPoint.FindStringSubmatch(hook.Point)
		if len(parts) != 2 {
			return fmt.Errorf("invalid hook point %q", hook.Point)
		}
		owner := parts[1]
		key := [2]string{hook.Point, hook.Name}
		if _, ok := m.Requires[owner]; !ok || !identifier.MatchString(hook.Name) ||
			!hook.OnError.Valid() || hookNames[key] {
			return fmt.Errorf("invalid or duplicate hook %q for %q", hook.Name, hook.Point)
		}
		hookNames[key] = true
	}

	subscriptions := make(map[string]bool)
	for _, sub := range m.Subscriptions {
		owner, valid := sdk.EventOwner(sub.Event)
		_, dependsOnOwner := m.Requires[owner]
		if !valid || (owner != m.ID && !dependsOnOwner) || !identifier.MatchString(sub.Name) || subscriptions[sub.Name] {
			return fmt.Errorf("invalid or duplicate subscription %q for %q", sub.Name, sub.Event)
		}
		subscriptions[sub.Name] = true
	}

	workers := make(map[string]bool)
	for _, worker := range m.Workers {
		if !identifier.MatchString(worker.Name) || workers[worker.Name] ||
			worker.IntervalSeconds <= 0 || worker.IntervalSeconds > math.MaxInt32 {
			return fmt.Errorf("invalid or duplicate worker %q", worker.Name)
		}
		workers[worker.Name] = true
	}

	if err := m.validateAutomations(subscriptions, workers); err != nil {
		return err
	}
	versions := make(map[int]bool)
	paths := make(map[string]bool)
	for _, migration := range m.Migrations {
		if migration.Version <= 0 || migration.Version > math.MaxInt32 || versions[migration.Version] {
			return fmt.Errorf("invalid or duplicate migration version %d", migration.Version)
		}
		if !migrationPath.MatchString(migration.Path) || paths[migration.Path] {
			return fmt.Errorf("invalid or duplicate migration path %q", migration.Path)
		}
		refs := make(map[sdk.MigrationID]bool, len(migration.After))
		for _, ref := range migration.After {
			id, err := sdk.ParseMigrationID(ref)
			if err != nil {
				return fmt.Errorf("migration %d: %w", migration.Version, err)
			}
			if refs[id] || (id.Module == m.ID && id.Version >= migration.Version) {
				return fmt.Errorf("migration %d: invalid or duplicate dependency %s", migration.Version, id)
			}
			refs[id] = true
		}
		owners := make(map[string]bool)
		for _, owner := range migration.SchemaOwners {
			if _, ok := m.Requires[owner]; !ok || owners[owner] {
				return fmt.Errorf("migration %d has invalid or duplicate schema owner %q", migration.Version, owner)
			}
			owners[owner] = true
		}
		versions[migration.Version] = true
		paths[migration.Path] = true
	}
	return nil
}

func (m Manifest) validateAccess() error {
	seen := map[string]bool{}
	check := func(code string) bool {
		if !identifier.MatchString(code) || !strings.HasPrefix(code, m.ID+".") || seen[code] || len(code) > 160 {
			return false
		}
		seen[code] = true
		return true
	}
	for _, role := range m.Roles {
		if !check(role) {
			return fmt.Errorf("invalid extension role %q", role)
		}
	}
	for _, rule := range m.Rules {
		if !check(rule.Key) || strings.TrimSpace(rule.Description) == "" {
			return fmt.Errorf("invalid extension rule %q", rule.Key)
		}
	}
	if m.UI != nil {
		for key, policy := range m.UI.Fields {
			if _, ok := m.UI.Settings[key]; !ok {
				return fmt.Errorf("unknown UI field %q", key)
			}
			if err := policy.Validate(); err != nil {
				return err
			}
		}
	}
	if m.UI != nil && m.UI.Policy != nil {
		if err := m.UI.Policy.Validate(); err != nil {
			return err
		}
	}
	for _, h := range m.Hooks {
		if h.Policy != nil {
			if err := h.Policy.Validate(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m Manifest) Validate() error { return m.validate() }
