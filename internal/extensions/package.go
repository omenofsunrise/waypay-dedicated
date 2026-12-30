package extensions

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"waypay_dedicated/sdk"
)

const (
	manifestName     = "manifest.json"
	signatureName    = "manifest.sig"
	executableName   = "module"
	maxManifestSize  = 64 << 10
	maxArchiveSize   = 64 << 20
	maxMigrationSize = 4 << 20
	maxFiles         = 128
)

type Package struct {
	rpc        *callback
	UIAssets   map[string]string
	Manifest   Manifest
	SHA256     string
	migrations []sdk.Migration
	binary     []byte
}

func PublicKey(data []byte) (ed25519.PublicKey, error) {
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "PUBLIC KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("expected an Ed25519 public key in PKIX PEM format")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("public key must be Ed25519")
	}
	return key, nil
}

func PrivateKey(data []byte) (ed25519.PrivateKey, error) {
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("expected an Ed25519 private key in PKCS#8 PEM format")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("private key must be Ed25519")
	}
	return key, nil
}

func ReadArchive(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readRegular(file, maxArchiveSize)
}

func Pack(source *os.Root, executablePath string, key ed25519.PrivateKey) ([]byte, error) {
	if len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid Ed25519 signing key")
	}
	manifest, err := ReadSource(source)
	if err != nil {
		return nil, err
	}
	return packManifest(source, executablePath, key, manifest)
}

// PackNative builds a development artifact for this machine without rewriting the source.
func PackNative(source *os.Root, executablePath string, key ed25519.PrivateKey) ([]byte, error) {
	if len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid Ed25519 signing key")
	}
	manifest, err := ReadSource(source)
	if err != nil {
		return nil, err
	}
	manifest.Platform = HostPlatform()
	return packManifest(source, executablePath, key, manifest)
}

func packManifest(source *os.Root, executablePath string, key ed25519.PrivateKey, manifest Manifest) ([]byte, error) {
	if len(manifest.Migrations)+len(manifest.uiFiles())+3 > maxFiles {
		return nil, errors.New("too many files in extension package")
	}
	if len(manifest.Files) != 0 {
		return nil, errors.New("pack calculates checksums for all files")
	}
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	manifest.Files = make(map[string]string, len(manifest.Migrations)+1)
	add := func(name string, data []byte) error {
		file, err := writer.Create(name)
		if err != nil {
			return err
		}
		_, err = file.Write(data)
		return err
	}
	binary, err := ReadArchive(executablePath)
	if err != nil {
		return nil, err
	}
	if err := checkExecutable(binary, manifest.Platform); err != nil {
		return nil, err
	}
	if err := add(executableName, binary); err != nil {
		return nil, err
	}
	total := len(binary)
	manifest.Files[executableName] = checksum(binary)
	for _, migration := range manifest.Migrations {
		sql, err := readRoot(source, migration.Path, maxMigrationSize)
		if err != nil {
			return nil, err
		}
		total += len(sql)
		if total > maxArchiveSize || len(bytes.TrimSpace(sql)) == 0 {
			return nil, fmt.Errorf("invalid payload size for %s", migration.Path)
		}
		if err := add(migration.Path, sql); err != nil {
			return nil, err
		}
		manifest.Files[migration.Path] = checksum(sql)
	}
	for _, name := range manifest.uiFiles() {
		body, err := readRoot(source, name, 2<<20)
		total += len(body)
		if err != nil || total > maxArchiveSize || len(bytes.TrimSpace(body)) == 0 || !utf8.Valid(body) {
			return nil, fmt.Errorf("invalid UI asset %s", name)
		}
		if err := add(name, body); err != nil {
			return nil, err
		}
		manifest.Files[name] = checksum(body)
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		return nil, err
	}
	if len(data) > maxManifestSize {
		return nil, errors.New("package manifest is too large")
	}
	if err := add(manifestName, data); err != nil {
		return nil, err
	}
	if err := add(signatureName, ed25519.Sign(key, data)); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if archive.Len() > maxArchiveSize {
		return nil, errors.New("extension archive is too large")
	}
	return archive.Bytes(), nil
}

func Verify(archive []byte, key ed25519.PublicKey) (Package, error) {
	return verify(archive, key, false)
}

