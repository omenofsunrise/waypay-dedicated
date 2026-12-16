package extensions

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"waypay_dedicated/sdk"
)

const LockFilename = "extensions.lock.json"

type Policy struct {
	Platform  Platform
	KernelAPI string
	Builtins  map[string]string
}

func HostPolicy(modules []sdk.Module) Policy {
	builtins := make(map[string]string, len(modules))
	for _, module := range modules {
		manifest := module.Manifest()
		builtins[manifest.Name] = manifest.Version
	}
	return Policy{Platform: HostPlatform(), KernelAPI: sdk.ExtensionAPIVersion, Builtins: builtins}
}

type LockedExtension struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

type Lock struct {
	Format     int               `json:"format"`
	Platform   Platform          `json:"platform"`
	Extensions []LockedExtension `json:"extensions"`
}

func (l Lock) Digest() string {
	data, _ := json.Marshal(l)
	return checksum(data)
}

func Load(directory string, key ed25519.PublicKey, policy Policy) (Lock, error) {
	lock, _, err := load(directory, key, policy, false)
	return lock, err
}

func LoadForStartup(directory string, key ed25519.PublicKey, policy Policy) (Lock, []Package, error) {
	return load(directory, key, policy, true)
}

func load(directory string, key ed25519.PublicKey, policy Policy, collectMigrations bool) (Lock, []Package, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return Lock{}, nil, err
	}
	defer root.Close()
	data, err := readRoot(root, LockFilename, maxManifestSize)
	if err != nil {
		return Lock{}, nil, err
	}
	var lock Lock
	if err := decode(data, &lock); err != nil {
		return Lock{}, nil, err
	}
	if lock.Format != formatVersion || lock.Platform != policy.Platform || lock.Extensions == nil {
		return Lock{}, nil, fmt.Errorf("invalid lock format or platform, expected format %d for %s", formatVersion, policy.Platform)
	}
	packages, err := readPackages(root, lock, key, policy, collectMigrations)
	return lock, packages, err
}

func ReadSet(directory string, lock Lock, key ed25519.PublicKey, policy Policy) ([]Package, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if lock.Format != formatVersion || lock.Platform != policy.Platform || lock.Extensions == nil {
		return nil, errors.New("invalid extension lock")
	}
	return readPackages(root, lock, key, policy, true)
}

func readPackages(root *os.Root, lock Lock, key ed25519.PublicKey, policy Policy, collectMigrations bool) ([]Package, error) {
	packages := make([]Package, 0, len(lock.Extensions))
	ids := make(map[string]bool, len(lock.Extensions))
	for _, entry := range lock.Extensions {
		if !identifier.MatchString(entry.ID) || ids[entry.ID] || !validVersion(entry.Version) {
			return nil, fmt.Errorf("invalid or duplicate extension %q in lock", entry.ID)
		}
		ids[entry.ID] = true
		if !digestPattern.MatchString(entry.SHA256) {
			return nil, fmt.Errorf("extension %q has an invalid artifact digest", entry.ID)
		}
		archive, err := readRoot(root, packageFilename(entry.SHA256), maxArchiveSize)
		if err != nil {
			return nil, fmt.Errorf("load extension %s: %w", entry.ID, err)
		}
		pkg, err := verify(archive, key, collectMigrations)
		if err != nil {
			return nil, fmt.Errorf("verify extension %s: %w", entry.ID, err)
		}
		if entry != lockedExtension(pkg) {
			return nil, fmt.Errorf("extension %s does not match the pinned artifact", entry.ID)
		}
		packages = append(packages, pkg)
	}
	if err := policy.validateAndOrder(packages); err != nil {
		return nil, err
	}
	return packages, nil
}

