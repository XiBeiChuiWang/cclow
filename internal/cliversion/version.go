// Package cliversion centralizes the version range semantics of CLI dependencies.
package cliversion

import (
	"fmt"
	semver "github.com/Masterminds/semver/v3"
	"regexp"
)

var versionToken = regexp.MustCompile(`(?:^|[^0-9A-Za-z])v?([0-9]+\.[0-9]+(?:\.[0-9]+)?(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?)(?:$|[^0-9A-Za-z])`)

func Validate(constraint string) error {
	if constraint == "" {
		return nil
	}
	if len(constraint) > 128 {
		return fmt.Errorf("version range exceeds 128 bytes")
	}
	_, e := semver.NewConstraint(constraint)
	return e
}
func Parse(output string) string {
	m := versionToken.FindStringSubmatch(output)
	if len(m) < 2 {
		return ""
	}
	v, e := semver.NewVersion(m[1])
	if e != nil {
		return ""
	}
	return v.String()
}
func Matches(version, constraint string) bool {
	if constraint == "" {
		return true
	}
	v, e := semver.NewVersion(version)
	if e != nil {
		return false
	}
	c, e := semver.NewConstraint(constraint)
	return e == nil && c.Check(v)
}
