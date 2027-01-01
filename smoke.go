package buildsmokerunner

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const maxLineBytes = 1 << 20

const maxReportedErrors = 10

// Deps injects the clock, the temporary-folder factory and the capture of the game window.
type Deps struct {
	Now        func() time.Time
	MkdirTemp  func(dir, pattern string) (string, error)
	Screenshot func(ctx context.Context, pid int, path string) error
}

func (d Deps) fill() Deps {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.MkdirTemp == nil {
		d.MkdirTemp = os.MkdirTemp
	}
	if d.Screenshot == nil {
		d.Screenshot = defaultScreenshot
	}
	return d
}

// DefaultDeps returns the production dependencies.
func DefaultDeps() Deps { return Deps{}.fill() }

// Options are the inputs of [RunSmoke].
type Options struct {
	Exe      string
	PlanPath string
	OutDir   string
}

// RunSmoke runs the smoke test. It returns an *Error (exit 2) when the plan is missing or
// invalid; every other outcome is a report. Nothing is launched without an executable.
func RunSmoke(ctx context.Context, opt Options, d Deps) (*Report, error) {
	d = d.fill()
	if opt.PlanPath == "" {
		return nil, newErr(CodePlanMissing, "no plan given; use --plan plan.json")
	}
	data, err := readLimited(opt.PlanPath, maxPlanBytes)
	var le *Error
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, newErr(CodePlanMissing, "plan file not found")
	case errors.As(err, &le):
		return nil, le
	case err != nil:
		return nil, newErr(CodePlanInvalid, "plan file cannot be read")
	}
	plan, err := ParsePlan(data)
	if err != nil {
		return nil, err
	}
	planSum := sha256Hex(data)
	rep := newReport(d.Now(), planSum)
	rep.Inputs = append(rep.Inputs, Input{Path: clip(filepath.Base(opt.PlanPath), 300), SHA256: planSum})
	if opt.Exe == "" {
		rep.markNotMeasured("no-executable", "executable", "no executable given; nothing was launched")
		return rep.finish(), nil
	}
	exeSum, err := exeDigest(opt.Exe)
	if err != nil {
		rep.markNotMeasured("executable-unreadable", "executable", "the executable is missing, a folder or unreadable; nothing was launched")
		return rep.finish(), nil
	}
	rep.Inputs = append([]Input{{Path: clip(filepath.Base(opt.Exe), 300), SHA256: exeSum}}, rep.Inputs...)
	if ctx.Err() != nil {
		rep.markNotMeasured("cancelled", "run", "the run was cancelled before the game was launched")
		return rep.finish(), nil
	}
	if plan.addNoLimitFindings(rep) {
		return rep.finish(), nil
	}
	executeSmoke(ctx, plan, opt, d, rep)
	return rep.finish(), nil
}

func exeDigest(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", newErr(CodeIO, "executable is a folder")
	}
	return hashFile(path)
}

func backupSave(src, dst string) (string, bool) {
	if src == "" {
		return "the plan names no save folder, so nothing was backed up", true
	}
	info, err := os.Stat(src)
	if err != nil || !info.IsDir() {
		return "the save folder did not exist, so there was nothing to back up", true
	}
	if err := copyTree(src, dst); err != nil {
		return "the save folder could not be backed up (does save-backup already exist in the output folder?); nothing was launched", false
	}
	return "the save folder was backed up to save-backup in the output folder", true
}

