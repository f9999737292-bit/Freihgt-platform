package sourceclient

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func trackingHarnessProcessEnv() []string {
	return os.Environ()
}

func redactHarnessDiagnostics(msg string) string {
	msg = regexp.MustCompile(`(?i)(postgres(?:ql)?://[^:/?#\s]+:)([^@/\s]+)(@)`).ReplaceAllString(msg, `${1}***${3}`)
	return regexp.MustCompile(`(?i)((?:^|[;\s])password=)([^\s;]+)`).ReplaceAllString(msg, `${1}***`)
}

func TestTrackingHarnessProcessEnvPropagatesDatabaseContract(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "1")
	t.Setenv("TEST_DATABASE_URL", "postgres://rfx_test:hidden-secret@127.0.0.1:1/freight_test?sslmode=disable")
	var requireSeen, urlSeen bool
	for _, item := range trackingHarnessProcessEnv() {
		if item == "REQUIRE_TEST_DATABASE=1" {
			requireSeen = true
		}
		if strings.HasPrefix(item, "TEST_DATABASE_URL=") && strings.Contains(item, "hidden-secret") {
			urlSeen = true
		}
	}
	if !requireSeen || !urlSeen {
		t.Fatal("database contract is not visible to the child harness environment")
	}
}

func TestNLOPG009_ParentDiagnosticsRedactCredentials(t *testing.T) {
	const secret = "UniqueSecret99"
	msg := redactHarnessDiagnostics("postgres://rfx_test:" + secret + "@127.0.0.1:5432/freight_test password=" + secret)
	if strings.Contains(msg, secret) {
		t.Fatal("diagnostics leaked a credential")
	}
}

func TestNLOPG010_ProofGateRejectsMissingCoverage(t *testing.T) {
	names := nlo10dRequiredSubtests()
	if err := nlo10dProofGate(sampleNLO10DLog(names), names); err != nil {
		t.Fatal(err)
	}
	if err := nlo10dProofGate(sampleNLO10DLog(names[:len(names)-1]), names); err == nil {
		t.Fatal("missing subtest satisfied the gate")
	}
	parentOnly := "--- PASS: TestNLO10D_TrackingAndETARealHandlers (0.01s)\n"
	if err := nlo10dProofGate(parentOnly, names); err == nil {
		t.Fatal("parent PASS alone satisfied the gate")
	}
	skipped := sampleNLO10DLog(names) + "    --- SKIP: TestNLO10D_TrackingAndETARealHandlers/fresh_coordinates (0.00s)\n"
	if err := nlo10dProofGate(skipped, names); err == nil {
		t.Fatal("SKIP satisfied the gate")
	}
	failed := sampleNLO10DLog(names) + "    --- FAIL: TestNLO10D_TrackingAndETARealHandlers/wrong_token (0.00s)\n"
	if err := nlo10dProofGate(failed, names); err == nil {
		t.Fatal("FAIL satisfied the gate")
	}
}

func TestNLO10DDedicatedJobPreservesProofGate(t *testing.T) {
	src, err := os.ReadFile("nlo_10d_tracking_eta_proof_test.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	if !strings.HasPrefix(text, "//go:build integration\n") {
		t.Fatal("10D proof test is still part of the untagged test set")
	}
	if !strings.Contains(text, "cmd.Env = trackingHarnessProcessEnv()") {
		t.Fatal("parent test does not pass its process environment to the harness")
	}
	names := nlo10dRequiredSubtests()
	parsed := subtestsFromSource(text)
	if strings.Join(parsed, ",") != strings.Join(names, ",") {
		t.Fatalf("source subtests = %v", parsed)
	}
	workflow, err := os.ReadFile(filepathFromSourceclient())
	if err != nil {
		t.Fatal(err)
	}
	job, err := workflowJob(string(workflow), "network-optimizer-nlo10d-tracking-eta-integration")
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{
		"go test -tags=integration -count=1 -timeout 240s -v",
		"-run '^TestNLO10D_TrackingAndETARealHandlers$'",
		"./internal/sourceclient",
		"services/network-optimizer-service",
		`REQUIRE_TEST_DATABASE: "1"`,
		"TEST_DATABASE_URL:",
		"mirror.gcr.io/library/postgres:16",
		"pg_isready",
		"missing named PASS: --- PASS: TestNLO10D_TrackingAndETARealHandlers",
		"NLO proof contains SKIP or FAIL",
		"grep -F -q -- 'OWNED_DATABASE_CLEANUP=SUCCESS'",
		"missing owned database cleanup success line",
	} {
		if !strings.Contains(job, needle) {
			t.Fatalf("dedicated job missing %s", needle)
		}
	}
	if strings.Contains(job, "continue-on-error") {
		t.Fatal("dedicated job suppresses errors")
	}
	for _, name := range names {
		if !strings.Contains(job, name) {
			t.Fatalf("dedicated job missing subtest %s", name)
		}
	}
	matrix, err := workflowJob(string(workflow), "backend-go-check")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(matrix, "TestNLO10D") || strings.Contains(matrix, "nlo10d-proof") {
		t.Fatal("backend-go-check still runs the 10D PostgreSQL proof")
	}
}

