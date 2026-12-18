package ui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/runner"
	"github.com/rewdy/docker-dude/internal/theme"
)

// VolumeRemover deletes volumes. It is the only thing in the app that does.
type VolumeRemover interface {
	Remove(ctx context.Context, vols []compose.Volume) compose.RemoveReport
}

// ComposeRemover deletes through the docker CLI, one `volume rm NAME` at a time.
type ComposeRemover struct{ Ex runner.Executor }

func (c ComposeRemover) Remove(ctx context.Context, vols []compose.Volume) compose.RemoveReport {
	return compose.RemoveVolumes(ctx, c.Ex, vols)
}

// WithRemover enables deleting volumes.
func (m Model) WithRemover(r VolumeRemover) Model {
	m.remover = r
	return m
}

// deleteRun is a deletion in flight. While it is, every other action is blocked.
type deleteRun struct {
	active bool
	rows   []volRow
}

const busyDeleteMsg = "A volume deletion is running. Wait for it to finish before starting another action."

// deleteTimeout bounds a whole deletion: removals are fast, but a wedged daemon
// must not hang the app for ever.
const deleteTimeout = 5 * time.Minute

type (
	startDeleteMsg struct{ rows []volRow }
	deleteDoneMsg  struct {
		rows   []volRow
		report compose.RemoveReport
	}
)

// needList is the guard for mark and delete: the selection is only visible when
// the list is focused, and deleting something the user cannot see selected is
// exactly the mistake to avoid.
func (m Model) needList() (string, bool) {
	switch {
	case m.vols.table == nil:
		return "", false
	case m.focus != paneContainers:
		return "Press enter to step into the list first, so you can see what is selected.", false
	case m.vols.deleting.active:
		return busyDeleteMsg, false
	}
	return "", true
}

func (m Model) markKey() (Model, tea.Cmd) {
	if why, ok := m.needList(); !ok {
		if why != "" {
			return m.warn(why), nil
		}
		return m, nil
	}
	if msg := m.vols.table.toggleMark(); msg != "" {
		return m.warn(msg), nil
	}
	m.notice = notice{}
	return m, nil
}

func (m Model) markAllKey() (Model, tea.Cmd) {
	if why, ok := m.needList(); !ok {
		if why != "" {
			return m.warn(why), nil
		}
		return m, nil
	}
	n := m.vols.table.markAllUnused()
	if n == 0 {
		return m.warn("There are no unused volumes in this list to mark."), nil
	}
	m.notice = notice{}
	return m, nil
}

func (m Model) clearMarksKey() (Model, tea.Cmd) {
	if m.vols.table == nil {
		return m, nil
	}
	m.vols.table.clearMarks()
	m.notice = notice{}
	return m, nil
}

// deleteKey opens the confirmation for the delete target. Nothing is deleted
// here: the user has to confirm at the tier the data at risk calls for.
func (m Model) deleteKey() (Model, tea.Cmd) {
	switch {
	case m.remover == nil:
		return m.warn("Deleting volumes is unavailable."), nil
	case m.running.active || m.wipeRun.active:
		return m.warn(busyPlanMsg), nil
	}
	if why, ok := m.needList(); !ok {
		if why != "" {
			return m.warn(why), nil
		}
		return m, nil
	}
	tgt := m.vols.table.target()
	if len(tgt.rows) == 0 {
		return m.warn(tgt.why), nil
	}
	m.modal = newVolumeConfirm(tgt.rows, func(rows []volRow) tea.Cmd {
		return func() tea.Msg { return startDeleteMsg{rows: rows} }
	})
	return m, nil
}

func (m Model) startDelete(msg startDeleteMsg) (Model, tea.Cmd) {
	if m.vols.deleting.active || m.remover == nil || len(msg.rows) == 0 {
		return m, nil
	}
	m.vols.deleting = deleteRun{active: true, rows: msg.rows}
	m.busy++
	noun := "volume"
	if len(msg.rows) > 1 {
		noun = "volumes"
	}
	m.busyLabel = fmt.Sprintf("deleting %d %s", len(msg.rows), noun)
	m.notice = notice{}
	rem := m.remover
	vols := make([]compose.Volume, len(msg.rows))
	for i, r := range msg.rows {
		vols[i] = r.Vol
	}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), deleteTimeout)
		defer cancel()
		return deleteDoneMsg{rows: msg.rows, report: rem.Remove(ctx, vols)}
	}
}

func (m Model) onDeleteDone(msg deleteDoneMsg) (Model, tea.Cmd) {
	m.busy = max(0, m.busy-1)
	m.vols.deleting = deleteRun{}

	var removedVols []compose.Volume
	for _, r := range msg.report.Results {
		if r.Result.Args != nil {
			m.log = append(m.log, entryFrom(r.Result, m.clk.Now()))
		}
		if r.Outcome == compose.Removed {
			removedVols = append(removedVols, r.Volume)
			delete(m.vols.table.marked, r.Volume.Name) // only what was deleted is unmarked
		}
	}

	m.modal = deleteResultCard(msg.report, removedVols)

	// Refresh now so the deleted volumes disappear, without waiting for a tick.
	m.vols.loading = false
	return m, m.loadVolumesCmd()
}

// deleteResultCard says what was removed, what was skipped and why, what failed,
// and how much space was actually freed.
func deleteResultCard(rep compose.RemoveReport, removed []compose.Volume) *infoModal {
	card := &infoModal{accent: theme.Green}
	var lines []line
	add := func(color, text string) { lines = append(lines, line{text, color}) }

	nRemoved, nSkipped, nFailed := rep.Count(compose.Removed), rep.Count(compose.Skipped), rep.Count(compose.Failed)
	freed, _ := compose.Summarise(removed)

	switch {
	case nRemoved == 0:
		card.title, card.accent = "Nothing was deleted", theme.Amber
	case nFailed > 0:
		card.title, card.accent = fmt.Sprintf("Deleted %d volume(s); %d failed", nRemoved, nFailed), theme.Red
	case nSkipped > 0:
		card.title, card.accent = fmt.Sprintf("Deleted %d volume(s); %d skipped", nRemoved, nSkipped), theme.Amber
	default:
		card.title = fmt.Sprintf("Deleted %d volume(s)", nRemoved)
	}

	if nRemoved > 0 {
		add(theme.Green, "Space freed: "+freed.Human())
		add("", "")
		add(theme.Mint, "Removed:")
		for _, r := range rep.Results {
			if r.Outcome == compose.Removed {
				add(theme.Green, "  "+r.Volume.ShortName()+"  "+sizeText(r.Volume))
			}
		}
	}
	if nSkipped > 0 {
		add("", "")
		add(theme.Amber, "Skipped, left as they were:")
		for _, r := range rep.Results {
			if r.Outcome == compose.Skipped {
				add(theme.Amber, "  "+r.Volume.ShortName()+": "+r.Reason)
			}
		}
	}
	if nFailed > 0 {
		add("", "")
		add(theme.Red, "Failed:")
		for _, r := range rep.Results {
			if r.Outcome == compose.Failed {
				text := "  " + r.Volume.ShortName() + ": " + r.Reason
				if r.Raw != "" {
					text += " (" + r.Raw + ")"
				}
				add(theme.Red, text)
			}
		}
	}
	if nSkipped+nFailed > 0 {
		add("", "")
		add(theme.Dim, "Volumes that were not deleted are still marked.")
	}
	card.lines = lines
	return card
}
