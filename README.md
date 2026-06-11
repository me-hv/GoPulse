# ⚡ GoPulse

GoPulse is a professional, concurrent terminal-based URL health checker and monitor built in Go. Featuring a premium Terminal User Interface (TUI) powered by the Charm Bubble Tea framework, GoPulse allows you to monitor the availability, response times, and status codes of thousands of URLs simultaneously.

Designed for developers, sysadmins, and network professionals, it acts as a lightweight, production-ready, and portfolio-worthy terminal companion.

---

## Features

- **Bulk URL Parsing**: Paste multiple URLs at once. Lines with invalid formatting are parsed and flagged separately.
- **Deduplication**: Automatically filters duplicates before queuing check routines.
- **Concurrently Throttled**: Managed by an internal worker pool to control memory usage and thread limits (defaults to 50 concurrent workers, handles 1,000+ URLs).
- **Responsive Table UI**: Styled columns with Lip Gloss that feature a real-time progress bar, status spinner, and keyboard scroll controls.
- **Smart Fallback Verification**: Performs a fast `HEAD` request first and falls back to a `GET` request if `HEAD` returns 4xx/5xx or is blocked, avoiding false failures.
- **Status Classification**:
  - `UP` (HTTP Status Codes 200–399)
  - `DOWN` (HTTP Status Codes 400–599 or connection failures)
  - `TIMEOUT` (HTTP connection exceeded deadline)
  - `INVALID` (Bad URL format)
- **Timestamped JSON/CSV Exports**: Save snapshots of test results locally using keyboard actions without overwriting previous runs.
- **Configurable Flags**: Adjust concurrency limits and HTTP timeouts directly from command-line flags.

---

## Installation

GoPulse requires Go 1.21 or later.

Clone the repository and compile the binary:

```bash
# Clone the repository
git clone https://github.com/yourusername/gopulse.git
cd gopulse

# Build the executable
go build -o gopulse cmd/gopulse/main.go

# Run the TUI
./gopulse
```

---

## Usage & Configuration Flags

Launch the monitor with custom thread and timeout values using options:

```bash
./gopulse -w 100 -t 3
```

### Flags
- `-w <workers>`: Set worker pool concurrency (Default: `50`). Can handle 1000+ checks.
- `-t <seconds>`: Set HTTP timeout limit per URL (Default: `5` seconds).

---

## Terminal Keyboard Controls

The application changes behavior depending on the active view state:

### 📥 URL Paste State (`stateInput`)
- **Ctrl+S** or **Enter on blank line**: Submits URLs and triggers the checking sequence.
- **Ctrl+C**: Instantly terminates the application.

### 📊 Checking / Results State (`stateChecking` & `stateSummary`)
- **`A`**: Return to the URL input area to append or edit URLs (prevents losing entered lists).
- **`R`**: Recheck failed URLs (only retries `DOWN` and `TIMEOUT` endpoints).
- **`E`**: Export results to JSON and CSV formats. Saves timestamped files like `gopulse-results-YYYY-MM-DD-HHMM.json` / `.csv` in the local directory.
- **`C`**: Wipes all results and resets to an empty URL input screen.
- **`Up` / `Down` / `j` / `k`**: Scroll the results table up or down (ideal for navigating lists of 100+ items).
- **`Q` / `Esc`**: Terminate/Quit the application.

---

## Folder Architecture

GoPulse is refactored according to Go project layout standards to separate CLI entrypoints, UI formatting, and processing mechanisms:

```text
/gopulse
├── cmd/
│   └── gopulse/
│       └── main.go         # App entrypoint, parses CLI flags, runs TUI loop
├── internal/
│   ├── models/
│   │   └── models.go       # Health status enums and JSON data models
│   ├── checker/
│   │   └── checker.go      # Request validation, normalization, and HEAD/GET fallback client
│   ├── workerpool/
│   │   └── pool.go         # Thread-safe worker queue and context managers
│   ├── export/
│   │   └── export.go       # Timestamped JSON and CSV file creation
│   └── ui/
│       ├── styles.go       # Lip Gloss styling palettes and layouts
│       └── ui.go           # Bubble Tea Model state transitions and rendering rules
├── go.mod                  # Go module definition
└── README.md               # User manual
```

---

## Running Unit Tests

To run the automated suite for checker validation, worker pool limits, and exporter outputs:

```bash
go test -v ./...
```