func nlo10dRequiredSubtests() []string {
	return []string{
		"fresh_coordinates",
		"zero_latitude",
		"null_coordinates",
		"missing_shipment",
		"eta_arrival",
		"eta_null_arrival",
		"eta_missing_unavailable",
		"cross_tenant_tracking",
		"cross_tenant_eta",
		"wrong_token",
		"missing_tenant",
	}
}

func subtestsFromSource(text string) []string {
	matches := regexp.MustCompile(`t\.Run\("([^"]+)"`).FindAllStringSubmatch(text, -1)
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		out = append(out, strings.ReplaceAll(match[1], " ", "_"))
	}
	return out
}

func nlo10dProofGate(log string, required []string) error {
	if !regexp.MustCompile(`(?m)^--- PASS: TestNLO10D_TrackingAndETARealHandlers( |$)`).MatchString(log) {
		return fmt.Errorf("missing parent PASS")
	}
	if regexp.MustCompile(`(?m)^[[:space:]]*--- (SKIP|FAIL):`).MatchString(log) {
		return fmt.Errorf("SKIP or FAIL present")
	}
	for _, name := range required {
		re := regexp.MustCompile(`(?m)^[[:space:]]*--- PASS: TestNLO10D_TrackingAndETARealHandlers/` + regexp.QuoteMeta(name) + `( |$)`)
		if !re.MatchString(log) {
			return fmt.Errorf("missing subtest %s", name)
		}
	}
	return nil
}

func sampleNLO10DLog(names []string) string {
	var b strings.Builder
	b.WriteString("--- PASS: TestNLO10D_TrackingAndETARealHandlers (0.01s)\n")
	for _, name := range names {
		fmt.Fprintf(&b, "    --- PASS: TestNLO10D_TrackingAndETARealHandlers/%s (0.00s)\n", name)
	}
	return b.String()
}

func TestOwnedCleanupSuccessDiagnostic(t *testing.T) {
	const want = "OWNED_DATABASE_CLEANUP=SUCCESS"
	line, ok := ownedCleanupSuccessDiagnostic("startup\n" + want + "\n")
	if !ok || line != want {
		t.Fatalf("diagnostic = %q ok=%t", line, ok)
	}
	if _, ok := ownedCleanupSuccessDiagnostic(want + " extra"); ok {
		t.Fatal("decorated line accepted")
	}
	if _, ok := ownedCleanupSuccessDiagnostic("DROP DATABASE nlo10d_0123abcd failed\n"); ok {
		t.Fatal("failed cleanup accepted")
	}
	if _, ok := ownedCleanupSuccessDiagnostic(""); ok {
		t.Fatal("empty stderr accepted")
	}
}

func TestNLOPG03E001_AllRequiredParentsPass(t *testing.T) {
	if err := nlo03eProofGate(sampleNLO03ELog(nlo03eRequiredParents()), nlo03eRequiredParents()); err != nil {
		t.Fatal(err)
	}
}

func TestNLOPG03E002_MissingParentFails(t *testing.T) {
	names := nlo03eRequiredParents()
	if err := nlo03eProofGate(sampleNLO03ELog(names[:2]), names); err == nil {
		t.Fatal("missing parent satisfied the gate")
	}
}

func TestNLOPG03E003_SkipFails(t *testing.T) {
	log := sampleNLO03ELog(nlo03eRequiredParents()) + "--- SKIP: TestNLO03E_Migration000084 (0.00s)\n"
	if err := nlo03eProofGate(log, nlo03eRequiredParents()); err == nil {
		t.Fatal("SKIP satisfied the gate")
	}
}

func TestNLOPG03E004_FailFails(t *testing.T) {
	log := "--- FAIL: TestNLO03E_Migration000084 (0.01s)\n" + sampleNLO03ELog(nlo03eRequiredParents()[1:])
	if err := nlo03eProofGate(log, nlo03eRequiredParents()); err == nil {
		t.Fatal("FAIL satisfied the gate")
	}
}

func TestNLOPG03E005_UnrelatedPassCannotSubstitute(t *testing.T) {
	log := "" +
		"--- PASS: TestNLO03E_Migration000084Extra (0.01s)\n" +
		"--- PASS: TestNLO03E_POSTGRES_ROUNDTRIP_MORE (0.01s)\n" +
		"--- PASS: TestUnrelated (0.01s)\n" +
		"ok  \texample.com/service\t0.01s\n"
	if err := nlo03eProofGate(log, nlo03eRequiredParents()); err == nil {
		t.Fatal("unrelated PASS lines satisfied the gate")
	}
}

