package buildsmokerunner_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	bsr "github.com/Trysac/u815-build-smoke-runner"
)

// The fake game is this very test binary, copied into a synthetic build folder and
// started with FAKE_GAME_MODE set. It reproduces the failures the runner must detect.
func TestMain(m *testing.M) {
	if mode := os.Getenv("FAKE_GAME_MODE"); mode != "" {
		os.Exit(runFake(mode))
	}
	os.Exit(m.Run())
}

// fakeDialog opens a system dialog in the fake game; only Windows sets it.
var fakeDialog = func() {}

// fakeWindow opens a window in the fake game, calls ready and serves the window; only Windows sets it.
var fakeWindow = func(ready func()) { ready() }

func hang() { time.Sleep(time.Minute) }

func spawnChild() {
	pidFile := os.Getenv("FAKE_CHILD_PID_FILE")
	if pidFile == "" {
		return
	}
	self, _ := os.Executable()
	c := exec.Command(self)
	c.Env = append(os.Environ(), "FAKE_GAME_MODE=sleeper")
	c.Stdout = os.Stdout
	if err := c.Start(); err == nil {
		_ = os.WriteFile(pidFile, []byte(fmt.Sprint(c.Process.Pid)), 0o644)
	}
}

func runFake(mode string) int {
	if rec := os.Getenv("FAKE_RECORD_FILE"); rec != "" && mode != "sleeper" {
		exe, _ := os.Executable()
		_ = os.WriteFile(rec, []byte(strings.Join(append([]string{exe}, os.Args[1:]...), "\n")), 0o644)
	}
	switch mode {
	case "sleeper":
		hang()
	case "pass":
		spawnChild()
		fmt.Println("SMOKE:menu_ready")
		fmt.Println("SMOKE:match_started")
		hang()
	case "content":
		exe, _ := os.Executable()
		if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "content.dat")); err != nil {
			fmt.Println("ERROR: cannot open " + filepath.Join(filepath.Dir(exe), "content.dat"))
			return 1
		}
		fmt.Println("SMOKE:menu_ready")
		fmt.Println("SMOKE:match_started")
		hang()
	case "exit-early":
		fmt.Println("SMOKE:menu_ready")
		time.Sleep(200 * time.Millisecond)
		return 0
	case "no-menu":
		fmt.Println("loading")
		hang()
	case "dialog":
		fmt.Println("ERROR: fatal system dialog is open")
		hang()
	case "window":
		fakeWindow(func() {
			fmt.Println("SMOKE:menu_ready")
			fmt.Println("SMOKE:match_started")
		})
		hang()
	case "silent-dialog":
		fakeDialog()
		hang()
	case "exit0-errors":
		fmt.Println("SMOKE:menu_ready")
		fmt.Println("SMOKE:match_started")
		fmt.Println("ERROR: shader compile failed")
		return 0
	case "silent":
		fmt.Println("hello")
		hang()
	}
	return 0
}

const passPlan = `{"engine":"unity","steps":[{"name":"menu_ready","marker":"SMOKE:menu_ready","timeout_ms":5000},{"name":"match_started","marker":"SMOKE:match_started","timeout_ms":5000}]}`

const shortPlan = `{"engine":"unity","steps":[{"name":"menu_ready","marker":"SMOKE:menu_ready","timeout_ms":400},{"name":"match_started","marker":"SMOKE:match_started","timeout_ms":400}]}`

func newBuild(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "game.exe")
	if err := os.WriteFile(exe, data, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "content.dat"), []byte("synthetic content file"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, exe
}

func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func fakeShot(_ context.Context, _ int, path string) error {
	return os.WriteFile(path, []byte("synthetic screenshot"), 0o644)
}

func testDeps() bsr.Deps {
	ts, _ := time.Parse(time.RFC3339, "2024-05-01T10:00:00Z")
	return bsr.Deps{Now: func() time.Time { return ts }, Screenshot: fakeShot}
}