func executeSmoke(ctx context.Context, plan *Plan, opt Options, d Deps, rep *Report) {
	outDir := opt.OutDir
	if outDir == "" {
		outDir = "smoke-out"
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		rep.add("output-unwritable", SevError, "output", nil, nil, "the output folder cannot be created; nothing was launched")
		return
	}
	outAbs, _ := filepath.Abs(outDir)
	tmp, err := d.MkdirTemp("", "bsr-")
	if err != nil {
		rep.add("temp-failed", SevError, "temp", nil, nil, "the temporary folder cannot be created; nothing was launched")
		return
	}
	defer os.RemoveAll(tmp)
	root := filepath.Join(tmp, "long path with spaces")
	buildDir := filepath.Join(root, "build")
	dataDir := filepath.Join(root, "data")
	srcDir, err := filepath.Abs(filepath.Dir(opt.Exe))
	if err == nil {
		err = os.MkdirAll(dataDir, 0o755)
	}
	if err == nil {
		err = copyTree(srcDir, buildDir)
	}
	if err != nil {
		rep.add("copy-failed", SevError, "build", nil, nil, "the build could not be copied to the temporary folder; nothing was launched")
		return
	}
	var args []string
	if plan.Isolated() {
		if plan.Engine == EngineUnity {
			args = []string{"--smoke-data-dir", dataDir}
		} else {
			args = []string{"-UserDir=" + dataDir}
		}
	} else {
		note, ok := backupSave(plan.SaveDir, filepath.Join(outDir, "save-backup"))
		if !ok {
			rep.add("backup-failed", SevError, "save-folder", nil, nil, note)
			return
		}
		rep.add("not-isolated", SevWarning, "isolation", false, true, "not isolated: the game does not accept the isolation argument; "+note)
	}
	args = append(args, plan.Args...)
	sess, err := startSession(ctx, filepath.Join(buildDir, filepath.Base(opt.Exe)), args, buildDir, tmp, plan.errRe)
	if err != nil {
		rep.add("launch-failed", SevError, "launch", nil, nil, "the game could not be started: "+clip(redact(err.Error(), tmp), 150))
		return
	}
	defer close(sess.stop)
	if sess.runSteps(plan, rep) {
		shot := filepath.Join(outDir, "screenshot.png")
		err := d.Screenshot(ctx, sess.cmd.Process.Pid, shot)
		if err == nil {
			_, err = os.Stat(shot)
		}
		if err != nil {
			rep.add("screenshot-failed", SevError, "screenshot", nil, nil, "the screenshot failed: "+clip(redact(err.Error(), tmp, outAbs), 150))
		} else {
			rep.add("screenshot", SevInfo, "screenshot.png", "screenshot.png", nil, "screenshot taken after the last step")
		}
	}
	sess.shutdown(rep)
	sess.reportErrors(rep)
	if !rep.hasError() && !rep.notMeasured {
		if len(plan.Steps) == 0 {
			rep.okNote = "opens, does not close and logs no errors (no markers were expected; nothing else was verified)"
		} else {
			names := make([]string, 0, len(plan.Steps))
			for _, st := range plan.Steps {
				names = append(names, st.Name)
			}
			rep.okNote = fmt.Sprintf("%d step(s) reached (%s), screenshot taken, game closed", len(names), strings.Join(names, ", "))
		}
	}
}

type logErr struct {
	line int
	text string
}

type session struct {
	ctx      context.Context
	cmd      *exec.Cmd
	re       *regexp.Regexp
	tmp      string
	lines    chan string
	exited   chan int
	stop     chan struct{}
	errs     []logErr
	errCount int
	lineNo   int
	exitCode int
	done     bool
}

type waitResult int

const (
	wrMatched waitResult = iota
	wrTimeout
	wrExited
	wrCancelled
)

func startSession(ctx context.Context, exe string, args []string, dir, tmp string, re *regexp.Regexp) (*session, error) {
	pr, pw := io.Pipe()
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	cmd.Stdout = pw
	cmd.Stderr = pw
	cmd.WaitDelay = 2 * time.Second
	setProcAttr(cmd)
	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		return nil, err
	}
	attachJob(cmd)
	s := &session{ctx: ctx, cmd: cmd, re: re, tmp: tmp}
	s.lines = make(chan string, 256)
	s.exited = make(chan int, 1)
	s.stop = make(chan struct{})
	go s.read(pr)
	go func() {
		_ = cmd.Wait()
		_ = pw.Close()
		code := -1
		if ps := cmd.ProcessState; ps != nil {
			code = ps.ExitCode()
		}
		s.exited <- code
	}()
	return s, nil
}

func (s *session) read(pr *io.PipeReader) {
	defer close(s.lines)
	sc := bufio.NewScanner(pr)
	sc.Buffer(make([]byte, 0, 64*1024), maxLineBytes)
	for sc.Scan() {
		select {
		case s.lines <- sc.Text():
		case <-s.stop:
		}
	}
	_, _ = io.Copy(io.Discard, pr)
}

func (s *session) record(l string) {
	s.lineNo++
	if s.re.MatchString(l) {
		s.errCount++
		if len(s.errs) < maxReportedErrors {
			s.errs = append(s.errs, logErr{line: s.lineNo, text: clip(l, 150)})
		}
	}
}

func (s *session) drain(match func(string) bool) bool {
	if s.lines == nil {
		return false
	}
	t := time.NewTimer(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case l, ok := <-s.lines:
			if !ok {
				s.lines = nil
				return false
			}
			s.record(l)
			if match != nil && match(l) {
				return true
			}
		case <-t.C:
			return false
		}
	}
}

