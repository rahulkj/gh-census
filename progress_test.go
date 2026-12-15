package main

import "testing"

func TestBarString(t *testing.T) {
	if got := barString(0, 10, 10); got != "░░░░░░░░░░" {
		t.Errorf("0/10: %q", got)
	}
	if got := barString(5, 10, 10); got != "█████░░░░░" {
		t.Errorf("5/10: %q", got)
	}
	if got := barString(10, 10, 10); got != "██████████" {
		t.Errorf("10/10: %q", got)
	}
	if got := barString(0, 0, 4); got != "░░░░" {
		t.Errorf("total=0: %q", got)
	}
}
