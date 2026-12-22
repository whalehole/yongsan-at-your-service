package cli

import "sort"

// Final presentation groups positive outcomes first. Execution and source
// collections keep their original order; ties retain that order in the output.
func batchResultPriority(status string) int {
	switch status {
	case "found", "created", "deleted", "built", "changed", "rendered":
		return 0
	case "skipped", "absent", "unchanged":
		return 2
	case "planned":
		return 3
	default:
		// Unknown outcomes are failures in the report, so keep them alongside
		// explicit failures rather than presenting them as successful work.
		return 1
	}
}

func resultsByOutcome(results []result) []result {
	if results == nil {
		return nil
	}
	ordered := make([]result, len(results))
	copy(ordered, results)
	sort.SliceStable(ordered, func(i, j int) bool {
		return batchResultPriority(ordered[i].Status) < batchResultPriority(ordered[j].Status)
	})
	return ordered
}
