package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"time"

	"route-planner/internal/models"
)

const defaultTimeout = 60 * time.Second

// EngineRunner executes the C++ route_engine binary as a subprocess.
type EngineRunner struct {
	BinaryPath string
}

// NewEngineRunner creates an EngineRunner with the given binary path.
// If path is empty, defaults to ./engine/build/route_engine.exe.
func NewEngineRunner(path string) *EngineRunner {
	if path == "" {
		path = "./engine/build/route_engine.exe"
	}
	return &EngineRunner{BinaryPath: path}
}

// Run sends input as JSON to the engine's stdin and parses its stdout as JSON.
func (r *EngineRunner) Run(input *models.EngineInput) (*models.EngineOutput, error) {
	if _, err := os.Stat(r.BinaryPath); err != nil {
		return nil, fmt.Errorf("engine binary not found: %s", r.BinaryPath)
	}

	inputJSON, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal engine input: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, r.BinaryPath)
	cmd.Stdin = bytes.NewReader(inputJSON)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("engine timed out after %s", defaultTimeout)
		}
		return nil, fmt.Errorf("engine exited with error: %w, stderr: %s", err, stderr.String())
	}

	if stdout.Len() == 0 {
		return nil, fmt.Errorf("engine returned empty output")
	}

	var output models.EngineOutput
	if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
		return nil, fmt.Errorf("failed to parse engine output: %w", err)
	}

	return &output, nil
}
