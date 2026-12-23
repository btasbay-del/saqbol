// Package metrics emits CloudWatch custom metrics through the Embedded Metric
// Format: a structured JSON log line that CloudWatch Logs turns into metrics
// asynchronously. No PutMetricData API calls, no extra latency, no extra IAM.
// One fixed dimension (Service = api) and five metrics — inside the 10 free
// custom metrics. Per-language/category statistics live in DynamoDB (/v1/stats).
package metrics

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

const Namespace = "SaqBol"

type Metric struct {
	Name  string
	Value float64
	Unit  string // "Count", "Milliseconds", "None"
}

// Emit writes one EMF record to stdout (captured by Lambda → CloudWatch Logs).
func Emit(dims map[string]string, ms ...Metric) {
	dimNames := make([]string, 0, len(dims))
	rec := map[string]any{}
	for k, v := range dims {
		dimNames = append(dimNames, k)
		rec[k] = v
	}
	defs := make([]map[string]string, 0, len(ms))
	for _, m := range ms {
		defs = append(defs, map[string]string{"Name": m.Name, "Unit": m.Unit})
		rec[m.Name] = m.Value
	}
	rec["_aws"] = map[string]any{
		"Timestamp": time.Now().UnixMilli(),
		"CloudWatchMetrics": []map[string]any{{
			"Namespace":  Namespace,
			"Dimensions": [][]string{dimNames},
			"Metrics":    defs,
		}},
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return
	}
	fmt.Fprintln(os.Stdout, string(b))
}
