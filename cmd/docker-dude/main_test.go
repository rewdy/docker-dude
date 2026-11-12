package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestQuitOnQ(t *testing.T) {
	_, cmd := model{}.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Fatal("expected quit command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("expected QuitMsg")
	}
}

func TestOtherKeyDoesNotQuit(t *testing.T) {
	_, cmd := model{}.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if cmd != nil {
		t.Fatal("expected no command")
	}
}
