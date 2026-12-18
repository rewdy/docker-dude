package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/explain"
	"github.com/rewdy/docker-dude/internal/runner"
	"github.com/rewdy/docker-dude/internal/theme"
)

// volumesTimeout bounds one volume listing. `docker system df -v` is the slow
// part and grows with the number of volumes.
const volumesTimeout = 30 * time.Second

// VolumeSource reads volumes. Reads only: nothing here changes Docker state.
type VolumeSource interface {
	Volumes(ctx context.Context) ([]compose.Volume, compose.VolumeSource, error)
}

// ComposeVolumes reads volumes through the docker CLI.
type ComposeVolumes struct{ Ex runner.Executor }

func (c ComposeVolumes) Volumes(ctx context.Context) ([]compose.Volume, compose.VolumeSource, error) {
	return compose.ListVolumes(ctx, c.Ex)
}

// VolumePeeker looks inside a volume. It never changes the volume.
type VolumePeeker interface {
	Peek(ctx context.Context, volume string) (compose.Peek, runner.Result, error)
}

// ComposePeeker peeks through the docker CLI.
type ComposePeeker struct{ Ex runner.Executor }

func (c ComposePeeker) Peek(ctx context.Context, volume string) (compose.Peek, runner.Result, error) {
	return compose.PeekVolume(ctx, c.Ex, volume, nil)
}

// WithPeek enables peeking at a volume's contents.
func (m Model) WithPeek(p VolumePeeker) Model {
	m.peeker = p
	return m
}

// WithVolumes enables the volumes view.
func (m Model) WithVolumes(src VolumeSource) Model {
	m.volSrc = src
	return m
}

// volumesMsg carries a listing. It is never logged: like polling, it is not an
// action the user took.
type volumesMsg struct {
	vols   []compose.Volume
	source compose.VolumeSource
	err    error
}

// volumesState is everything the volumes view keeps on the model.
type volumesState struct {
	table   *volumeTable
	loaded  bool
	err     string
	source  compose.VolumeSource
	loading bool // a listing is in flight; ticks do not stack another

	deleting deleteRun // a deletion in flight
}

func (m Model) volumesFocused() bool { return m.mode == modeVolumes && m.focus == paneContainers }

// toggleVolumes opens the volumes view, or restores the previous one.
func (m Model) toggleVolumes() (Model, tea.Cmd) {
	if m.volSrc == nil {
		return m.warn("The volumes view is unavailable."), nil
	}
	if m.mode == modeVolumes {
		m.mode = m.prevMode
		return m, nil
	}
	m.prevMode, m.mode = m.mode, modeVolumes
	if m.vols.table == nil {
		m.vols.table = newVolumeTable()
	}
	m.vols.table.selStack = m.stacks.selectedName()
	return m, m.loadVolumesCmd()
}

// loadVolumesCmd lists volumes, unless one listing is already in flight. It runs
// only while the view is open, so closing the view stops the `df -v` cost.
func (m *Model) loadVolumesCmd() tea.Cmd {
	if m.volSrc == nil || m.vols.loading {
		return nil
	}
	m.vols.loading = true
	src := m.volSrc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), volumesTimeout)
		defer cancel()
		v, source, err := src.Volumes(ctx)
		return volumesMsg{vols: v, source: source, err: err}
	}
}

func (m Model) onVolumes(msg volumesMsg) (Model, tea.Cmd) {
	m.vols.loading = false
	if m.vols.table == nil {
		m.vols.table = newVolumeTable()
	}
	if msg.err != nil {
		m.vols.err = firstLineOf(msg.err.Error())
		m.vols.loaded = true
		return m, nil
	}
	m.vols.err, m.vols.loaded, m.vols.source = "", true, msg.source
	m.vols.table.selStack = m.stacks.selectedName()
	m.vols.table.setVolumes(msg.vols, m.stacks.stacks)
	return m, nil
}

