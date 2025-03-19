package blackout

import "auto-task-sheet-sniffer/pkg/sniffer"

func FromHTML(htmlContent string) func(t *sniffer.Task) error {
	return func(t *sniffer.Task) error {
		return parseTaskInfo(t, htmlContent)
	}
}
