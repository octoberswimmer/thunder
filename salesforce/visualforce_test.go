package salesforce

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// TestVisualforceEventsClient runs the JavaScript tests of the CometD client
// that Visualforce-hosted apps use for api.Subscribe.
func TestVisualforceEventsClient(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	// The tests use node's built-in test runner and its --test-force-exit flag.
	version, _ := exec.Command(node, "--version").Output()
	major, _ := strconv.Atoi(strings.SplitN(strings.TrimPrefix(strings.TrimSpace(string(version)), "v"), ".", 2)[0])
	if major < 22 {
		t.Skipf("node %s is older than v22", strings.TrimSpace(string(version)))
	}
	out, err := exec.Command(node, "--test", "--test-timeout=10000", "--test-force-exit", "visualforce/thunder_events_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node --test failed: %v\n%s", err, out)
	}
}

// A "{!" sequence in a file loaded by a Visualforce page is harmless in a
// static resource, but the client must stay usable inline, where Visualforce
// would evaluate it as a formula.
func TestVisualforceEventsClientHasNoMergeFieldSyntax(t *testing.T) {
	if strings.Contains(string(VisualforceEventsJS), "{!") {
		t.Error("thunder_events.js contains \"{!\", which Visualforce treats as the start of a formula")
	}
	if len(VisualforceEventsJS) == 0 {
		t.Error("thunder_events.js is not embedded")
	}
}
