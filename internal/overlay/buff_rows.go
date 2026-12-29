package overlay

import (
	"slices"

	"bssvisuals/internal/appearance"
)

const (
	firstMorphIndex = 4
	morphCount      = bearMorphCount
	scorchingIndex  = firstMorphIndex + morphCount
	maxBuffRows     = scorchingIndex + 1
)

func selectedBuffRows(panel appearance.BuffPanelSettings) [maxBuffRows]bool {
	var rows [maxBuffRows]bool
	rows[scorchingIndex] = panel.ScorchingStar
	selected := panel.Selection()
	copy(rows[:firstMorphIndex], selected[:firstMorphIndex])
	for i := firstMorphIndex; i < scorchingIndex; i++ {
		rows[i] = panel.BearMorph
	}
	return rows
}

func visibleBuffRows(panel appearance.BuffPanelSettings, timers [maxBuffRows]int) [maxBuffRows]bool {
	if !panel.Enabled {
		return [maxBuffRows]bool{}
	}
	rows := selectedBuffRows(panel)
	for i := range rows {
		rows[i] = rows[i] && timers[i] > 0
	}
	// Скрываем одиночную звезду, не прерывая отсчёт КД.
	rows[scorchingIndex] = rows[scorchingIndex] && slices.Contains(rows[:scorchingIndex], true)
	return rows
}