func assertValid(t *testing.T, rep *bsr.Report) {
	t.Helper()
	data, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	if err := bsr.ValidateToolReport(data); err != nil {
		t.Fatalf("report does not validate: %v\n%s", err, data)
	}
	if len(rep.Summary) > 200 || strings.Contains(rep.Summary, "\n") {
		t.Fatalf("bad summary %q", rep.Summary)
	}
}

func finding(rep *bsr.Report, rule string) *bsr.Finding {
	for i := range rep.Findings {
		if rep.Findings[i].Rule == rule {
			return &rep.Findings[i]
		}
	}
	return nil
}

func runMode(t *testing.T, mode, plan string) (*bsr.Report, string) {
	t.Helper()
	t.Setenv("FAKE_GAME_MODE", mode)
	_, exe := newBuild(t)
	planPath := writeFile(t, t.TempDir(), "plan.json", plan)
	out := filepath.Join(t.TempDir(), "out")
	rep, err := bsr.RunSmoke(context.Background(), bsr.Options{Exe: exe, PlanPath: planPath, OutDir: out}, testDeps())
	if err != nil {
		t.Fatal(err)
	}
	assertValid(t, rep)
	return rep, out
}

func TestPassTakesScreenshotAndCloses(t *testing.T) {
	rep, out := runMode(t, "pass", passPlan)
	if rep.Verdict != "pass" || rep.ExitCode() != 0 {
		t.Fatalf("verdict %s: %s", rep.Verdict, rep.Summary)
	}
	if _, err := os.Stat(filepath.Join(out, "screenshot.png")); err != nil {
		t.Fatalf("no screenshot: %v", err)
	}
	if finding(rep, "screenshot") == nil || finding(rep, "step-reached") == nil {
		t.Fatalf("missing findings: %+v", rep.Findings)
	}
	if rep.Date != "2024-05-01T10:00:00Z" || len(rep.Inputs) != 2 || rep.Inputs[0].Path != "game.exe" {
		t.Fatalf("bad header: %+v", rep)
	}
	if !strings.Contains(rep.Text(), "verdict: pass") {
		t.Fatalf("bad text %q", rep.Text())
	}
}

func TestStepTimeout(t *testing.T) {
	rep, _ := runMode(t, "no-menu", shortPlan)
	f := finding(rep, "timeout")
	if rep.Verdict != "fail" || rep.ExitCode() != 1 || f == nil || f.Subject != "menu_ready" {
		t.Fatalf("expected timeout at menu_ready, got %s %+v", rep.Verdict, rep.Findings)
	}
	if finding(rep, "screenshot") != nil {
		t.Fatal("a failed run must not claim a screenshot")
	}
}

func TestContentFileRemoved(t *testing.T) {
	t.Setenv("FAKE_GAME_MODE", "content")
	dir, exe := newBuild(t)
	planPath := writeFile(t, t.TempDir(), "plan.json", shortPlan)
	opt := bsr.Options{Exe: exe, PlanPath: planPath, OutDir: filepath.Join(t.TempDir(), "out1")}
	rep, err := bsr.RunSmoke(context.Background(), opt, testDeps())
	if err != nil || rep.Verdict != "pass" {
		t.Fatalf("build with content should pass: %v %s", err, rep.Summary)
	}
	if err := os.Remove(filepath.Join(dir, "content.dat")); err != nil {
		t.Fatal(err)
	}
	opt.OutDir = filepath.Join(t.TempDir(), "out2")
	rep, err = bsr.RunSmoke(context.Background(), opt, testDeps())
	if err != nil {
		t.Fatal(err)
	}
	assertValid(t, rep)
	f := finding(rep, "log-error")
	if rep.Verdict != "fail" || f == nil || !strings.Contains(f.Message, "content.dat") {
		t.Fatalf("expected fail with the log line, got %s %+v", rep.Verdict, rep.Findings)
	}
	data, _ := json.Marshal(rep)
	if strings.Contains(string(data), "bsr-") || !strings.Contains(string(data), `\u003crun\u003e`) {
		t.Fatalf("local paths leaked into the report: %s", data)
	}
}

