package extensions

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

type Release struct {
	LockedExtension
	File        string `json:"file"`
	Description string `json:"description,omitempty"`
}

type Catalog struct {
	PlatformURL      string
	Instance         string
	ReportingKeyFile string
	Directory        string
	Key              ed25519.PublicKey
	Policy           Policy
	URL              string
}

type Change struct {
	Action  string `json:"action"`
	Module  string `json:"module"`
	Version string `json:"version,omitempty"`
}

func (c Change) Validate() error {
	if !identifier.MatchString(c.Module) {
		return errors.New("invalid extension ID")
	}
	switch c.Action {
	case "install", "update":
		if !validVersion(c.Version) {
			return errors.New("a specific extension version is required")
		}
	case "rollback":
		if c.Version != "" && !validVersion(c.Version) {
			return errors.New("invalid rollback version")
		}
	case "disable":
		if c.Version != "" {
			return errors.New("this action does not accept a version")
		}
	default:
		return errors.New("unknown extension action")
	}
	return nil
}

var artifactName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*\.wpmod$`)

var downloader = &http.Client{
	Timeout:       45 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (c Catalog) fetch(ctx context.Context, file string, limit int) ([]byte, error) {
	raw := c.URL
	central := raw == "platform"
	if central {
		if c.Instance == "" || strings.ContainsAny(c.Instance, "/\\?#") || c.Instance == "." || c.Instance == ".." || c.PlatformURL == "" || c.ReportingKeyFile == "" {
			return nil, errors.New("missing platform catalog credentials")
		}
		raw = c.PlatformURL + "/api/v1/instances/" + c.Instance + "/store/catalog.json"
	}
	base, err := url.Parse(raw)
	if err != nil || base.User != nil || base.Hostname() == "" || base.Fragment != "" ||
		(base.Scheme != "https" && !(base.Scheme == "http" && net.ParseIP(base.Hostname()).IsLoopback())) {
		return nil, errors.New("catalog URL requires HTTPS or loopback HTTP")
	}
	if file != "" {
		if !artifactName.MatchString(file) {
			return nil, errors.New("invalid artifact name")
		}
		base = base.ResolveReference(&url.URL{Path: file})
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return nil, errors.New("invalid catalog URL")
	}
	if central {
		data, err := os.ReadFile(c.ReportingKeyFile)
		value := strings.TrimSpace(string(data))
		if err != nil || !strings.HasPrefix(value, "wpr_") || len(value) != 47 {
			return nil, errors.New("invalid platform catalog credential")
		}
		req.Header.Set("Authorization", "Bearer "+value)
		req.Header.Set("X-Waypay-Platform", c.Policy.Platform.String())
	}
	resp, err := downloader.Do(req)
	if err != nil {
		return nil, errors.New("catalog download failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download rejected: HTTP %d", resp.StatusCode)
	}
	return readLimited(resp.Body, limit)
}

func (c Catalog) List(ctx context.Context) ([]Release, error) {
	data, err := c.fetch(ctx, "", 1<<20)
	if err != nil {
		return nil, err
	}
	var catalog struct {
		Releases []Release `json:"releases"`
	}
	if err := decode(data, &catalog); err != nil {
		return nil, err
	}
	seen := make(map[[2]string]bool)
	for _, entry := range catalog.Releases {
		key := [2]string{entry.ID, entry.Version}
		if seen[key] || !identifier.MatchString(entry.ID) || !validVersion(entry.Version) ||
			!digestPattern.MatchString(entry.SHA256) || !artifactName.MatchString(entry.File) {
			return nil, fmt.Errorf("invalid or duplicate catalog release %q %q", entry.ID, entry.Version)
		}
		seen[key] = true
	}
	slices.SortStableFunc(catalog.Releases, func(a, b Release) int {
		return semver.Compare("v"+b.Version, "v"+a.Version)
	})
	return catalog.Releases, nil
}

func (c Catalog) download(ctx context.Context, entry Release) (Package, error) {
	data, err := c.fetch(ctx, entry.File, maxArchiveSize)
	if err != nil {
		return Package{}, err
	}
	if checksum(data) != entry.SHA256 {
		return Package{}, errors.New("artifact digest mismatch")
	}
	pkg, err := Verify(data, c.Key)
	if err != nil {
		return Package{}, err
	}
	if lockedExtension(pkg) != entry.LockedExtension {
		return Package{}, errors.New("signed release identity differs from catalog")
	}
	if err := writeAtomic(c.Directory, packageFilename(pkg.SHA256), data); err != nil {
		return Package{}, err
	}
	return pkg, nil
}

func (c Catalog) Plan(ctx context.Context, current Lock, change Change, previous *LockedExtension) (Lock, error) {
	if err := change.Validate(); err != nil {
		return Lock{}, err
	}
	packages, err := ReadSet(c.Directory, current, c.Key, c.Policy)
	if err != nil {
		return Lock{}, err
	}
	selected := make(map[string]Package)
	for _, pkg := range packages {
		selected[pkg.Manifest.ID] = pkg
	}
	active, exists := selected[change.Module]
	if (change.Action == "install") == exists {
		return Lock{}, fmt.Errorf("action %s does not match installed state of %s", change.Action, change.Module)
	}
	if change.Action == "update" && semver.Compare("v"+change.Version, "v"+active.Manifest.Version) <= 0 {
		return Lock{}, errors.New("update requires a newer release")
	}
	if change.Action == "rollback" && change.Version != "" && semver.Compare("v"+change.Version, "v"+active.Manifest.Version) >= 0 {
		return Lock{}, errors.New("rollback requires an older release")
	}
	switch {
	case change.Action == "disable":
		delete(selected, change.Module)
	case change.Action == "rollback" && (change.Version == "" || previous != nil && change.Version == previous.Version):
		if previous == nil || previous.ID != change.Module || semver.Compare("v"+previous.Version, "v"+active.Manifest.Version) >= 0 {
			return Lock{}, errors.New("no previous version for this extension")
		}
		next := current
		next.Extensions = slices.Clone(current.Extensions)
		for i, entry := range next.Extensions {
			if entry.ID == change.Module {
				next.Extensions[i] = *previous
			}
		}
		_, err := ReadSet(c.Directory, next, c.Key, c.Policy)
		return next, err
	default:
		releases, err := c.List(ctx)
		if err != nil {
			return Lock{}, err
		}
		index := slices.IndexFunc(releases, func(r Release) bool {
			return r.ID == change.Module && r.Version == change.Version
		})
		if index < 0 {
			return Lock{}, errors.New("release not found in catalog")
		}
		target, err := c.download(ctx, releases[index])
		if err != nil {
			return Lock{}, err
		}
		selected[change.Module] = target
		resolver := dependencyResolver{catalog: c, releases: releases, cache: make(map[string]Package), remaining: 512}
		selected, err = resolver.resolve(ctx, selected)
		if err != nil {
			return Lock{}, err
		}
	}
	ordered := slices.Collect(maps.Values(selected))
	if err := c.Policy.validateAndOrder(ordered); err != nil {
		return Lock{}, err
	}
	result := Lock{Format: formatVersion, Platform: c.Policy.Platform, Extensions: make([]LockedExtension, 0, len(selected))}
	for _, id := range slices.Sorted(maps.Keys(selected)) {
		result.Extensions = append(result.Extensions, lockedExtension(selected[id]))
	}
	return result, nil
}

type dependencyResolver struct {
	catalog   Catalog
	releases  []Release
	cache     map[string]Package
	remaining int
}

func (r *dependencyResolver) resolve(ctx context.Context, selected map[string]Package) (map[string]Package, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	r.remaining--
	if r.remaining < 0 {
		return nil, errors.New("dependency resolution limit reached")
	}
	for _, name := range slices.Sorted(maps.Keys(selected)) {
		requires := selected[name].Manifest.Requires
		for _, id := range slices.Sorted(maps.Keys(requires)) {
			if _, builtin := r.catalog.Policy.Builtins[id]; builtin {
				continue
			}
			if _, present := selected[id]; present {
				continue
			}
			var lastErr error
			for _, entry := range r.releases {
				if entry.ID != id {
					continue
				}
				if ok, _ := rangeMatches(requires[id], entry.Version); !ok {
					continue
				}
				candidate, found := r.cache[entry.SHA256]
				if !found {
					var err error
					candidate, err = r.catalog.download(ctx, entry)
					if err != nil {
						return nil, fmt.Errorf("dependency %s: %w", id, err)
					}
					r.cache[entry.SHA256] = candidate
				}
				if lockedExtension(candidate) != entry.LockedExtension {
					return nil, errors.New("conflicting package identities")
				}
				next := maps.Clone(selected)
				next[id] = candidate
				resolved, err := r.resolve(ctx, next)
				if err == nil {
					return resolved, nil
				}
				if r.remaining <= 0 || ctx.Err() != nil {
					return nil, err
				}
				lastErr = err
			}
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, fmt.Errorf("%s requires unavailable dependency %s %s", name, id, requires[id])
		}
	}
	return selected, r.catalog.Policy.validateAndOrder(slices.Collect(maps.Values(selected)))
}
