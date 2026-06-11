package export

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"testing"
	"time"

	"gopulse/internal/models"
)

func TestExportResults(t *testing.T) {
	results := []models.CheckResult{
		{
			InputURL:       "google.com",
			URL:            "https://google.com",
			Status:         models.StatusUP,
			HTTPCode:       200,
			ResponseTime:   120 * time.Millisecond,
			ResponseTimeMS: 120,
		},
		{
			InputURL:       "badurl",
			URL:            "badurl",
			Status:         models.StatusINVALID,
			HTTPCode:       0,
			ResponseTime:   0,
			ResponseTimeMS: 0,
		},
	}

	// Trigger export
	jsonF, csvF, err := ExportResults(results)
	if err != nil {
		t.Fatalf("ExportResults failed: %v", err)
	}
	defer os.Remove(jsonF)
	defer os.Remove(csvF)

	// Verify JSON file creation and data
	jsonData, err := os.ReadFile(jsonF)
	if err != nil {
		t.Fatalf("Failed to read JSON: %v", err)
	}

	var parsedJSON []map[string]interface{}
	if err := json.Unmarshal(jsonData, &parsedJSON); err != nil {
		t.Fatalf("Failed to parse JSON content: %v", err)
	}

	if len(parsedJSON) != 2 {
		t.Fatalf("Expected 2 JSON objects, got %d", len(parsedJSON))
	}

	if parsedJSON[0]["url"] != "https://google.com" || parsedJSON[0]["status"] != "UP" || parsedJSON[0]["http_code"] != float64(200) || parsedJSON[0]["response_time_ms"] != float64(120) {
		t.Errorf("JSON row 0 data mismatch: %+v", parsedJSON[0])
	}

	// Verify CSV file creation and structure
	csvFile, err := os.Open(csvF)
	if err != nil {
		t.Fatalf("Failed to read CSV: %v", err)
	}
	defer csvFile.Close()

	reader := csv.NewReader(csvFile)
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("Failed to parse CSV records: %v", err)
	}

	// Header + 2 data rows = 3 rows
	if len(records) != 3 {
		t.Fatalf("Expected 3 CSV rows, got %d", len(records))
	}

	// Check Header
	expectedHeader := []string{"url", "status", "http_code", "response_time_ms"}
	for idx, val := range expectedHeader {
		if records[0][idx] != val {
			t.Errorf("Expected CSV header index %d to be %q, got %q", idx, val, records[0][idx])
		}
	}

	// Check Data Row 0
	if records[1][0] != "https://google.com" || records[1][1] != "UP" || records[1][2] != "200" || records[1][3] != "120" {
		t.Errorf("CSV row 1 mismatch: %v", records[1])
	}
}
