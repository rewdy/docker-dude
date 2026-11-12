// Package explain holds plain-English explanations shown by the `?` overlay.
package explain

import "strings"

// Entry is one explanation: a title and a short body.
type Entry struct {
	Title string
	Body  string
}

// Keys for actions, states and panes. Every key has an entry; a test enforces it.
const (
	ActionRestart    = "action:restart"
	ActionPause      = "action:pause"
	ActionUnpause    = "action:unpause"
	ActionDown       = "action:down"
	ActionDownVolume = "action:down-volumes"
	ActionShell      = "action:shell"

	StateRunning = "state:running"
	StatePaused  = "state:paused"
	StateExited  = "state:exited"
	StateRestart = "state:restarting"
	StateCreated = "state:created"
	StateDead    = "state:dead"
	StateUnknown = "state:unknown"

	PaneStacks     = "pane:stacks"
	PaneContainers = "pane:containers"
	PaneLog        = "pane:log"

	HealthUnhealthy = "health:unhealthy"
	HealthStarting  = "health:starting"
	ContainerRun    = "container:run"
)

// ActionKeys lists every action key.
var ActionKeys = []string{ActionRestart, ActionPause, ActionUnpause, ActionDown, ActionDownVolume, ActionShell}

// StateKeys lists every container state key.
var StateKeys = []string{StateRunning, StatePaused, StateExited, StateRestart, StateCreated, StateDead, StateUnknown}

// PaneKeys lists every pane key.
var PaneKeys = []string{PaneStacks, PaneContainers, PaneLog}

var entries = map[string]Entry{
	ActionRestart:    {"Restart", "Stops and starts the container again, keeping its data and settings. It does not re-pull the image or rebuild, so it will not pick up a newer image or changed Dockerfile."},
	ActionPause:      {"Pause", "Freezes every process in the container in place. Memory is kept; nothing runs and nothing is lost. Use Unpause to carry on exactly where it stopped."},
	ActionUnpause:    {"Unpause", "Resumes a paused container exactly where it was frozen."},
	ActionDown:       {"Down", "Stops and removes this stack's containers and the networks it created. Your volumes (databases, uploaded files) are KEPT, so `up` later brings the same data back. Images stay on disk too. A dry run shows exactly what will go."},
	ActionDownVolume: {"Down + delete volumes", "Everything `down` does, and also DELETES the stack's named volumes. That is where databases and uploaded files usually live, and it cannot be undone. You must type the stack name to confirm."},
	ActionShell:      {"Shell", "Opens an interactive shell inside the running container (bash if it has one, otherwise sh) so you can look around. Type `exit` to come back here. Changes you make inside are lost when the container is recreated."},

	StateRunning: {"Running", "The container is up. Actions available: restart, pause, shell, down."},
	StatePaused:  {"Paused", "Frozen in place and using no CPU. Unpause to resume it."},
	StateExited:  {"Exited", "The container stopped, either because it finished or because it crashed. Restart to run it again. If it keeps exiting, check its logs for the error."},
	StateRestart: {"Restarting", "The container keeps crashing and Docker is restarting it because of its restart policy. Look at the logs to find out why."},
	StateCreated: {"Created", "The container exists but has never been started."},
	StateDead:    {"Dead", "Docker could not fully remove this container. Removing it with `down` usually clears it."},
	StateUnknown: {"Unknown state", "Docker reported a state this tool does not recognise."},

	PaneStacks:     {"Stacks", "A stack is one docker compose project: a group of containers started together from a compose file. Pick one to see its containers."},
	PaneContainers: {"Containers", "The services in the selected stack. Each row is one container, with the image it runs, its state and the ports it publishes on your machine (host>container)."},
	PaneLog:        {"Command log", "Every Docker command this tool runs for you, exactly as you could type it in a terminal. Copy any of them to learn the CLI."},

	HealthUnhealthy: {"Unhealthy", "The container is running but its health check is failing, so the app inside is probably broken even though the process is alive."},
	HealthStarting:  {"Health: starting", "The container is running and Docker is still waiting for its first passing health check."},
	ContainerRun:    {"One-off container", "Started with `docker compose run`, not by `up`. It is not part of the normal stack and is often left behind after a debugging session."},
}

// For returns the entry for key, and whether one exists.
func For(key string) (Entry, bool) {
	e, ok := entries[key]
	return e, ok
}

// ForState maps a Docker container state to its explainer key.
func ForState(state string) string {
	switch state {
	case "running":
		return StateRunning
	case "paused":
		return StatePaused
	case "exited":
		return StateExited
	case "restarting":
		return StateRestart
	case "created":
		return StateCreated
	case "dead":
		return StateDead
	default:
		return StateUnknown
	}
}

// Failure turns a failed command's stderr into a one-sentence plain-English
// summary. The raw output is always shown alongside it, so an unrecognised
// error still gets an honest, generic summary rather than a guess.
func Failure(stderr string) string {
	text, _ := Summarize(stderr)
	return text
}

// Summarize is Failure plus whether the error was recognised, so callers can
// substitute their own wording for an unrecognised one.
func Summarize(stderr string) (text string, known bool) {
	text = summarize(strings.ToLower(stderr))
	return text, text != genericFailure
}

const genericFailure = "Docker reported an error. The exact output is below."

func summarize(s string) string {
	switch {
	case strings.Contains(s, "cannot connect to the docker daemon"),
		strings.Contains(s, "is the docker daemon running"):
		return "Docker isn't running. Start Docker Desktop and try again."
	case strings.Contains(s, "no such service"), strings.Contains(s, "no service selected"):
		return "That service isn't defined in this stack's compose files."
	case strings.Contains(s, "no such container"):
		return "That container no longer exists. It may have been removed; the list will refresh."
	case strings.Contains(s, "port is already allocated"), strings.Contains(s, "address already in use"):
		return "Another program or container is already using that port."
	case strings.Contains(s, "is not running"), strings.Contains(s, "is paused"):
		return "The container isn't running. Start the stack first, or unpause it."
	case strings.Contains(s, "permission denied"):
		return "Docker refused permission. Check that your user can run docker."
	case strings.Contains(s, "no configuration file provided"), strings.Contains(s, "no such file or directory"):
		return "Docker couldn't find the compose file. It may have moved or been deleted."
	case strings.Contains(s, "executable file not found"), strings.Contains(s, "oci runtime exec failed"):
		return "That program doesn't exist inside the container."
	default:
		return genericFailure
	}
}
