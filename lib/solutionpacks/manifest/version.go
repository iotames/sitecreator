package manifest

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Version 是语义版本。
type Version struct {
	Major int
	Minor int
	Patch int
}

var strictVersion = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

// ParseVersion 解析严格语义版本 major.minor.patch。
func ParseVersion(raw string) (Version, error) {
	matches := strictVersion.FindStringSubmatch(strings.TrimSpace(raw))
	if matches == nil {
		return Version{}, fmt.Errorf("manifest: version %q must be semver major.minor.patch", raw)
	}
	major, _ := strconv.Atoi(matches[1])
	minor, _ := strconv.Atoi(matches[2])
	patch, _ := strconv.Atoi(matches[3])
	return Version{Major: major, Minor: minor, Patch: patch}, nil
}

// String 返回规范语义版本字符串。
func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// CompareVersions 返回 -1/0/1。
func CompareVersions(a, b Version) int {
	switch {
	case a.Major != b.Major:
		return compareInt(a.Major, b.Major)
	case a.Minor != b.Minor:
		return compareInt(a.Minor, b.Minor)
	default:
		return compareInt(a.Patch, b.Patch)
	}
}

func compareInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

type comparator struct {
	op      string
	version Version
}

// Range 是语义版本约束，支持 >=、>、<=、<、=、^、~ 与逗号/空格分隔的合取；空串或 * 表示任意版本。
type Range struct {
	raw         string
	comparators []comparator
}

// ParseRange 解析版本范围。
func ParseRange(raw string) (Range, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "*" {
		return Range{raw: "*"}, nil
	}
	tokens := strings.FieldsFunc(trimmed, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
	comparators := make([]comparator, 0, len(tokens))
	for _, token := range tokens {
		if token == "" {
			continue
		}
		if token == "*" {
			continue
		}
		op := "="
		rest := token
		for _, prefix := range []string{">=", "<=", ">", "<", "=", "^", "~"} {
			if strings.HasPrefix(token, prefix) {
				op = prefix
				rest = strings.TrimPrefix(token, prefix)
				break
			}
		}
		version, err := ParseVersion(rest)
		if err != nil {
			return Range{}, fmt.Errorf("manifest: invalid version range %q: %w", raw, err)
		}
		comparators = append(comparators, comparator{op: op, version: version})
	}
	return Range{raw: trimmed, comparators: comparators}, nil
}

// Match 判断版本是否满足范围。
func (r Range) Match(version Version) bool {
	for _, c := range r.comparators {
		if !c.match(version) {
			return false
		}
	}
	return true
}

// MatchString 判断版本字符串是否满足范围。
func (r Range) MatchString(raw string) (bool, error) {
	version, err := ParseVersion(raw)
	if err != nil {
		return false, err
	}
	return r.Match(version), nil
}

// String 返回原始约束文本。
func (r Range) String() string {
	if r.raw == "" {
		return "*"
	}
	return r.raw
}

func (c comparator) match(version Version) bool {
	switch c.op {
	case ">=":
		return CompareVersions(version, c.version) >= 0
	case ">":
		return CompareVersions(version, c.version) > 0
	case "<=":
		return CompareVersions(version, c.version) <= 0
	case "<":
		return CompareVersions(version, c.version) < 0
	case "=":
		return CompareVersions(version, c.version) == 0
	case "^":
		if CompareVersions(version, c.version) < 0 {
			return false
		}
		upper := Version{Major: c.version.Major + 1}
		if c.version.Major == 0 && c.version.Minor > 0 {
			upper = Version{Minor: c.version.Minor + 1}
		} else if c.version.Major == 0 && c.version.Minor == 0 {
			upper = Version{Patch: c.version.Patch + 1}
		}
		return CompareVersions(version, upper) < 0
	case "~":
		if CompareVersions(version, c.version) < 0 {
			return false
		}
		upper := Version{Major: c.version.Major, Minor: c.version.Minor + 1}
		return CompareVersions(version, upper) < 0
	default:
		return false
	}
}
