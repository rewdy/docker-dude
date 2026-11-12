package compose

import (
	"reflect"
	"testing"
)

func TestStackBaseCarriesFilesAndDirectory(t *testing.T) {
	s := Stack{
		Name:        "p",
		ConfigFiles: []string{"/w/docker-compose.yml", "/w/docker-compose.local.yml"},
		ProjectDir:  "/w",
	}
	want := []string{"compose", "-p", "p",
		"-f", "/w/docker-compose.yml", "-f", "/w/docker-compose.local.yml",
		"--project-directory", "/w"}
	if got := s.Base(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	if got := s.Args("pull", "web"); !reflect.DeepEqual(got, append(want, "pull", "web")) {
		t.Fatalf("Args: %v", got)
	}
}

// Paths with spaces stay single argv elements: nothing is joined into a string.
func TestStackBaseKeepsPathsWithSpacesWhole(t *testing.T) {
	s := Stack{Name: "my stack", ConfigFiles: []string{"/Users/a b/My Project/compose.yaml"}}
	got := s.Base()
	want := []string{"compose", "-p", "my stack", "-f", "/Users/a b/My Project/compose.yaml",
		"--project-directory", "/Users/a b/My Project"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestStackDirPrefersRecordedThenFirstFile(t *testing.T) {
	s := Stack{ConfigFiles: []string{"/a/x.yml", "/b/y.yml"}}
	if s.Dir() != "/a" {
		t.Fatalf("falls back to the first file's directory, got %q", s.Dir())
	}
	s.ProjectDir = "/elsewhere"
	if s.Dir() != "/elsewhere" {
		t.Fatalf("recorded directory wins, got %q", s.Dir())
	}
	if (Stack{}).Dir() != "" {
		t.Fatal("no files and no directory: empty")
	}
}

// Without files there is nothing to pass; compose must fall back to its own
// discovery rather than receive a dangling --project-directory.
func TestStackBaseWithoutFiles(t *testing.T) {
	got := Stack{Name: "p"}.Base()
	if !reflect.DeepEqual(got, []string{"compose", "-p", "p"}) {
		t.Fatalf("got %v", got)
	}
}

func TestContainersCarryImageIDAndWorkingDir(t *testing.T) {
	cs, err := ParseContainers(fixture(t, "ps_fx.ndjson"))
	if err != nil || len(cs) != 3 {
		t.Fatalf("cs=%d err=%v", len(cs), err)
	}
	by := map[string]Container{}
	for _, c := range cs {
		by[c.Service] = c
	}
	if got := by["old"].ImageID; len(got) != len("sha256:")+64 || got[:7] != "sha256:" {
		t.Fatalf("image id label not parsed: %q", got)
	}
	if by["web"].ImageID == by["old"].ImageID {
		t.Fatal("different services must carry different image ids")
	}
	if ProjectDirOf(cs) != "/tmp/dd-fx" {
		t.Fatalf("working dir: %q", ProjectDirOf(cs))
	}
	if ProjectDirOf(nil) != "" {
		t.Fatal("no containers: empty")
	}
}