func TestProcessClosesEarlyNamesWaitingStep(t *testing.T) {
	// scaled down: the game closes after 200 ms instead of 5 s
	rep, _ := runMode(t, "exit-early", passPlan)
	f := finding(rep, "process-exited")
	if rep.Verdict != "fail" || f == nil || f.Subject != "match_started" {
		t.Fatalf("expected process-exited at match_started, got %+v", rep.Findings)
	}
}

func TestDialogKeepsProcessAlive(t *testing.T) {
	rep, _ := runMode(t, "dialog", shortPlan)
	f := finding(rep, "process-still-alive")
	if rep.Verdict != "fail" || f == nil || f.Subject != "menu_ready" {
		t.Fatalf("expected process-still-alive, got %+v", rep.Findings)
	}
}

func TestExitZeroWithLogErrors(t *testing.T) {
	rep, _ := runMode(t, "exit0-errors", passPlan)
	if rep.Verdict != "fail" || finding(rep, "log-error") == nil || finding(rep, "log-errors") == nil {
		t.Fatalf("expected fail from log errors, got %s %+v", rep.Verdict, rep.Findings)
	}
}

func TestNoMarkersClaimsOnlyWhatIsShown(t *testing.T) {
	rep, _ := runMode(t, "silent", `{"engine":"unreal","alive_ms":300}`)
	if rep.Verdict != "pass" || !strings.Contains(rep.Summary, "opens, does not close and logs no errors") || !strings.Contains(rep.Summary, "nothing else was verified") {
		t.Fatalf("bad summary for a markerless run: %s %q", rep.Verdict, rep.Summary)
	}
	if finding(rep, "no-markers") == nil {
		t.Fatal("the markerless claim must be stated as a finding")
	}
}

func TestMarkerlessRunThatExits(t *testing.T) {
	rep, _ := runMode(t, "exit0-errors", `{"engine":"unity","alive_ms":5000}`)
	f := finding(rep, "process-exited")
	if rep.Verdict != "fail" || f == nil || f.Subject != "startup" {
		t.Fatalf("expected process-exited at startup, got %+v", rep.Findings)
	}
}

func readRecord(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the game did not record its start: %v", err)
	}
	return strings.Split(string(b), "\n")
}

func TestLongPathAndUnityIsolation(t *testing.T) {
	rec := filepath.Join(t.TempDir(), "rec.txt")
	t.Setenv("FAKE_RECORD_FILE", rec)
	runMode(t, "pass", passPlan)
	lines := readRecord(t, rec)
	if !strings.Contains(lines[0], "long path with spaces") {
		t.Fatalf("not started from the long path: %q", lines[0])
	}
	if len(lines) != 3 || lines[1] != "--smoke-data-dir" || !strings.Contains(lines[2], "long path with spaces") {
		t.Fatalf("bad isolation args: %q", lines)
	}
}

func TestUnrealIsolationAndExtraArgs(t *testing.T) {
	rec := filepath.Join(t.TempDir(), "rec.txt")
	t.Setenv("FAKE_RECORD_FILE", rec)
	runMode(t, "pass", `{"engine":"unreal","args":["-stdout"],"steps":[{"name":"menu_ready","marker":"SMOKE:menu_ready","timeout_ms":5000}]}`)
	lines := readRecord(t, rec)
	if len(lines) != 3 || !strings.HasPrefix(lines[1], "-UserDir=") || lines[2] != "-stdout" {
		t.Fatalf("bad unreal args: %q", lines)
	}
}