func verify(archive []byte, key ed25519.PublicKey, collectMigrations bool) (Package, error) {
	if len(key) != ed25519.PublicKeySize || len(archive) > maxArchiveSize {
		return Package{}, errors.New("invalid extension archive size or verification key")
	}
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return Package{}, err
	}
	if len(reader.File) > maxFiles {
		return Package{}, errors.New("too many files in extension package")
	}
	files := make(map[string]*zip.File)
	for _, file := range reader.File {
		if files[file.Name] != nil || !file.Mode().IsRegular() {
			return Package{}, fmt.Errorf("duplicate or non-regular archive entry %q", file.Name)
		}
		files[file.Name] = file
	}
	data, err := readZip(files[manifestName], maxManifestSize)
	if err != nil {
		return Package{}, fmt.Errorf("read manifest: %w", err)
	}
	signature, err := readZip(files[signatureName], ed25519.SignatureSize)
	if err != nil || !ed25519.Verify(key, data, signature) {
		return Package{}, errors.New("invalid extension manifest signature")
	}

	var manifest Manifest
	if err := decode(data, &manifest); err != nil {
		return Package{}, err
	}
	if err := manifest.validate(); err != nil {
		return Package{}, err
	}
	if len(files) != len(manifest.Files)+2 || len(manifest.Files) != len(manifest.Migrations)+len(manifest.uiFiles())+1 {
		return Package{}, errors.New("extension archive does not match the manifest file list")
	}
	binary, err := verifyFile(files[executableName], manifest.Files[executableName], maxArchiveSize)
	if err != nil {
		return Package{}, fmt.Errorf("verify module: %w", err)
	}
	if err := checkExecutable(binary, manifest.Platform); err != nil {
		return Package{}, err
	}
	total := len(binary)
	var migrations []sdk.Migration
	for _, migration := range manifest.Migrations {
		limit := min(maxMigrationSize, maxArchiveSize-total)
		sql, err := verifyFile(files[migration.Path], manifest.Files[migration.Path], limit)
		if err != nil {
			return Package{}, fmt.Errorf("verify %s: %w", migration.Path, err)
		}
		if len(bytes.TrimSpace(sql)) == 0 {
			return Package{}, fmt.Errorf("empty migration %s", migration.Path)
		}
		total += len(sql)
		if collectMigrations {
			migrations = append(migrations, sdk.Migration{
				Version: migration.Version, Name: migration.Path, UpSQL: string(sql), After: migration.After, SchemaOwners: migration.SchemaOwners,
			})
		}
	}
	pkg := Package{Manifest: manifest, SHA256: checksum(archive), migrations: migrations}
	if manifest.UI != nil {
		pkg.UIAssets = map[string]string{}
		for _, name := range manifest.uiFiles() {
			body, err := verifyFile(files[name], manifest.Files[name], min(2<<20, maxArchiveSize-total))
			if err != nil || len(bytes.TrimSpace(body)) == 0 || !utf8.Valid(body) {
				return Package{}, fmt.Errorf("invalid UI asset %s", name)
			}
			total += len(body)
			if collectMigrations {
				pkg.UIAssets[name] = string(body)
			}
		}
	}
	if collectMigrations {
		pkg.binary = binary
	}
	return pkg, nil
}

func verifyFile(file *zip.File, digest string, limit int) ([]byte, error) {
	if !digestPattern.MatchString(digest) {
		return nil, errors.New("missing or invalid SHA-256 checksum")
	}
	data, err := readZip(file, limit)
	if err != nil {
		return nil, err
	}
	if checksum(data) != digest {
		return nil, errors.New("SHA-256 checksum mismatch")
	}
	return data, nil
}

func readZip(file *zip.File, limit int) ([]byte, error) {
	if file == nil {
		return nil, errors.New("missing archive entry")
	}
	if file.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("archive entry %q exceeds size limit", file.Name)
	}
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return readLimited(reader, limit)
}

func readRoot(root *os.Root, name string, limit int) ([]byte, error) {
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readRegular(file, limit)
}

func readRegular(file *os.File, limit int) ([]byte, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > int64(limit) {
		return nil, fmt.Errorf("invalid file type or size for %s", file.Name())
	}
	return readLimited(file, limit)
}

func readLimited(reader io.Reader, limit int) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, errors.New("file exceeds size limit")
	}
	return data, nil
}

func decode(data []byte, target any) error {
	reader := json.NewDecoder(bytes.NewReader(data))
	reader.DisallowUnknownFields()
	if err := reader.Decode(target); err != nil {
		return err
	}
	if err := reader.Decode(new(any)); err != io.EOF {
		return errors.New("unexpected data after JSON object")
	}
	return nil
}

func checksum(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}