func (s *session) wait(match func(string) bool, limit time.Duration) waitResult {
	if s.done {
		if s.drain(match) {
			return wrMatched
		}
		return wrExited
	}
	t := time.NewTimer(limit)
	defer t.Stop()
	for {
		select {
		case l, ok := <-s.lines:
			if !ok {
				s.lines = nil
				continue
			}
			s.record(l)
			if match != nil && match(l) {
				return wrMatched
			}
		case code := <-s.exited:
			s.exitCode, s.done = code, true
			if s.drain(match) {
				return wrMatched
			}
			return wrExited
		case <-t.C:
			return wrTimeout
		case <-s.ctx.Done():
			return wrCancelled
		}
	}
}

func (s *session) logHint() string {
	if len(s.errs) == 0 {
		return ""
	}
	return "; log: " + redact(s.errs[0].text, s.tmp)
}

// aliveCause explains why a live process that missed its marker counts as stuck, or is empty for a plain timeout.
func (s *session) aliveCause() string {
	switch {
	case s.done:
		return ""
	case dialogOpen(s.cmd):
		return "it shows a system dialog"
	case s.errCount > 0:
		return "there are error lines in the log and a system error dialog may be open"
	}
	return ""
}

func (s *session) runSteps(plan *Plan, rep *Report) bool {
	if len(plan.Steps) == 0 {
		alive := *plan.AliveMS
		switch s.wait(nil, time.Duration(alive)*time.Millisecond) {
		case wrTimeout:
			if dialogOpen(s.cmd) {
				rep.add("process-still-alive", SevError, "startup", alive, alive, "the process is still alive but it shows a system dialog")
				return false
			}
			rep.add("no-markers", SevInfo, "startup", alive, alive, "the plan expects no markers: only that the game opens, does not close and logs no errors is verified")
			return true
		case wrExited:
			rep.add("process-exited", SevError, "startup", s.exitCode, nil, fmt.Sprintf("the process exited with code %d within the %d ms it had to stay open%s", s.exitCode, alive, s.logHint()))
		default:
			rep.markNotMeasured("cancelled", "run", "the run was cancelled")
		}
		return false
	}
	for _, st := range plan.Steps {
		marker := st.Marker
		ms := *st.TimeoutMS
		begin := time.Now()
		res := s.wait(func(l string) bool { return strings.Contains(l, marker) }, time.Duration(ms)*time.Millisecond)
		elapsed := time.Since(begin).Milliseconds()
		if res == wrMatched {
			rep.add("step-reached", SevInfo, st.Name, elapsed, ms, fmt.Sprintf("marker %q reached", marker))
			continue
		}
		switch res {
		case wrTimeout:
			if cause := s.aliveCause(); cause != "" {
				rep.add("process-still-alive", SevError, st.Name, elapsed, ms, fmt.Sprintf("the process is still alive but marker %q was not seen within %d ms; %s", marker, ms, cause))
			} else {
				rep.add("timeout", SevError, st.Name, elapsed, ms, fmt.Sprintf("marker %q not seen within %d ms", marker, ms))
			}
		case wrExited:
			rep.add("process-exited", SevError, st.Name, s.exitCode, nil, fmt.Sprintf("the process exited with code %d while waiting for marker %q%s", s.exitCode, marker, s.logHint()))
		default:
			rep.markNotMeasured("cancelled", "run", "the run was cancelled")
		}
		return false
	}
	return true
}

// shutdown kills the whole process tree (also when the main process already ended).
func (s *session) shutdown(rep *Report) {
	killTree(s.cmd)
	if s.done {
		s.drain(nil)
		return
	}
	if s.wait(nil, 5*time.Second) == wrTimeout {
		rep.add("process-still-alive", SevError, "process", nil, nil, "the process was still alive 5 s after it was killed")
	}
}

func (s *session) reportErrors(rep *Report) {
	if s.errCount == 0 {
		return
	}
	for _, e := range s.errs {
		text := redact(e.text, s.tmp)
		rep.add("log-error", SevError, fmt.Sprintf("log line %d", e.line), text, 0, "error line in the game log: "+text)
	}
	rep.add("log-errors", SevError, "log", s.errCount, 0, fmt.Sprintf("%d line(s) in the game log match the error pattern", s.errCount))
}