func TestNotIsolatedBacksUpSaveFolder(t *testing.T) {
	rec := filepath.Join(t.TempDir(), "rec.txt")
	t.Setenv("FAKE_RECORD_FILE", rec)
	t.Setenv("FAKE_GAME_MODE", "pass")
	save := t.TempDir()
	writeFile(t, save, "slot1.sav", "synthetic save")
	q, _ := json.Marshal(save)
	plan := fmt.Sprintf(`{"engine":"unity","isolation":false,"save_dir":%s,"steps":[{"name":"menu_ready","marker":"SMOKE:menu_ready","timeout_ms":5000}]}`, q)
	_, exe := newBuild(t)
	planPath := writeFile(t, t.TempDir(), "plan.json", plan)
	out := filepath.Join(t.TempDir(), "out")
	opt := bsr.Options{Exe: exe, PlanPath: planPath, OutDir: out}
	rep, err := bsr.RunSmoke(context.Background(), opt, testDeps())
	if err != nil {
		t.Fatal(err)
	}
	assertValid(t, rep)
	f := finding(rep, "not-isolated")
	if rep.Verdict != "advisory" || rep.ExitCode() != 0 || f == nil || !strings.HasPrefix(f.Message, "not isolated") {
		t.Fatalf("expected advisory not isolated, got %s %+v", rep.Verdict, rep.Findings)
	}
	if lines := readRecord(t, rec); len(lines) != 1 {
		t.Fatalf("no isolation argument expected, got %q", lines)
	}
	if b, err := os.ReadFile(filepath.Join(out, "save-backup", "slot1.sav")); err != nil || string(b) != "synthetic save" {
		t.Fatalf("save folder not backed up: %v", err)
	}
	data, _ := json.Marshal(rep)
	if strings.Contains(string(data), save) {
		t.Fatal("the save folder path leaked into the report")
	}
	rep, err = bsr.RunSmoke(context.Background(), opt, testDeps())
	if err != nil || rep.Verdict != "fail" || finding(rep, "backup-failed") == nil {
		t.Fatalf("an existing backup must stop the run: %v %+v", err, rep)
	}
	if got := readRecord(t, rec); len(got) != 1 {
		t.Fatalf("record changed %q", got)
	}
}

func TestNotIsolatedWithoutSaveFolder(t *testing.T) {
	for _, plan := range []string{
		`{"engine":"unity","isolation":false,"alive_ms":300}`,
		`{"engine":"unity","isolation":false,"save_dir":"does-not-exist-folder","alive_ms":300}`,
	} {
		rep, _ := runMode(t, "silent", plan)
		if rep.Verdict != "advisory" || finding(rep, "not-isolated") == nil {
			t.Fatalf("expected advisory, got %s %+v", rep.Verdict, rep.Findings)
		}
	}
}

func TestNoExecutableIsNotMeasured(t *testing.T) {
	planPath := writeFile(t, t.TempDir(), "plan.json", passPlan)
	rep, err := bsr.RunSmoke(context.Background(), bsr.Options{PlanPath: planPath, OutDir: t.TempDir()}, bsr.DefaultDeps())
	if err != nil {
		t.Fatal(err)
	}
	assertValid(t, rep)
	if rep.Verdict != "not_measured" || rep.ExitCode() != 3 || len(rep.Inputs) != 1 {
		t.Fatalf("got %s %+v", rep.Verdict, rep)
	}
}

func TestUnreadableExecutableIsNotMeasured(t *testing.T) {
	planPath := writeFile(t, t.TempDir(), "plan.json", passPlan)
	for _, exe := range []string{t.TempDir(), filepath.Join(t.TempDir(), "missing.exe")} {
		rep, err := bsr.RunSmoke(context.Background(), bsr.Options{Exe: exe, PlanPath: planPath}, testDeps())
		if err != nil || rep.Verdict != "not_measured" || rep.ExitCode() != 3 {
			t.Fatalf("got %v %+v", err, rep)
		}
	}
}

func TestCancelledContextLaunchesNothing(t *testing.T) {
	rec := filepath.Join(t.TempDir(), "rec.txt")
	t.Setenv("FAKE_RECORD_FILE", rec)
	t.Setenv("FAKE_GAME_MODE", "pass")
	_, exe := newBuild(t)
	planPath := writeFile(t, t.TempDir(), "plan.json", passPlan)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rep, err := bsr.RunSmoke(ctx, bsr.Options{Exe: exe, PlanPath: planPath, OutDir: t.TempDir()}, testDeps())
	if err != nil || rep.Verdict != "not_measured" {
		t.Fatalf("got %v %+v", err, rep)
	}
	if _, err := os.Stat(rec); err == nil {
		t.Fatal("the game was launched")
	}
}

