package version

import (
	"regexp"
	"strconv"
	"strings"
)

// releaseShape is a version the comparison understands: a dotted numeric
// core with an optional suffix. Everything else ("dev", "(devel)", "")
// is not comparable.
var releaseShape = regexp.MustCompile(`^v?(\d+)\.(\d+)(?:\.(\d+))?(.*)$`)

// describeSuffix is what `git describe` appends to a build made after a
// tag: -<commits since the tag>-g<hash>, optionally -dirty.
var describeSuffix = regexp.MustCompile(`^-(\d+)-g[0-9a-f]+(-dirty)?$`)

// brewRevision is Homebrew's packaging revision (0.128.1_1): the same
// release, repackaged.
var brewRevision = regexp.MustCompile(`^_\d+$`)

// parsed is a version reduced to what ordering needs.
type parsed struct {
	core [3]int
	// rank orders builds of one core: a pre-release (-rc.1) before the
	// release, the release, then builds made after it.
	rank int
	// after is the commit count of a build made after the release.
	after int
	// pre is the pre-release label, compared as text between two of them.
	pre string
}

const (
	rankPre = iota
	rankRelease
	rankAfter
)

func parse(v string) (parsed, bool) {
	m := releaseShape.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return parsed{}, false
	}
	var p parsed
	for i := range 3 {
		if m[i+1] == "" {
			continue
		}
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return parsed{}, false
		}
		p.core[i] = n
	}
	suffix := m[4]
	switch {
	case suffix == "" || brewRevision.MatchString(suffix):
		p.rank = rankRelease
	case describeSuffix.MatchString(suffix):
		p.rank = rankAfter
		p.after, _ = strconv.Atoi(describeSuffix.FindStringSubmatch(suffix)[1])
	case suffix == "-next" || suffix == "-dirty" || strings.HasPrefix(suffix, "+"):
		// A goreleaser snapshot ({{.Tag}}-next), a dirty tree at the tag,
		// or build metadata: built from the release's code or later.
		p.rank = rankAfter
	case strings.HasPrefix(suffix, "-"):
		p.rank, p.pre = rankPre, suffix[1:]
	default:
		return parsed{}, false
	}
	return p, true
}

// Compare orders two tokenops versions: -1 when a is older than b, 0 when
// they are the same release, 1 when a is newer. ok is false when either is
// not a release version (a "dev" build, an empty or unreadable string): an
// unknown is never ordered by guesswork.
//
// It reads what tokenops builds report: 0.129.0, v0.129.0, a Homebrew
// revision (0.128.1_1, the same release), a pre-release (0.130.0-rc.1,
// before 0.130.0) and a build made after a tag (v0.124.0-3-g73d4980f,
// after 0.124.0).
func Compare(a, b string) (cmp int, ok bool) {
	pa, okA := parse(a)
	pb, okB := parse(b)
	if !okA || !okB {
		return 0, false
	}
	for i := range pa.core {
		if c := order(pa.core[i], pb.core[i]); c != 0 {
			return c, true
		}
	}
	if c := order(pa.rank, pb.rank); c != 0 {
		return c, true
	}
	switch pa.rank {
	case rankAfter:
		return order(pa.after, pb.after), true
	case rankPre:
		return strings.Compare(pa.pre, pb.pre), true
	}
	return 0, true
}

func order(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
