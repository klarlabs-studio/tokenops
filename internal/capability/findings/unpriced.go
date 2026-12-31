package findings

import (
	"strings"

	"go.klarlabs.de/tokenops/internal/capability/anomalies"
)

// unpricedFindings names the models that have no list price. Their usage
// is left out of every money figure rather than priced as another model.
func unpricedFindings(models []string) []Finding {
	if len(models) == 0 {
		return nil
	}
	names := strings.Join(models, ", ")
	return []Finding{{
		Key:      key(KindData, "unpriced", strings.Join(models, ",")),
		Kind:     KindData,
		Level:    LevelInfo,
		Title:    "No price for " + names,
		Evidence: "Money figures leave this usage out, so spend totals are estimates that read low.",
		Action: "`tokenops pricing refresh` fetches the current rate card. It cannot price a usage report's summed tokens " +
			"for a model that charges more for long prompts.",
	}}
}

// unpricedModels is what the daemon's last anomaly run saw without a
// price; nil when it has not run.
func unpricedModels(cacheDir string) []string {
	s, err := anomalies.ReadSnapshot(cacheDir)
	if err != nil || s == nil {
		return nil
	}
	return s.Unpriced
}
