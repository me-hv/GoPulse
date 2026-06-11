package export

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"gopulse/internal/models"
)

// ExportResults writes the results to both JSON and CSV files with the current timestamp.
// Returns the JSON and CSV filenames that were created, or an error.
func ExportResults(results []models.CheckResult) (string, string, error) {
	timestamp := time.Now().Format("2006-01-02-1504")
	jsonFilename := fmt.Sprintf("gopulse-results-%s.json", timestamp)
	csvFilename := fmt.Sprintf("gopulse-results-%s.csv", timestamp)

	if err := ExportJSON(jsonFilename, results); err != nil {
		return "", "", fmt.Errorf("failed to export JSON: %w", err)
	}

	if err := ExportCSV(csvFilename, results); err != nil {
		return "", "", fmt.Errorf("failed to export CSV: %w", err)
	}

	return jsonFilename, csvFilename, nil
}

// ExportJSON exports results to a JSON file.
func ExportJSON(filename string, results []models.CheckResult) error {
	data, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filename, data, 0644)
}

// ExportCSV exports results to a CSV file.
func ExportCSV(filename string, results []models.CheckResult) error {
	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	// Write CSV Header
	if err := writer.Write([]string{"url", "status", "http_code", "response_time_ms"}); err != nil {
		return err
	}

	for _, r := range results {
		row := []string{
			r.URL,
			string(r.Status),
			strconv.Itoa(r.HTTPCode),
			strconv.FormatInt(r.ResponseTimeMS, 10),
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}

	return nil
}
