// Package explain holds plain-English explanations shown by the `?` overlay.
package explain

import (
	"regexp"
	"strings"
)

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

	PaneImages = "pane:images"

	StatusCurrent   = "status:current"
	StatusNewer     = "status:newer"
	StatusBuilt     = "status:built"
	StatusRecreate  = "status:recreate"
	StatusUnknown   = "status:unknown"
	StatusNotOnDisk = "status:not-on-disk"

	EnvUnset = "env:unset"

	PaneVolumes = "pane:volumes"

	VolUnused    = "volume:unused"
	VolInUse     = "volume:in-use"
	VolStackDown = "volume:stack-down"
	VolUnknown   = "volume:unknown"

	VolUnlabelled = "volume:unlabelled"
	VolAnonymous  = "volume:anonymous"
	VolFilters    = "volume:filters"
	VolPeek       = "volume:peek"
	VolDelete     = "volume:delete"
	VolMarks      = "volume:marks"

	WizardOverview = "wizard:overview"
	WizardImages   = "wizard:images"
	WizardVolumes  = "wizard:volumes"
	WizardCache    = "wizard:cache"
	WizardOrder    = "wizard:order"

	HealthUnhealthy = "health:unhealthy"
	HealthStarting  = "health:starting"
	ContainerRun    = "container:run"
)

// ActionKeys lists every action key.
var ActionKeys = []string{ActionRestart, ActionPause, ActionUnpause, ActionDown, ActionDownVolume, ActionShell}

// StateKeys lists every container state key.
var StateKeys = []string{StateRunning, StatePaused, StateExited, StateRestart, StateCreated, StateDead, StateUnknown}

// PaneKeys lists every pane key.
var PaneKeys = []string{PaneStacks, PaneContainers, PaneLog, PaneImages}

// VolumeKeys lists every volume explainer key.
var VolumeKeys = []string{PaneVolumes, VolUnused, VolInUse, VolStackDown, VolUnknown,
	VolUnlabelled, VolAnonymous, VolFilters, VolPeek, VolDelete, VolMarks}

// WizardKeys lists every fresh-start wizard key.
var WizardKeys = []string{WizardOverview, WizardImages, WizardVolumes, WizardCache, WizardOrder}

