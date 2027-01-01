package buildsmokerunner

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// EngineUnity selects the Unity isolation argument.
const EngineUnity = "unity"

// EngineUnreal selects the Unreal isolation argument.
const EngineUnreal = "unreal"

// The exception part has no leading word boundary: engines log type names such as FileNotFoundException.
const defaultErrorPattern = `(?i)(\b(error|fatal|assert(ion)?)\b|exception\b)`

const maxSteps = 100

const maxLimitMS = 3600000

// Step is one marker the game must log within its own time limit.
type Step struct {
	Name      string `json:"name"`
	Marker    string `json:"marker,omitempty"`
	TimeoutMS *int   `json:"timeout_ms"`
}

// Plan is the smoke plan (it doubles as the limits file of the report).
type Plan struct {
	Engine       string   `json:"engine"`
	Steps        []Step   `json:"steps"`
	AliveMS      *int     `json:"alive_ms"`
	Isolation    *bool    `json:"isolation"`
	SaveDir      string   `json:"save_dir"`
	ErrorPattern string   `json:"error_pattern"`
	Args         []string `json:"args"`

	errRe *regexp.Regexp
}

// Isolated reports whether the game accepts the data-isolation argument (default true).
func (p *Plan) Isolated() bool { return p.Isolation == nil || *p.Isolation }

func badMS(v int) bool { return v < 1 || v > maxLimitMS }

// ParsePlan parses and validates a plan document.
func ParsePlan(data []byte) (*Plan, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var p Plan
	if err := dec.Decode(&p); err != nil {
		return nil, newErr(CodePlanInvalid, "plan is not a valid plan document: %s", clip(err.Error(), 100))
	}
	if dec.More() {
		return nil, newErr(CodePlanInvalid, "plan has data after the JSON object")
	}
	if p.Engine != EngineUnity && p.Engine != EngineUnreal {
		return nil, newErr(CodePlanInvalid, "engine must be unity or unreal")
	}
	if len(p.Steps) > maxSteps {
		return nil, newErr(CodePlanInvalid, "more than %d steps", maxSteps)
	}
	seen := map[string]bool{}
	for i := range p.Steps {
		st := &p.Steps[i]
		if st.Name == "" || len(st.Name) > 120 || strings.ContainsAny(st.Name, "\r\n") {
			return nil, newErr(CodePlanInvalid, "step %d needs a name of 1 to 120 characters on one line", i+1)
		}
		if seen[st.Name] {
			return nil, newErr(CodePlanInvalid, "step name %q is repeated", clip(st.Name, 60))
		}
		seen[st.Name] = true
		if st.Marker == "" {
			st.Marker = "SMOKE:" + st.Name
		}
		if len(st.Marker) > 300 || strings.ContainsAny(st.Marker, "\r\n") {
			return nil, newErr(CodePlanInvalid, "marker of step %q is too long or has a line break", clip(st.Name, 60))
		}
		if st.TimeoutMS != nil && badMS(*st.TimeoutMS) {
			return nil, newErr(CodePlanInvalid, "timeout_ms of step %q must be 1 to %d", clip(st.Name, 60), maxLimitMS)
		}
	}
	if p.AliveMS != nil && badMS(*p.AliveMS) {
		return nil, newErr(CodePlanInvalid, "alive_ms must be 1 to %d", maxLimitMS)
	}
	pat := p.ErrorPattern
	if pat == "" {
		pat = defaultErrorPattern
	}
	if len(pat) > 500 {
		return nil, newErr(CodePlanInvalid, "error_pattern is longer than 500 characters")
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return nil, newErr(CodePlanInvalid, "error_pattern is not a valid regular expression")
	}
	p.errRe = re
	if len(p.Args) > 50 {
		return nil, newErr(CodePlanInvalid, "more than 50 args")
	}
	for _, a := range p.Args {
		if len(a) > 500 {
			return nil, newErr(CodePlanInvalid, "an arg is longer than 500 characters")
		}
	}
	return &p, nil
}

// addNoLimitFindings reports every limit the plan does not give; each one fails the run.
func (p *Plan) addNoLimitFindings(rep *Report) bool {
	missing := false
	for _, st := range p.Steps {
		if st.TimeoutMS == nil {
			missing = true
			rep.add("no-limit", SevError, st.Name, nil, nil, "the plan gives no timeout_ms for this step; nothing was launched")
		}
	}
	if len(p.Steps) == 0 && p.AliveMS == nil {
		missing = true
		rep.add("no-limit", SevError, "alive_ms", nil, nil, "the plan has no steps and no alive_ms; nothing was launched")
	}
	return missing
}