// volumesBody renders the right pane in volumes mode.
func (m Model) volumesBody(width, height int) string {
	t := m.vols.table
	switch {
	case t == nil || (!m.vols.loaded && len(t.all) == 0):
		return emptyState("loading volumes...", width, height, m.glyphs)
	case m.vols.err != "" && len(t.all) == 0:
		return emptyState("could not list volumes: "+m.vols.err, width, height, m.glyphs)
	}
	body := t.view(width, max(height-boolInt(m.vols.source == compose.SourceDegraded), 1), m.glyphs, m.focus == paneContainers)
	if m.vols.source == compose.SourceDegraded {
		// Sizes are unknown without `docker system df -v`; say why, once, in caution style.
		return degradedNote(width) + "\n" + body
	}
	return body
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// volumeMove routes navigation to the volumes table.
func (m Model) volumeMove(delta int) (Model, tea.Cmd) {
	if m.vols.table != nil {
		m.vols.table.move(delta)
	}
	return m, nil
}

// degradedNote explains why sizes read unknown, in one caution-styled row.
func degradedNote(width int) string {
	return theme.Fg(theme.Amber).Render(fit("Sizes unavailable: docker system df -v failed. Names and usage are still shown.", width))
}

const volumesKeyMsg = "That key does not act on volumes. Press v to go back to containers."

// volumeKey handles keys while the volumes view is open. It returns handled=true
// for every key that must not fall through to the container and image actions:
// in this view `r`, `p`, `s`, `d`, `f` and friends mean something else, or
// nothing, and must never restart, pause or take down the selected stack.
func (m Model) volumeKey(k tea.KeyMsg) (Model, tea.Cmd, bool) {
	t := m.vols.table
	switch k.String() {
	case "f":
		if t != nil {
			t.cycleFilter()
		}
		return m, nil, true
	case "o":
		if t != nil {
			t.cycleSort()
		}
		return m, nil, true
	case "p":
		nm, cmd := m.peekKey()
		return nm, cmd, true
	case " ":
		nm, cmd := m.markKey()
		return nm, cmd, true
	case "a":
		nm, cmd := m.markAllKey()
		return nm, cmd, true
	case "x":
		nm, cmd := m.clearMarksKey()
		return nm, cmd, true
	case "d":
		nm, cmd := m.deleteKey()
		return nm, cmd, true
	case "r", "s", "D", "F", "W", "c":
		return m.warn(volumesKeyMsg), nil, true
	}
	return m, nil, false
}

// volumeExplainKeys are the cards for `?` in the volumes view, most specific
// first: the focused volume's status, what it is if it has no owner or is
// anonymous, then how the view works.
func (m Model) volumeExplainKeys() []string {
	var keys []string
	if t := m.vols.table; t != nil && m.focus == paneContainers {
		if r, ok := t.selected(); ok {
			keys = append(keys, r.Status.Key())
			switch {
			case r.Vol.Anonymous():
				keys = append(keys, explain.VolAnonymous)
			case r.Vol.Owner == "":
				keys = append(keys, explain.VolUnlabelled)
			}
		}
	}
	return append(keys, explain.PaneVolumes, explain.VolFilters, explain.VolMarks, explain.VolPeek, explain.VolDelete)
}

// peekMsg is the result of a peek. The command it ran is logged because the user
// asked for it, unlike polling.
type peekMsg struct {
	volume compose.Volume
	peek   compose.Peek
	res    runner.Result
	err    error
}

const peekBusyMsg = "A deletion is running. Wait for it to finish."

// peekKey looks inside the selected volume. A volume in use is fine: the mount
// is read-only, so it cannot disturb the container using it.
func (m Model) peekKey() (Model, tea.Cmd) {
	t := m.vols.table
	switch {
	case m.peeker == nil:
		return m.warn("Peek is unavailable."), nil
	case t == nil:
		return m, nil
	case m.focus != paneContainers:
		return m.warn("Press enter to step into the list, then p to peek at a volume."), nil
	}
	row, ok := t.selected()
	if !ok {
		return m.warn("No volume is selected."), nil
	}
	peeker, vol := m.peeker, row.Vol
	m.busy++
	m.busyLabel = "looking inside " + vol.ShortName()
	m.notice = notice{}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), compose.PeekTimeout+5*time.Second)
		defer cancel()
		p, res, err := peeker.Peek(ctx, vol.Name)
		return peekMsg{volume: vol, peek: p, res: res, err: err}
	}
}

func (m Model) onPeek(msg peekMsg) (Model, tea.Cmd) {
	m.busy = max(0, m.busy-1)
	if msg.res.Args != nil {
		m.log = append(m.log, entryFrom(msg.res, m.clk.Now()))
	}
	card := &peekCard{volume: msg.volume, peek: msg.peek}
	if msg.err != nil {
		var pe *compose.PeekError
		if errors.As(msg.err, &pe) {
			card.err = pe
		} else {
			card.err = &compose.PeekError{Kind: compose.PeekFailed, Detail: firstLineOf(msg.err.Error())}
		}
		card.raw = strings.TrimSpace(msg.res.Stderr)
		if lines := strings.Split(card.raw, "\n"); len(lines) > 3 {
			card.raw = strings.Join(lines[:3], "\n")
		}
	}
	m.modal = card
	return m, nil
}
