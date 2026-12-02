package report

import (
	"encoding/json"

	"github.com/shaoyanji/route-replay/internal/diff"
)

// JSONDiff renders a diff report as indented JSON.
func JSONDiff(r diff.Report) ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}
