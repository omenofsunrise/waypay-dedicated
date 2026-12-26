package sdk

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

// ExtraFields belong to the parent record and share its read and write permissions.
type ExtraFields map[string]string

var extraKey = regexp.MustCompile(`^wp:[a-z][a-z0-9_-]*(\.[a-z][a-z0-9_-]*)*:[a-z][a-z0-9_-]*$`)

func (f ExtraFields) JSON() (string, error) {
	if len(f) == 0 {
		return "{}", nil
	}
	for key, value := range f {
		if len(key) > 256 || !extraKey.MatchString(key) || strings.ContainsRune(value, 0) {
			return "", errors.New("invalid extension field")
		}
	}
	data, err := json.Marshal(f)
	if len(data) > 65536 {
		return "", errors.New("extension fields exceed 64 KiB")
	}
	return string(data), err
}