// StatusKeys lists every image freshness status key.
var StatusKeys = []string{StatusCurrent, StatusNewer, StatusBuilt, StatusRecreate, StatusUnknown, StatusNotOnDisk}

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

	PaneImages: {"Images", "The image each service of this stack runs, how old it is, and whether a newer one exists upstream. Docker keeps whatever image it already has for a tag, so an old image stays until something fetches a fresh one."},

	StatusCurrent:   {"Current", "The registry's copy of this tag is the one you have. Nothing to do."},
	StatusNewer:     {"Newer available", "The registry now has a different image under this tag, but Compose does not re-pull a tag that already exists locally, so you keep running the old one. Fetch it and recreate the container:\n\n  {compose} pull {service}\n  {compose} up -d --no-deps {service}\n\nRestarting is not enough: a restart reuses the old image."},
	StatusBuilt:     {"Built locally", "This service is built from a Dockerfile, so there is no registry copy to compare. A plain build reuses cached layers, including the base image, which can be months old. To re-fetch the base image:\n\n  {compose} build --pull {service}\n  {compose} up -d --no-deps {service}\n\nAdd --no-cache to rebuild every layer."},
	StatusRecreate:  {"Pulled, not recreated", "A newer image is already on your machine, but this container was started from the previous one. Restarting does not switch images; recreating does:\n\n  {compose} up -d --no-deps {service}"},
	StatusUnknown:   {"Unknown", "The registry could not be checked ({reason}), so the age is the only indicator. A very old image is worth refreshing; a recent one probably is not stale."},
	StatusNotOnDisk: {"Not on disk", "This image has not been pulled or built on this machine yet. Starting the stack fetches it:\n\n  {compose} up -d {service}"},

	PaneVolumes: {"Volumes", "Every Docker volume on this machine, not just the selected stack's. A volume is where a container keeps data that must outlive it: databases, uploads, caches. The > marks volumes that belong to the stack selected on the left."},

	VolUnused:    {"Unused", "No container, running or stopped, refers to this volume, so Docker would let you delete it. Unused does not mean worthless: a stopped project's database looks exactly like this. If you are not sure what it holds, press p to peek inside first."},
	VolInUse:     {"In use", "A container refers to this volume, running or stopped, so Docker will refuse to delete it and docker-dude will not offer to. To free it, remove the container first (down the stack), then come back."},
	VolStackDown: {"Unused, stack is down", "Nothing uses this volume, and the stack that owns it has no containers right now. That is the usual shape of a stopped project's database or uploads: deleting it means starting that stack again will begin empty. Peek first if you are not sure."},
	VolUnknown:   {"Usage unknown", "Docker did not say whether anything uses this volume (the detailed listing failed), so it is treated as possibly in use. Re-open the view to try again."},

	VolUnlabelled: {"No owner", "Docker records which compose project made a volume in a label. This one has none, so docker-dude cannot say who made it: it was created by hand, by another tool, or by an older compose. Press p to peek at what is inside; the file names usually settle it."},
	VolAnonymous:  {"Anonymous volume", "A volume Docker named itself (a 64-character hex string) because a container asked for storage without giving it a name, often from a VOLUME line in an image. They pile up quietly and are rarely worth keeping once their container is gone."},
	VolFilters:    {"Filters and sorting", "f cycles the filter: all, unused, anonymous, then each stack that owns volumes. o cycles the order: size, age, name. The title shows what is active and the totals follow the filter, so the unused filter sorted by size answers how much you can reclaim and where."},
	VolPeek:       {"Peek", "Lists the top-level files and folders of a volume with their sizes, largest first. It starts a throwaway container with the volume mounted read-only and no network, then removes it, so nothing in the volume can change and it is safe on a volume that is in use. It needs a small image you already have (busybox or alpine) and never downloads one."},
	VolDelete:     {"Deleting volumes", "Deleting a volume permanently erases its data; there is no undo. Only volumes that are not in use can be deleted. Empty volumes need one keypress. A volume with data needs its exact name typed. Several volumes with data need their number typed, and the list shows every one first. Volumes are removed one at a time, so one failing never stops the rest."},
	VolMarks:      {"Marking", "space marks a volume, a marks every listed unused volume, x clears the marks. Marked volumes stay marked when you change the filter, but only the ones currently listed are deleted. Volumes in use cannot be marked."},

	WizardOverview: {"Fresh start", "Throws away what you tick and rebuilds the stack from scratch. Containers and networks are always removed. Everything else is your choice, and anything that deletes data or images needs the stack name typed to confirm. Use it when a service keeps running something old and a simple refresh did not help."},
	WizardImages:   {"Images", "Removes the images this stack uses so they are fetched again. An image another project's container is using is kept and listed, so this never pulls an image out from under something else. If you only want a newer image, Make fresh (f) is lighter: it keeps everything else."},
	WizardVolumes:  {"Volumes", "Volumes hold your data: databases, uploaded files, anything a container writes that should survive. Deleting them cannot be undone, and the stack starts empty. Leave this unticked unless you want a clean slate."},
	WizardCache:    {"Build cache", "Docker keeps build layers so builds are fast. That cache is shared by EVERY project on this machine, not just this stack, so clearing it makes the next build of all of them slower. It can fix a build that keeps reusing a stale layer; a no-cache build (t in Make fresh) does the same for one service without touching anyone else."},
	WizardOrder:    {"Order of steps", "1. Remove containers (and volumes if ticked). 2. Remove images nothing else uses. 3. Clear the build cache. 4. Fetch fresh images. 5. Start the stack. It stops at the first failure. If that happens after step 1 the stack is left down, and the result says so and shows what ran. Nothing is removed unless starting again can work: the compose files are checked first."},

	EnvUnset: {"Variable not set", "The compose files use {vars}, which is not set where docker-dude was started, so image names come out blank (like /nginx:alpine). Pulling, building and recreating are turned off until it is set. Quit, set it in your shell or .env, and start docker-dude again."},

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

var placeholderRE = regexp.MustCompile(`\{[a-z]+\}`)

// Placeholders lists the {name} markers an entry may contain; Render fills them.
var Placeholders = []string{"compose", "service", "reason", "vars"}

// Render returns the entry for key with {placeholders} replaced from vars. A
// placeholder with no value is replaced by "?", so a raw "{service}" never
// reaches the screen.
func Render(key string, vars map[string]string) (Entry, bool) {
	e, ok := entries[key]
	if !ok {
		return Entry{}, false
	}
	fill := func(s string) string {
		return placeholderRE.ReplaceAllStringFunc(s, func(m string) string {
			if v, ok := vars[strings.Trim(m, "{}")]; ok && v != "" {
				return v
			}
			return "?"
		})
	}
	return Entry{Title: fill(e.Title), Body: fill(e.Body)}, true
}