func Store(directory string, paths []string, key ed25519.PublicKey, policy Policy) (Lock, error) {
	if err := os.MkdirAll(directory, 0750); err != nil {
		return Lock{}, err
	}
	packages := make([]Package, 0, len(paths))
	for _, path := range paths {
		archive, err := ReadArchive(path)
		if err != nil {
			return Lock{}, err
		}
		pkg, err := Verify(archive, key)
		if err != nil {
			return Lock{}, fmt.Errorf("verify %s: %w", path, err)
		}
		if err := writeAtomic(directory, packageFilename(pkg.SHA256), archive); err != nil {
			return Lock{}, err
		}
		packages = append(packages, pkg)
	}
	if err := policy.validateAndOrder(packages); err != nil {
		return Lock{}, err
	}

	lock := Lock{Format: formatVersion, Platform: policy.Platform, Extensions: make([]LockedExtension, 0, len(packages))}
	for _, pkg := range packages {
		lock.Extensions = append(lock.Extensions, lockedExtension(pkg))
	}
	sort.Slice(lock.Extensions, func(i, j int) bool {
		return lock.Extensions[i].ID < lock.Extensions[j].ID
	})
	return lock, SaveLock(directory, lock)
}

func SaveLock(directory string, lock Lock) error {
	data, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	if len(data)+1 > maxManifestSize {
		return errors.New("extension lock is too large")
	}
	if err := writeAtomic(directory, LockFilename, append(data, '\n')); err != nil {
		return err
	}
	return nil
}

func (p Policy) validateAndOrder(packages []Package) error {
	versions := make(map[string]string, len(p.Builtins)+len(packages))
	for id, version := range p.Builtins {
		versions[id] = version
	}
	external := make(map[string]Package, len(packages))
	for _, pkg := range packages {
		m := pkg.Manifest
		if _, exists := versions[m.ID]; exists {
			return fmt.Errorf("extension id %s is already present", m.ID)
		}
		if m.Platform != p.Platform {
			return fmt.Errorf("extension %s targets %s, expected %s", m.ID, m.Platform, p.Platform)
		}
		if matches, _ := rangeMatches(m.KernelAPI, p.KernelAPI); !matches {
			return fmt.Errorf("extension %s requires kernel API %s, instance uses %s", m.ID, m.KernelAPI, p.KernelAPI)
		}
		versions[m.ID] = m.Version
		external[m.ID] = pkg
	}

	for _, pkg := range packages {
		m := pkg.Manifest
		for id, constraint := range m.Requires {
			version, exists := versions[id]
			matches, _ := rangeMatches(constraint, version)
			if !exists || !matches {
				return fmt.Errorf("extension %s requires %s %s", m.ID, id, constraint)
			}
		}
		for id, constraint := range m.Conflicts {
			if version, exists := versions[id]; exists {
				if matches, _ := rangeMatches(constraint, version); matches {
					return fmt.Errorf("extension %s conflicts with %s %s", m.ID, id, version)
				}
			}
		}
	}

	const (
		visiting = 1
		visited  = 2
	)
	state := make(map[string]int, len(external))
	ordered := make([]Package, 0, len(packages))
	var visit func(string) error
	visit = func(id string) error {
		switch state[id] {
		case visiting:
			return fmt.Errorf("extension dependency cycle involving %s", id)
		case visited:
			return nil
		}
		state[id] = visiting
		for _, dependency := range slices.Sorted(maps.Keys(external[id].Manifest.Requires)) {
			if _, exists := external[dependency]; exists {
				if err := visit(dependency); err != nil {
					return err
				}
			}
		}
		state[id] = visited
		ordered = append(ordered, external[id])
		return nil
	}
	for _, pkg := range packages {
		if err := visit(pkg.Manifest.ID); err != nil {
			return err
		}
	}
	copy(packages, ordered)
	return nil
}

func lockedExtension(pkg Package) LockedExtension {
	return LockedExtension{ID: pkg.Manifest.ID, Version: pkg.Manifest.Version, SHA256: pkg.SHA256}
}

func packageFilename(digest string) string {
	return digest + ".wpmod"
}

func writeAtomic(directory, name string, data []byte) error {
	file, err := os.CreateTemp(directory, ".extensions-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(directory, name))
}