func TestNLOPG03E006_PipelineCannotHideProcessFailure(t *testing.T) {
	job := nlo03eWorkflowJob(t)
	for _, needle := range []string{
		"set -o pipefail",
		"go test -tags=integration ./internal/repository -run TestNLO03E_Migration000084 -count=1 -v | tee",
		"go test -tags=integration ./internal/service -run 'TestNLO03E|TestNLO03B_089_099' -count=1 -v | tee",
		"^--- PASS: TestNLO03E_Migration000084( |$)",
		"TestNLO03E_POSTGRES_ROUNDTRIP",
		"TestNLO03B_089_099_PostgresPoolAndRunIntegrity",
		"NLO 0.3E proof contains SKIP or FAIL",
	} {
		if !strings.Contains(job, needle) {
			t.Fatalf("nlo03e job missing %s", needle)
		}
	}
	if strings.Contains(job, "continue-on-error") || strings.Contains(job, "|| true") {
		t.Fatal("nlo03e job can suppress a failure")
	}
	bash := bashExecutable(t)
	withPipefail := exec.Command(bash, "-c", "set -o pipefail; false | tee /dev/null")
	if err := withPipefail.Run(); err == nil {
		t.Fatal("pipefail allowed a failed command through tee")
	}
	without := exec.Command(bash, "-c", "set +o pipefail; false | tee /dev/null")
	if err := without.Run(); err != nil {
		t.Fatalf("control without pipefail exited non-zero: %v", err)
	}
}

func ownedCleanupSuccessDiagnostic(stderr string) (string, bool) {
	const want = "OWNED_DATABASE_CLEANUP=SUCCESS"
	for _, line := range strings.Split(stderr, "\n") {
		if strings.TrimSpace(strings.TrimRight(line, "\r")) == want {
			return want, true
		}
	}
	return "", false
}

func nlo03eRequiredParents() []string {
	return []string{
		"TestNLO03E_Migration000084",
		"TestNLO03E_POSTGRES_ROUNDTRIP",
		"TestNLO03B_089_099_PostgresPoolAndRunIntegrity",
	}
}

func nlo03eProofGate(log string, required []string) error {
	if regexp.MustCompile(`(?m)^[[:space:]]*--- (SKIP|FAIL):`).MatchString(log) {
		return fmt.Errorf("SKIP or FAIL present")
	}
	for _, name := range required {
		re := regexp.MustCompile(`(?m)^--- PASS: ` + regexp.QuoteMeta(name) + `( |$)`)
		if !re.MatchString(log) {
			return fmt.Errorf("missing parent %s", name)
		}
	}
	if len(required) != 3 {
		return fmt.Errorf("expected parent inventory is 3, got %d", len(required))
	}
	return nil
}

func sampleNLO03ELog(names []string) string {
	var b strings.Builder
	for _, name := range names {
		fmt.Fprintf(&b, "--- PASS: %s (0.01s)\n", name)
	}
	return b.String()
}

func nlo03eWorkflowJob(t *testing.T) string {
	t.Helper()
	workflow, err := os.ReadFile(filepathFromSourceclient())
	if err != nil {
		t.Fatal(err)
	}
	job, err := workflowJob(string(workflow), "network-optimizer-nlo03e-integration")
	if err != nil {
		t.Fatal(err)
	}
	return job
}

func bashExecutable(t *testing.T) string {
	t.Helper()
	var candidates []string
	if runtime.GOOS == "windows" {
		candidates = append(candidates, `C:\Program Files\Git\bin\bash.exe`)
	}
	if path, err := exec.LookPath("bash"); err == nil {
		candidates = append(candidates, path)
	}
	for _, path := range candidates {
		if exec.Command(path, "-c", "echo ok").Run() == nil {
			return path
		}
	}
	t.Fatal("bash is required to prove pipeline failure propagation")
	return ""
}

func filepathFromSourceclient() string {
	return strings.Join([]string{"..", "..", "..", "..", ".github", "workflows", "ci.yml"}, string(os.PathSeparator))
}

func workflowJob(yaml, id string) (string, error) {
	yaml = strings.ReplaceAll(yaml, "\r\n", "\n")
	marker := "\n  " + id + ":\n"
	i := strings.Index(yaml, marker)
	if i < 0 {
		return "", fmt.Errorf("job %s not found", id)
	}
	rest := yaml[i+len(marker):]
	loc := regexp.MustCompile(`(?m)^  [a-z0-9-]+:$`).FindStringIndex(rest)
	if loc == nil {
		return rest, nil
	}
	return rest[:loc[0]], nil
}