func TestPlanErrorsLaunchNothing(t *testing.T) {
	rec := filepath.Join(t.TempDir(), "rec.txt")
	t.Setenv("FAKE_RECORD_FILE", rec)
	t.Setenv("FAKE_GAME_MODE", "pass")
	_, exe := newBuild(t)
	ctx := context.Background()
	if _, err := bsr.RunSmoke(ctx, bsr.Options{Exe: exe}, testDeps()); codeOf(err) != "plan-missing" {
		t.Fatalf("no plan: %v", err)
	}
	missing := filepath.Join(t.TempDir(), "none.json")
	if _, err := bsr.RunSmoke(ctx, bsr.Options{Exe: exe, PlanPath: missing}, testDeps()); codeOf(err) != "plan-missing" {
		t.Fatalf("absent plan: %v", err)
	}
	if _, err := bsr.RunSmoke(ctx, bsr.Options{Exe: exe, PlanPath: t.TempDir()}, testDeps()); codeOf(err) != "plan-invalid" {
		t.Fatalf("folder as plan: %v", err)
	}
	big := writeFile(t, t.TempDir(), "big.json", strings.Repeat(" ", 1<<20+1))
	if _, err := bsr.RunSmoke(ctx, bsr.Options{Exe: exe, PlanPath: big}, testDeps()); codeOf(err) != "limit-exceeded" {
		t.Fatalf("big plan: %v", err)
	}
	bad := writeFile(t, t.TempDir(), "bad.json", "not json")
	if _, err := bsr.RunSmoke(ctx, bsr.Options{Exe: exe, PlanPath: bad}, testDeps()); codeOf(err) != "plan-invalid" {
		t.Fatalf("bad plan: %v", err)
	}
	for _, body := range []string{`{"engine":"unity","steps":[{"name":"menu_ready"}]}`, `{"engine":"unity"}`} {
		p := writeFile(t, t.TempDir(), "nolimit.json", body)
		rep, err := bsr.RunSmoke(ctx, bsr.Options{Exe: exe, PlanPath: p}, testDeps())
		if err != nil || rep.Verdict != "fail" || finding(rep, "no-limit") == nil || rep.ExitCode() != 1 {
			t.Fatalf("no-limit: %v %+v", err, rep)
		}
		assertValid(t, rep)
	}
	if _, err := os.Stat(rec); err == nil {
		t.Fatal("the game was launched although the plan was unusable")
	}
}

