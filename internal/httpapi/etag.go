package httpapi

import "strings"

func MatchesIfNoneMatch(value, etag string) bool {
	if value == "" {
		return false
	}
	for _, part := range strings.Split(value, ",") {
		tag := strings.TrimSpace(part)
		if tag == etag || tag == "*" {
			return true
		}
	}
	return false
}
