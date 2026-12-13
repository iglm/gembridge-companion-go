package contexttools

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// csvRows parses source, which is either CSV text or a path to an existing
// file (a string without newlines that exists on disk), exactly like the
// Python heuristic. Malformed input fails loudly.
func csvRows(source string) (columns []string, rows []map[string]any, err error) {
	text := source
	if !strings.Contains(source, "\n") {
		if _, statErr := os.Stat(source); statErr == nil {
			data, readErr := os.ReadFile(source)
			if readErr != nil {
				return nil, nil, readErr
			}
			text = strings.TrimPrefix(string(data), "\ufeff") // utf-8-sig
		}
	} else {
		text = strings.TrimPrefix(text, "\ufeff")
	}
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1 // checked manually for Python-style errors
	r.LazyQuotes = true    // Python csv is lenient about bare quotes
	var header []string
	lineNo := 0
	for {
		rec, readErr := r.Read()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, nil, readErr
		}
		lineNo++
		if header == nil {
			header = rec
			any := false
			for _, f := range header {
				if strings.TrimSpace(f) != "" {
					any = true
				}
			}
			if len(header) == 0 || !any {
				return nil, nil, fmt.Errorf("CSV has no header row")
			}
			seen := map[string]bool{}
			for _, f := range header {
				name := strings.TrimSpace(f)
				if !seen[name] { // Python dict: later duplicates overwrite
					seen[name] = true
					columns = append(columns, name)
				}
			}
			continue
		}
		if len(rec) != len(header) {
			return nil, nil, fmt.Errorf(
				"Malformed CSV row at line %d: field count mismatch", lineNo)
		}
		row := map[string]any{}
		nonEmpty := false
		for i, f := range header {
			v := strings.TrimSpace(rec[i])
			if v != "" {
				nonEmpty = true
			}
			row[strings.TrimSpace(f)] = v
		}
		if nonEmpty {
			rows = append(rows, row)
		}
	}
	if header == nil {
		return nil, nil, fmt.Errorf("CSV has no header row")
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("CSV has a header but no data rows")
	}
	return columns, rows, nil
}

func parseCSVFloat(s string) (float64, error) {
	return strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", "."), 64)
}

// ProfileCSV profiles a CSV source: row count, columns, per-column
// non-empty/empty/numeric counts with min/max/mean for numeric columns,
// and up to sampleRows sample rows.
func ProfileCSV(source string, sampleRows int) (map[string]any, error) {
	columns, rows, err := csvRows(source)
	if err != nil {
		return nil, err
	}
	profile := map[string]any{}
	for _, col := range columns {
		nonEmpty, empty := 0, 0
		var numeric []float64
		for _, row := range rows {
			v, _ := row[col].(string)
			if v != "" {
				nonEmpty++
			} else {
				empty++
			}
			if f, ferr := parseCSVFloat(v); ferr == nil {
				numeric = append(numeric, f)
			}
		}
		entry := map[string]any{
			"non_empty": nonEmpty, "empty": empty,
			"numeric_count": len(numeric),
		}
		if len(numeric) > 0 {
			min, max, sum := numeric[0], numeric[0], 0.0
			for _, f := range numeric {
				if f < min {
					min = f
				}
				if f > max {
					max = f
				}
				sum += f
			}
			entry["min"] = min
			entry["max"] = max
			entry["mean"] = roundPy(sum/float64(len(numeric)), 6)
		}
		profile[col] = entry
	}
	n := sampleRows
	if n < 0 {
		n = 0
	}
	if n > len(rows) {
		n = len(rows)
	}
	sample := rows[:n]
	if sample == nil {
		sample = []map[string]any{}
	}
	return map[string]any{
		"rows": len(rows), "columns": columns,
		"profile": profile, "sample": sample,
	}, nil
}

// CompareCSVToRanges compares the first data row's columns to cited
// ranges {column: {"min":..,"max":..,"source":..}}. A range without a
// source is rejected; a column without a range is reported unverified
// with no recommendation.
func CompareCSVToRanges(source string, ranges map[string]map[string]any) (map[string]any, error) {
	columns, rows, err := csvRows(source)
	if err != nil {
		return nil, err
	}
	row := rows[0]
	results := []map[string]any{}
	unverified := []string{}
	for _, col := range columns {
		raw, _ := row[col].(string)
		spec, ok := ranges[col]
		if !ok {
			results = append(results, map[string]any{
				"column": col, "value": raw, "status": "unverified",
				"source": nil, "recommendation": nil,
			})
			unverified = append(unverified, col)
			continue
		}
		cite := strings.TrimSpace(pyStrOrEmpty(spec["source"]))
		if cite == "" {
			return nil, fmt.Errorf("Range for '%s' has no source citation", col)
		}
		value, verr := parseCSVFloat(raw)
		low, lok := asFloat(spec["min"])
		high, hok := asFloat(spec["max"])
		if verr != nil || !lok || !hok {
			return nil, fmt.Errorf("Non-numeric value or range for '%s': %q", col, raw)
		}
		status := "within"
		if value < low {
			status = "below"
		} else if value > high {
			status = "above"
		}
		var recommendation any
		if status != "within" {
			recommendation = fmt.Sprintf("%s is %s the cited range [%s, %s] (%s)",
				col, status, pyFloat(low), pyFloat(high), cite)
		}
		results = append(results, map[string]any{
			"column": col, "value": value, "min": low, "max": high,
			"status": status, "source": cite, "recommendation": recommendation,
		})
	}
	return map[string]any{
		"compared_row": row, "results": results,
		"unverified_columns": unverified,
	}, nil
}

func pyStrOrEmpty(v any) string {
	if v == nil {
		return ""
	}
	return pyStr(v)
}