func codeOf(err error) string {
	var e *bsr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestParsePlan(t *testing.T) {
	p, err := bsr.ParsePlan([]byte(`{"engine":"unity","steps":[{"name":"menu_ready","timeout_ms":10}]}`))
	if err != nil || p.Steps[0].Marker != "SMOKE:menu_ready" || !p.Isolated() {
		t.Fatalf("defaults: %v %+v", err, p)
	}
	many := strings.Repeat(`"a",`, 51)
	bad := []string{
		`{}`,
		`{"engine":"unity","bogus":1}`,
		`not json`,
		`{"engine":"unity"} {}`,
		`{"engine":"unity","steps":[{"name":""}]}`,
		`{"engine":"unity","steps":[{"name":"a"},{"name":"a"}]}`,
		`{"engine":"unity","steps":[{"name":"a","timeout_ms":0}]}`,
		`{"engine":"unity","steps":[{"name":"a","marker":"x\ny"}]}`,
		`{"engine":"unity","alive_ms":99999999}`,
		`{"engine":"unity","error_pattern":"("}`,
		`{"engine":"unity","error_pattern":"` + strings.Repeat("a", 501) + `"}`,
		`{"engine":"unity","args":[` + many + `"a"]}`,
		`{"engine":"unity","args":["` + strings.Repeat("a", 501) + `"]}`,
	}
	for _, b := range bad {
		_, err := bsr.ParsePlan([]byte(b))
		if codeOf(err) != "plan-invalid" {
			t.Errorf("plan %.40q: want plan-invalid, got %v", b, err)
		}
		var e *bsr.Error
		if errors.As(err, &e) && len(e.Message) > 200 {
			t.Errorf("message too long: %d", len(e.Message))
		}
	}
	steps := strings.Repeat(`{"name":"a"},`, 101)
	if _, err := bsr.ParsePlan([]byte(`{"engine":"unity","steps":[` + steps + `{"name":"b"}]}`)); codeOf(err) != "plan-invalid" {
		t.Errorf("too many steps: %v", err)
	}
}

func TestOutputAndTempFailures(t *testing.T) {
	t.Setenv("FAKE_GAME_MODE", "pass")
	_, exe := newBuild(t)
	planPath := writeFile(t, t.TempDir(), "plan.json", passPlan)
	fileAsDir := writeFile(t, t.TempDir(), "file.txt", "x")
	rep, err := bsr.RunSmoke(context.Background(), bsr.Options{Exe: exe, PlanPath: planPath, OutDir: filepath.Join(fileAsDir, "sub")}, testDeps())
	if err != nil || finding(rep, "output-unwritable") == nil || rep.Verdict != "fail" {
		t.Fatalf("output: %v %+v", err, rep)
	}
	d := testDeps()
	d.MkdirTemp = func(string, string) (string, error) { return "", errors.New("no space") }
	rep, err = bsr.RunSmoke(context.Background(), bsr.Options{Exe: exe, PlanPath: planPath, OutDir: t.TempDir()}, d)
	if err != nil || finding(rep, "temp-failed") == nil || rep.Verdict != "fail" {
		t.Fatalf("temp: %v %+v", err, rep)
	}
}

func TestLaunchAndScreenshotFailures(t *testing.T) {
	t.Setenv("FAKE_GAME_MODE", "pass")
	dir, exe := newBuild(t)
	planPath := writeFile(t, t.TempDir(), "plan.json", passPlan)
	d := testDeps()
	d.Screenshot = func(context.Context, int, string) error { return errors.New("no display") }
	rep, err := bsr.RunSmoke(context.Background(), bsr.Options{Exe: exe, PlanPath: planPath, OutDir: t.TempDir()}, d)
	if err != nil || finding(rep, "screenshot-failed") == nil || rep.Verdict != "fail" {
		t.Fatalf("screenshot: %v %+v", err, rep)
	}
	d.Screenshot = func(context.Context, int, string) error { return nil }
	rep, err = bsr.RunSmoke(context.Background(), bsr.Options{Exe: exe, PlanPath: planPath, OutDir: t.TempDir()}, d)
	if err != nil || finding(rep, "screenshot-failed") == nil {
		t.Fatalf("a screenshot that wrote no file must fail: %v %+v", err, rep)
	}
	broken := writeFile(t, dir, "broken.exe", "this is not an executable")
	rep, err = bsr.RunSmoke(context.Background(), bsr.Options{Exe: broken, PlanPath: planPath, OutDir: t.TempDir()}, testDeps())
	if err != nil || finding(rep, "launch-failed") == nil || rep.Verdict != "fail" {
		t.Fatalf("launch: %v %+v", err, rep)
	}
}

func TestGauntletPartToBeConfirmed(t *testing.T) {
	b, err := os.ReadFile(filepath.FromSlash("docs/gauntlet-coverage.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "to be confirmed in F2") {
		t.Error("the Gauntlet part must be marked 'to be confirmed in F2'")
	}
}

func TestRepositoryHoldsEngineSupportFiles(t *testing.T) {
	for _, p := range []string{"docs/engine/unity/SmokeSupport.cs", "docs/engine/unreal/smoke-snippet.md", "docs/gauntlet-coverage.md"} {
		if _, err := os.Stat(filepath.FromSlash(p)); err != nil {
			t.Errorf("missing %s: %v", p, err)
		}
	}
}
