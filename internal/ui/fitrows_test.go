package ui

import (
	"fmt"
	"strings"
	"testing"
)

func TestPagedRowsFitsWithoutMarker(t *testing.T) {
	win := &listWindow{}
	rows, hidden, tailFits := pagedRows([]string{"head"}, []string{"one", "two"}, []string{"tail"}, 4, win)
	if hidden != 0 || !tailFits {
		t.Fatalf("hidden=%d tailFits=%v", hidden, tailFits)
	}
	want := "head\none\ntwo\ntail"
	if got := strings.Join(rows, "\n"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPagedRowsReachesFirstAndLastEntries(t *testing.T) {
	var flex []string
	for i := range 10 {
		flex = append(flex, fmt.Sprintf("item %d", i))
	}
	win := &listWindow{}
	rows, hidden, _ := pagedRows([]string{"head"}, flex, []string{"tail"}, 6, win)
	if hidden != 7 || len(rows) != 6 {
		t.Fatalf("hidden=%d rows=%d: %q", hidden, len(rows), rows)
	}
	if !strings.Contains(rows[1], "item 0") || !strings.Contains(strings.Join(rows, "\n"), "7 more") {
		t.Fatalf("first page does not say what is hidden: %q", rows)
	}
	win.move(100)
	rows, hidden, _ = pagedRows([]string{"head"}, flex, []string{"tail"}, 6, win)
	if hidden != 7 {
		t.Fatalf("hidden=%d on the last page", hidden)
	}
	if !strings.Contains(strings.Join(rows, "\n"), "item 9") || !strings.Contains(strings.Join(rows, "\n"), "7 above") {
		t.Fatalf("last page: %q", rows)
	}
	win.move(-1)
	rows, _, _ = pagedRows([]string{"head"}, flex, []string{"tail"}, 6, win)
	if !strings.Contains(strings.Join(rows, "\n"), "item 6") {
		t.Fatalf("move up did not shift the window: %q", rows)
	}
}

func TestPagedRowsWCountsWrappedLines(t *testing.T) {
	long := strings.Repeat("word ", 12)
	win := &listWindow{}
	rows, hidden, _ := pagedRowsW([]string{"head"}, []string{long}, []string{"tail"}, 12, 4, win)
	if hidden != 5 || len(rows) != 4 {
		t.Fatalf("hidden=%d rows=%d: %q", hidden, len(rows), rows)
	}
	if !strings.Contains(strings.Join(rows, "\n"), "5 more") {
		t.Fatalf("wrapped row lost its marker: %q", rows)
	}
}
