// Package prompt asks the developer for project options in the terminal.
package prompt

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/MyagmardorjD/projgen/internal/options"
	"github.com/MyagmardorjD/projgen/internal/preset"
)

// ErrCancelled is returned when the developer does not confirm.
var ErrCancelled = errors.New("cancelled")

// Prompter reads answers from in and writes questions to out.
type Prompter struct {
	in  *bufio.Reader
	out io.Writer
}

func New(in io.Reader, out io.Writer) *Prompter {
	return &Prompter{in: bufio.NewReader(in), out: out}
}

// Request configures one Ask.
type Request struct {
	FixedDir      string          // from --out: skip the location question
	DefaultParent string          // default folder the project goes into
	Presets       []preset.Preset // offered first; none = no preset question
	Preset        *preset.Preset  // from --preset: use it without asking
}

// Ask walks through every option, shows a summary and asks to confirm.
// It returns the options and the project directory, <parent>/<name>.
// With a preset only the name, module and location are asked.
func (p *Prompter) Ask(r Request) (options.Options, string, error) {
	var o options.Options
	var err error

	chosen := r.Preset
	if chosen == nil && len(r.Presets) > 0 {
		cs := []options.Choice{{Value: "", Label: "Custom: choose everything yourself"}}
		for _, ps := range r.Presets {
			cs = append(cs, options.Choice{Value: ps.Name, Label: fmt.Sprintf("%s (%s)", ps.Name, ps.Summary())})
		}
		pick, err := p.choice("Start from a preset", cs)
		if err != nil {
			return o, "", err
		}
		for i := range r.Presets {
			if r.Presets[i].Name == pick {
				chosen = &r.Presets[i]
			}
		}
	}

	if o.Name, err = p.text("Project name", "my-service"); err != nil {
		return o, "", err
	}
	prefix := ""
	if chosen != nil {
		o = chosen.Options(o.Name)
		prefix = chosen.ModulePrefix
	} else if o.Language, err = p.choice("Language", options.Languages); err != nil {
		return o, "", err
	}
	moduleLabel := "Go module path"
	if o.Language == "java" {
		moduleLabel = "Java base package"
	}
	if o.Module, err = p.text(moduleLabel, options.ModuleFor(o.Language, prefix, o.Name)); err != nil {
		return o, "", err
	}
	fixedDir, defaultParent := r.FixedDir, r.DefaultParent
	dir := fixedDir
	if dir == "" {
		parent, err := p.text("Create in folder", defaultParent)
		if err != nil {
			return o, "", err
		}
		dir = filepath.Join(ExpandHome(parent), o.Name)
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return o, "", err
	}
	if chosen == nil {
		o, err = p.askStack(o)
	} else {
		err = o.Validate()
	}
	if err != nil {
		return o, "", err
	}

	if chosen != nil {
		fmt.Fprintf(p.out, "\nPreset: %s (%s)", chosen.Name, chosen.Source)
	}
	framework := o.Framework
	if o.Language == "java" {
		framework += " (maven)"
		if o.Gradle() {
			framework = o.Framework + " (gradle)"
		}
	}
	fmt.Fprintf(p.out, "\nSummary\n  name:       %s\n  module:       %s\n  location:     %s\n  language:     %s\n  framework:    %s\n  architecture: %s\n  database:     %s\n  extras:       %s\n",
		o.Name, o.Module, dir, o.Language, framework, o.Architecture, o.Database, strings.Join(o.Extras, ", "))
	ok, err := p.text("Create project? (y/n)", "y")
	if err != nil {
		return o, "", err
	}
	if !strings.EqualFold(ok, "y") && !strings.EqualFold(ok, "yes") {
		return o, "", ErrCancelled
	}
	return o, dir, nil
}

// ExpandHome replaces a leading "~" with the user's home directory.
func ExpandHome(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return expandHome(path, home, runtime.GOOS)
}

// expandHome is ExpandHome for a given home directory and OS. "~\" is only
// a home prefix on Windows; elsewhere a backslash is part of the file name.
func expandHome(path, home, goos string) string {
	if path == "~" || strings.HasPrefix(path, "~/") || (goos == "windows" && strings.HasPrefix(path, `~\`)) {
		return filepath.Join(home, path[1:])
	}
	return path
}

// askStack asks for the technology choices and validates them.
func (p *Prompter) askStack(o options.Options) (options.Options, error) {
	var err error
	if o.Framework, err = p.choice("Framework", options.Frameworks[o.Language]); err != nil {
		return o, err
	}
	if o.Language == "java" {
		if o.Build, err = p.choice("Build tool", options.Builds); err != nil {
			return o, err
		}
		if o.Build == "maven" {
			o.Build = "" // the default; project.yaml leaves it out
		}
	}
	if o.Architecture, err = p.choice("Architecture", options.Architectures); err != nil {
		return o, err
	}
	if o.Database, err = p.choice("Database", options.Databases); err != nil {
		return o, err
	}
	if o.Extras, err = p.multi("Extras", options.ExtrasFor(o.Language)); err != nil {
		return o, err
	}
	return o, o.Validate()
}

func (p *Prompter) line() (string, error) {
	s, err := p.in.ReadString('\n')
	if err != nil && (err != io.EOF || s == "") {
		return "", fmt.Errorf("reading answer: %w", err)
	}
	return strings.TrimSpace(s), nil
}

func (p *Prompter) text(label, def string) (string, error) {
	fmt.Fprintf(p.out, "%s [%s]: ", label, def)
	s, err := p.line()
	if err != nil {
		return "", err
	}
	if s == "" {
		return def, nil
	}
	return s, nil
}

// choice asks for one option by number; Enter picks the first.
func (p *Prompter) choice(label string, cs []options.Choice) (string, error) {
	for {
		fmt.Fprintf(p.out, "\n%s:\n", label)
		for i, c := range cs {
			fmt.Fprintf(p.out, "  %d) %s\n", i+1, c.Label)
		}
		fmt.Fprintf(p.out, "Choose 1-%d [1]: ", len(cs))
		s, err := p.line()
		if err != nil {
			return "", err
		}
		if s == "" {
			return cs[0].Value, nil
		}
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(cs) {
			return cs[n-1].Value, nil
		}
		fmt.Fprintf(p.out, "Please enter a number from 1 to %d.\n", len(cs))
	}
}

// multi asks for any number of options as "1,3"; Enter picks none.
func (p *Prompter) multi(label string, cs []options.Choice) ([]string, error) {
outer:
	for {
		fmt.Fprintf(p.out, "\n%s (comma-separated, Enter for none):\n", label)
		for i, c := range cs {
			fmt.Fprintf(p.out, "  %d) %s\n", i+1, c.Label)
		}
		fmt.Fprint(p.out, "Choose: ")
		s, err := p.line()
		if err != nil {
			return nil, err
		}
		if s == "" {
			return nil, nil
		}
		var out []string
		seen := map[int]bool{}
		for _, part := range strings.Split(s, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil || n < 1 || n > len(cs) {
				fmt.Fprintf(p.out, "%q is not a number from 1 to %d.\n", strings.TrimSpace(part), len(cs))
				continue outer
			}
			if !seen[n] {
				seen[n] = true
				out = append(out, cs[n-1].Value)
			}
		}
		return out, nil
	}
}
