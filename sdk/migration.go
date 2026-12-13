package sdk

import (
	"fmt"
	"strconv"
	"strings"
)

type Migration struct {
	Version      int
	Name         string
	UpSQL        string
	DownSQL      string
	After        []string
	SchemaOwners []string
}

type MigrationID struct {
	Module  string
	Version int
}

func (id MigrationID) String() string {
	return id.Module + "/" + strconv.Itoa(id.Version)
}

func ParseMigrationID(ref string) (MigrationID, error) {
	module, version, ok := strings.Cut(ref, "/")
	number, err := strconv.ParseInt(version, 10, 32)
	if !ok || module == "" || strings.ContainsAny(module, " \t\r\n") ||
		err != nil || number <= 0 || strconv.FormatInt(number, 10) != version {
		return MigrationID{}, fmt.Errorf("invalid migration reference %q, expected module/version", ref)
	}
	return MigrationID{Module: module, Version: int(number)}, nil
}

type MigrationRunner interface {
	Register(migrations ...Migration) error
}
