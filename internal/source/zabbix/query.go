package zabbix

import (
	"errors"
	"strings"
)

// Query selects items of one host by key.
type Query struct {
	Host     string
	Key      string
	Wildcard bool // Key contains "*": match with item.get search wildcards
}

var errQuery = errors.New(`zabbix: query must be "<host>:<item key>"`)

// ParseQuery parses "<host>:<key>", split at the first colon (host names
// contain none; keys may, e.g. vfs.fs.size[C:,pused]).
func ParseQuery(q string) (Query, error) {
	host, key, ok := strings.Cut(q, ":")
	host, key = strings.TrimSpace(host), strings.TrimSpace(key)
	if !ok || host == "" || key == "" {
		return Query{}, errQuery
	}
	return Query{Host: host, Key: key, Wildcard: strings.Contains(key, "*")}, nil
}
