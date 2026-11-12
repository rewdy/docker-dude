package compose

import "path/filepath"

// Dir returns the stack's project directory: the one recorded from its
// containers when known, otherwise the directory of its first compose file
// (compose's own default).
func (s Stack) Dir() string {
	if s.ProjectDir != "" {
		return s.ProjectDir
	}
	if len(s.ConfigFiles) > 0 {
		return filepath.Dir(s.ConfigFiles[0])
	}
	return ""
}

// Base returns the compose prefix that lets any command find this stack's files
// regardless of the app's working directory:
//
//	compose -p NAME -f FILE... --project-directory DIR
//
// `restart` and `pause` work from the project label alone, but `pull`, `build`
// and `up` need the files. Without them compose looks in the current directory.
func (s Stack) Base() []string {
	a := []string{"compose", "-p", s.Name}
	for _, f := range s.ConfigFiles {
		a = append(a, "-f", f)
	}
	if d := s.Dir(); d != "" && len(s.ConfigFiles) > 0 {
		a = append(a, "--project-directory", d)
	}
	return a
}

// Args is Base followed by a verb and its arguments.
func (s Stack) Args(verb string, extra ...string) []string {
	a := s.Base()
	a = append(a, verb)
	return append(a, extra...)
}

// ProjectDirOf returns the working directory recorded on the first container
// that has one, or "" when none do.
func ProjectDirOf(cs []Container) string {
	for _, c := range cs {
		if c.WorkingDir != "" {
			return c.WorkingDir
		}
	}
	return ""
}

// CommandLine renders a command for this stack as a copy-pasteable shell line.
func (s Stack) CommandLine(verb string, extra ...string) string {
	return Step{Args: s.Args(verb, extra...)}.CommandLine()
}
