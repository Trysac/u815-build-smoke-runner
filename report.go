package buildsmokerunner

import (
	"fmt"
	"strings"
	"time"
)

// VerdictPass is the verdict of a run without findings worse than info.
const VerdictPass = "pass"

// VerdictFail is the verdict of a run with at least one error finding.
const VerdictFail = "fail"

// VerdictAdvisory is the verdict of a run with warnings only.
const VerdictAdvisory = "advisory"

// VerdictNotMeasured is the verdict when nothing could be measured.
const VerdictNotMeasured = "not_measured"

// SevInfo is the severity of an informative finding.
const SevInfo = "info"

// SevWarning is the severity of a finding that does not fail the run.
const SevWarning = "warning"

// SevError is the severity of a finding that fails the run.
const SevError = "error"

// Input is a file the report was computed from.
type Input struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Finding is one measured fact. A missing measure is nil, never 0.
type Finding struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Subject  string `json:"subject"`
	Value    any    `json:"value"`
	Limit    any    `json:"limit"`
	Message  string `json:"message"`
}

// Report is the tool-report.v1 document (contract C5).
type Report struct {
	Tool         string    `json:"tool"`
	ToolVersion  string    `json:"tool_version"`
	Date         string    `json:"date"`
	Inputs       []Input   `json:"inputs"`
	ConfigSHA256 string    `json:"config_sha256"`
	Verdict      string    `json:"verdict"`
	Findings     []Finding `json:"findings"`
	Summary      string    `json:"summary"`

	notMeasured bool
	okNote      string
}

func newReport(now time.Time, cfg string) *Report {
	r := &Report{}
	r.Tool = ToolName
	r.ToolVersion = Version
	r.Date = now.UTC().Format(time.RFC3339)
	r.Inputs = []Input{}
	r.ConfigSHA256 = cfg
	r.Findings = []Finding{}
	return r
}

func (r *Report) add(rule, severity, subject string, value, limit any, message string) {
	r.Findings = append(r.Findings, Finding{
		Rule: clip(rule, 120), Severity: severity, Subject: clip(subject, 300),
		Value: value, Limit: limit, Message: clip(message, 300),
	})
}

func (r *Report) markNotMeasured(rule, subject, message string) {
	r.notMeasured = true
	r.add(rule, SevWarning, subject, nil, nil, message)
}

func (r *Report) hasError() bool {
	for _, f := range r.Findings {
		if f.Severity == SevError {
			return true
		}
	}
	return false
}

// finish computes verdict and one-line summary from the findings.
func (r *Report) finish() *Report {
	var firstErr, firstWarn *Finding
	for i := range r.Findings {
		f := &r.Findings[i]
		if f.Severity == SevError && firstErr == nil {
			firstErr = f
		}
		if f.Severity == SevWarning && firstWarn == nil {
			firstWarn = f
		}
	}
	note := r.okNote
	if note == "" {
		note = "no finding of severity error"
	}
	var s string
	switch {
	case firstErr != nil:
		r.Verdict = VerdictFail
		s = fmt.Sprintf("fail: %s at %s: %s", firstErr.Rule, firstErr.Subject, firstErr.Message)
	case r.notMeasured:
		r.Verdict = VerdictNotMeasured
		s = "not_measured: " + firstWarn.Message
	case firstWarn != nil:
		r.Verdict = VerdictAdvisory
		s = "advisory: " + note + "; " + firstWarn.Message
	default:
		r.Verdict = VerdictPass
		s = "pass: " + note
	}
	s = strings.Map(func(c rune) rune {
		if c == '\n' || c == '\r' {
			return ' '
		}
		return c
	}, s)
	r.Summary = clip(s, 200)
	return r
}

// ExitCode maps the verdict to the process exit code: 0 pass or advisory, 1 fail, 3 not measured.
func (r *Report) ExitCode() int {
	switch r.Verdict {
	case VerdictPass, VerdictAdvisory:
		return 0
	case VerdictFail:
		return 1
	}
	return 3
}

// Text renders the readable summary printed by the command.
func (r *Report) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "verdict: %s\n%s\n", r.Verdict, r.Summary)
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "- [%s] %s %s: %s\n", f.Severity, f.Rule, f.Subject, f.Message)
	}
	return b.String()
}
