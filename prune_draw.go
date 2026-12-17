package main

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
)

func (r *closedReview) draw(s tcell.Screen, w, h int) {
	counts := map[pruneReason]int{}
	for _, group := range r.full {
		for _, row := range group {
			counts[row.Reason]++
		}
	}
	prompts, notes, unlinked := 0, 0, 0
	for _, group := range r.selected() {
		for _, row := range group {
			switch {
			case row.Reason == "":
				unlinked++
			case row.note:
				notes++
			default:
				prompts++
			}
		}
	}

	fill(s, 0, 0, w, 1, panel)
	fill(s, 0, 0, 8, 1, mint)
	printAt(s, 0, 0, 8, base, "[::b]  /god")
	label(s, 10, 0, w-11, ink, true, "Closed panes · All hosts")
	x, y := 1, 1
	if h >= 13 {
		x, y = 2, 4
		title := "Review history for closed panes"
		if r.policy == pruneAllClosed {
			title = "All confirmed closed panes"
		}
		label(s, x, 2, w-2*x, ink, true, title)
		label(s, x, 3, w-2*x, muted, false, "Action   Qty   Saved folder")
	}
	for _, row := range []struct {
		reason pruneReason
		name   string
	}{
		{missingDirectory, "Missing folder"},
		{mainCheckout, "Main checkout"},
		{linkedWorktree, "Linked worktree"},
		{otherDirectory, "Other or unknown folder"},
	} {
		action, color := "Delete", amber
		if r.policy != pruneAllClosed && (row.reason == linkedWorktree || row.reason == otherDirectory) {
			action, color = "Keep", mint
		}
		label(s, x, y, 6, color, true, action)
		label(s, x+7, y, w-x-8, ink, false, fmt.Sprintf("%4d  %s", counts[row.reason], row.name))
		y++
	}
	if h >= 13 {
		y++
	}
	totals := count(prompts, "prompt") + " · " + count(notes, "note")
	if unlinked > 0 {
		totals += fmt.Sprintf(" · %d unlinked", unlinked)
	}
	label(s, x, y, w-2*x, ink, false, totals)
	label(s, x, y+1, w-2*x, muted, false, "Only God history will be deleted.")
	if counts[linkedWorktree]+counts[otherDirectory] > 0 {
		toggle := "a include all closed panes"
		if r.policy == pruneAllClosed {
			toggle = "a restore default selection"
		}
		label(s, x, h-2, w-2*x, mint, true, toggle)
	}
	hint := "Nothing selected   Esc cancel"
	if n := prompts + notes; n != 0 {
		hint = fmt.Sprintf("y delete %d   Esc cancel", n)
	}
	fill(s, 0, h-1, w, 1, panel)
	label(s, x, h-1, w-2*x, mint, true, hint)
}
