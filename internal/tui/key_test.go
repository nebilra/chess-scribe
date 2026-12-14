package tui

import (
	"strings"
	"testing"
)

func TestDecodeKeys(t *testing.T) {
	input := "a\x1b[A\x1b[5~\x1b[6~\x1bOB\x03\r\x7f"
	ch := make(chan Key, 32)
	decodeKeys(strings.NewReader(input), ch)

	var got []Key
	for k := range ch {
		got = append(got, k)
	}
	want := []Key{
		{Code: KeyRune, Rune: 'a'},
		{Code: KeyUp},
		{Code: KeyPageUp},
		{Code: KeyPageDown},
		{Code: KeyDown},
		{Code: KeyCtrlC},
		{Code: KeyEnter},
		{Code: KeyBackspace},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d keys, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("key %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestDecodeBareEscape(t *testing.T) {
	ch := make(chan Key, 8)
	decodeKeys(strings.NewReader("\x1b"), ch)
	var got []Key
	for k := range ch {
		got = append(got, k)
	}
	if len(got) != 1 || got[0].Code != KeyEsc {
		t.Fatalf("got %+v, want one Escape", got)
	}
}

func TestDecodeEscapeThenCharacter(t *testing.T) {
	ch := make(chan Key, 8)
	decodeKeys(strings.NewReader("\x1bq"), ch)
	var got []Key
	for k := range ch {
		got = append(got, k)
	}
	want := []Key{{Code: KeyEsc}, {Code: KeyRune, Rune: 'q'}}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("key %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
