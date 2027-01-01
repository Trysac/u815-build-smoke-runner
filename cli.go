package buildsmokerunner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const usageText = `build-smoke-runner: smoke-test a Windows game build (Unity or Unreal).

Usage:
  smoke run <exe> --plan plan.json [--out dir]
  smoke manifest <build-folder> --version V --commit HEX --engine unity|unreal --platform P [--date RFC3339] [--boot-marker TEXT]...
  smoke help

Exit codes: 0 pass or advisory, 1 findings with severity error, 2 usage or configuration, 3 not measured.
The run writes only a temporary copy of the build and the --out folder; the real save folder is only read.
`

// Main runs the smoke command with the production dependencies and returns the exit code.
func Main(args []string, stdout, stderr io.Writer) int {
	return Run(context.Background(), args, stdout, stderr, DefaultDeps())
}

// Run runs the smoke command. args excludes the program name.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer, d Deps) int {
	if len(args) == 0 {
		return fail(stderr, newErr(CodeUsage, "no command given; try 'smoke help'"))
	}
	switch args[0] {
	case "run":
		return cmdRun(ctx, args[1:], stdout, stderr, d)
	case "manifest":
		return cmdManifest(args[1:], stdout, stderr, d)
	case "help", "--help", "-h":
		_, _ = io.WriteString(stdout, usageText)
		return 0
	}
	return fail(stderr, newErr(CodeUsage, "unknown command %q", clip(args[0], 40)))
}

func fail(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "error %s\n", err)
	return ExitCodeFor(err)
}

func lastValue(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}

func parseArgs(args []string, valued map[string]bool) ([]string, map[string][]string, error) {
	var pos []string
	flags := map[string][]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") {
			pos = append(pos, a)
			continue
		}
		name, val, has := strings.Cut(a[2:], "=")
		if !valued[name] {
			return nil, nil, newErr(CodeUsage, "unknown option %q", clip(a, 40))
		}
		if !has {
			i++
			if i >= len(args) {
				return nil, nil, newErr(CodeUsage, "option --%s needs a value", name)
			}
			val = args[i]
			if strings.HasPrefix(val, "--") {
				return nil, nil, newErr(CodeUsage, "option --%s needs a value, got the option %q (write --%s=VALUE for a value that starts with --)", name, clip(val, 40), name)
			}
		}
		flags[name] = append(flags[name], val)
	}
	return pos, flags, nil
}

func cmdRun(ctx context.Context, args []string, stdout, stderr io.Writer, d Deps) int {
	pos, fl, err := parseArgs(args, map[string]bool{"plan": true, "out": true})
	if err != nil {
		return fail(stderr, err)
	}
	if len(pos) > 1 {
		return fail(stderr, newErr(CodeUsage, "run takes at most one executable"))
	}
	opt := Options{PlanPath: lastValue(fl["plan"]), OutDir: lastValue(fl["out"])}
	if len(pos) == 1 {
		opt.Exe = pos[0]
	}
	if opt.OutDir == "" {
		opt.OutDir = "smoke-out"
	}
	rep, err := RunSmoke(ctx, opt, d)
	if err != nil {
		return fail(stderr, err)
	}
	data, _ := json.MarshalIndent(rep, "", "  ")
	werr := os.MkdirAll(opt.OutDir, 0o755)
	if werr == nil {
		werr = os.WriteFile(filepath.Join(opt.OutDir, "report.json"), append(data, '\n'), 0o644)
	}
	_, _ = fmt.Fprint(stdout, rep.Text())
	if werr != nil {
		return fail(stderr, newErr(CodeIO, "the report file could not be written"))
	}
	_, _ = fmt.Fprintln(stdout, "report: report.json in the output folder")
	return rep.ExitCode()
}

func cmdManifest(args []string, stdout, stderr io.Writer, d Deps) int {
	valued := map[string]bool{"version": true, "commit": true, "engine": true, "platform": true, "date": true, "boot-marker": true}
	pos, fl, err := parseArgs(args, valued)
	if err != nil {
		return fail(stderr, err)
	}
	if len(pos) != 1 {
		return fail(stderr, newErr(CodeUsage, "manifest needs exactly one build folder"))
	}
	d = d.fill()
	now := d.Now()
	if v := lastValue(fl["date"]); v != "" {
		t, perr := time.Parse(time.RFC3339, v)
		if perr != nil {
			return fail(stderr, newErr(CodeUsage, "--date must be an RFC 3339 date-time"))
		}
		now = t
	}
	opts := ManifestOptions{Version: lastValue(fl["version"]), Commit: lastValue(fl["commit"]), Engine: lastValue(fl["engine"]), Platform: lastValue(fl["platform"]), BootMarkers: fl["boot-marker"]}
	m, err := BuildManifest(pos[0], opts, now)
	if err != nil {
		return fail(stderr, err)
	}
	data, _ := json.MarshalIndent(m, "", "  ")
	_, _ = fmt.Fprintln(stdout, string(data))
	_, _ = fmt.Fprintf(stderr, "manifest: %d file(s), engine %s, commit %s\n", len(m.Files), m.Engine, m.Commit)
	return 0
}
