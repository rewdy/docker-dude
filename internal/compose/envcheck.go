package compose

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/rewdy/docker-dude/internal/runner"
)

// EnvProblem describes why a stack's compose files cannot be acted on safely.
type EnvProblem struct {
	Unset  []string // variables referenced but not set in this environment
	BadRef []string // resolved image references that are blank or malformed
}

// OK reports whether nothing is wrong.
func (p EnvProblem) OK() bool { return len(p.Unset) == 0 && len(p.BadRef) == 0 }

// Message is the plain-English explanation shown to the user.
func (p EnvProblem) Message() string {
	switch {
	case len(p.Unset) > 0:
		names := strings.Join(p.Unset, ", ")
		verb, noun := "is", "variable"
		if len(p.Unset) > 1 {
			verb, noun = "are", "variables"
		}
		return fmt.Sprintf("Compose needs the %s %s, which %s not set where docker-dude was started. "+
			"Without it the image names come out blank. Set it and start docker-dude again.", noun, names, verb)
	case len(p.BadRef) > 0:
		return fmt.Sprintf("Compose resolved a blank or malformed image name (%s). "+
			"A variable in the compose files is probably not set where docker-dude was started.",
			strings.Join(p.BadRef, ", "))
	}
	return ""
}

var unsetVarRE = regexp.MustCompile(`The "([^"]+)" variable is not set`)

// ParseUnsetVars extracts variable names from compose's warnings, which look like
//
//	level=warning msg="The \"NAME\" variable is not set. Defaulting to a blank string."
//
// The names are returned sorted and de-duplicated.
func ParseUnsetVars(stderr string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range unsetVarRE.FindAllStringSubmatch(strings.ReplaceAll(stderr, `\"`, `"`), -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	sort.Strings(out)
	return out
}

// BadImageRefs returns the entries of `compose config --images` output that
// cannot be real references: empty, or starting with "/" (a registry prefix that
// resolved to nothing), or containing whitespace.
func BadImageRefs(imagesOut string) []string {
	var bad []string
	for line := range strings.SplitSeq(imagesOut, "\n") {
		ref := strings.TrimSpace(line)
		if ref == "" {
			continue
		}
		if strings.HasPrefix(ref, "/") || strings.ContainsAny(ref, " \t") {
			bad = append(bad, ref)
		}
	}
	return bad
}

// CheckEnv resolves the stack's compose files and reports unset variables or
// malformed image names. It changes nothing. A failure to run compose at all is
// returned as an error, since "unknown" must not be read as "fine".
func CheckEnv(ctx context.Context, ex runner.Executor, s Stack) (EnvProblem, runner.Result, error) {
	res := ex.Run(ctx, s.Args("config", "--images")...)
	p := EnvProblem{Unset: ParseUnsetVars(res.Stderr)}
	if !res.OK() {
		if len(p.Unset) > 0 {
			return p, res, nil
		}
		return p, res, fmt.Errorf("could not read the compose files: %s", firstLine(res.Stderr))
	}
	p.BadRef = BadImageRefs(res.Stdout)
	return p, res, nil
}

// Short is a one-line-ish banner naming the problem and what it disables.
func (p EnvProblem) Short() string {
	switch {
	case len(p.Unset) > 0:
		noun := "Variable"
		verb := "is"
		if len(p.Unset) > 1 {
			noun, verb = "Variables", "are"
		}
		return fmt.Sprintf("%s %s %s not set: pulls, builds and recreates are disabled until docker-dude is started with %s set.",
			noun, strings.Join(p.Unset, ", "), verb, map[bool]string{true: "them", false: "it"}[len(p.Unset) > 1])
	case len(p.BadRef) > 0:
		return fmt.Sprintf("Blank image name (%s): pulls, builds and recreates are disabled. A variable in the compose files is probably not set.",
			strings.Join(p.BadRef, ", "))
	}
	return ""
}

// Tight is the shortest useful form, for a pane with room for a single row. It
// leads with the variable name, since that is what the user has to act on.
func (p EnvProblem) Tight() string {
	switch {
	case len(p.Unset) > 0:
		return strings.Join(p.Unset, ", ") + " not set: refresh disabled"
	case len(p.BadRef) > 0:
		return strings.Join(p.BadRef, ", ") + " blank: refresh disabled"
	}
	return ""
}
