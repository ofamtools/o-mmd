package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	tea "charm.land/bubbletea/v2"

	"ofam.dev/o-mmd/codec"
	"ofam.dev/o-mmd/domain"
	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
	otea "ofam.dev/ochazuke/tea"
	"ofam.dev/ochazuke/ui"
)

// Options configures a new o-mmd TUI session.
type Options struct {
	FilePath string
	Format   string
	Diagram  *domain.Diagram
	Theme    string
	Split    bool
	Outline  bool
}

// Session bundles the live EditorState, core.Engine, and otea.Shell for interactive or headless runs.
type Session struct {
	State  *EditorState
	Engine *core.Engine
	Shell  *otea.Shell
	Config ConfigBundle
}

// NewSession builds a fully wired Session ready for interactive or headless use.
func NewSession(opts Options) (*Session, error) {
	cfg, err := LoadConfig()
	if err != nil {
		return nil, err
	}
	if opts.Theme != "" {
		cfg.Settings.Theme = opts.Theme
	}
	if opts.Split {
		cfg.Settings.SplitView = true
	}
	if opts.Outline {
		cfg.Settings.ShowOutline = true
	}

	d, format, diagNote, err := loadInitialDiagram(opts)
	if err != nil {
		return nil, err
	}

	st := NewEditorState(d, opts.FilePath, format, cfg)
	if diagNote != "" {
		st.SetStatus(diagNote, "class.biz")
	}

	specs := CommandSpecs()
	allBindings := slices.Concat(cfg.Bindings, config.DefaultAliases())
	km, err := core.NewKeymap(cfg.Modes, allBindings, specs...)
	if err != nil {
		return nil, fmt.Errorf("compile keymap: %w", err)
	}

	eng := core.NewEngine(km)
	registerHandlers(eng, st)

	initial := core.NewState(core.Frame{
		ID:      "editor",
		FocusID: "canvas",
		Mode:    "normal",
	})

	viewFn := func(s core.State) ui.ViewNode {
		if s.Width > 0 && s.Height > 0 && (s.Width != st.Width || s.Height != st.Height) {
			st.Width, st.Height = s.Width, s.Height
			st.CanvasW, st.CanvasH = estimateCanvasSize(st.Width, st.Height, st.Settings)
		}
		return Render(st, eng, cfg.Bindings, s)
	}

	sh := otea.New(eng, initial, viewFn, st.ActiveTheme())
	sh.AppFacts = func(core.State) map[string]any {
		return Facts(st)
	}
	sh.OnPassThrough = func(e core.PassToWidgetEffect) tea.Cmd {
		if e.Mouse != nil {
			return nil
		}
		mode := eng.Mode(sh.State)
		var cmdID string
		switch {
		case mode == "modal" || st.ModalKind != ModalNone:
			cmdID = "modal.key"
		case mode == "raw" || e.NodeID == "raw":
			cmdID = "raw.key"
		default:
			return nil
		}
		return func() tea.Msg {
			return core.CommandEvent{
				Command: core.Command{
					ID:   cmdID,
					Args: map[string]any{"key": e.Key, "text": e.Text},
				},
			}
		}
	}
	sh.OnEmit = func(cmd core.Command) tea.Cmd {
		return func() tea.Msg {
			return core.CommandEvent{Command: cmd}
		}
	}
	sh.OnCustom = func(e core.CustomEffect) tea.Cmd {
		if e.Kind == "theme" {
			if th, ok := e.Data.(ui.Theme); ok {
				sh.Theme = th
			}
		}
		return nil
	}

	return &Session{
		State:  st,
		Engine: eng,
		Shell:  sh,
		Config: cfg,
	}, nil
}

// NewShell returns a ready-to-run *otea.Shell for opts.
func NewShell(opts Options) (*otea.Shell, error) {
	sess, err := NewSession(opts)
	if err != nil {
		return nil, err
	}
	return sess.Shell, nil
}

// Run launches the interactive Bubble Tea program for opts.
func Run(opts Options) error {
	sh, err := NewShell(opts)
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(sh).Run()
	return err
}

func loadInitialDiagram(opts Options) (domain.Diagram, string, string, error) {
	if opts.Diagram != nil {
		format := opts.Format
		if format == "" {
			format = "mmd"
		}
		return *opts.Diagram, format, "", nil
	}
	if opts.FilePath == "" {
		format := opts.Format
		if format == "" {
			format = "mmd"
		}
		return domain.SampleC4(), format, "Loaded starter C4 Order Fulfillment diagram · enter to zoom in", nil
	}
	raw, err := os.ReadFile(opts.FilePath)
	if err != nil {
		if os.IsNotExist(err) {
			format := opts.Format
			if format == "" {
				format = codec.ForPath(opts.FilePath).Format()
			}
			return domain.New(domain.DirTD), format, "New diagram: " + opts.FilePath, nil
		}
		return domain.Diagram{}, "", "", err
	}
	c := codec.ForPath(opts.FilePath)
	if opts.Format != "" {
		if fc, ok := codec.ForFormat(opts.Format); ok {
			c = fc
		}
	}
	res := c.Decode(raw, codec.DecodeOptions{
		BaseDir:  filepath.Dir(opts.FilePath),
		FilePath: opts.FilePath,
	})
	if !res.OK() {
		errs := res.Errors()
		return domain.Diagram{}, "", "", fmt.Errorf("parse %s L%d:%d: %s", opts.FilePath, errs[0].Line, errs[0].Column, errs[0].Message)
	}
	return res.Diagram(), c.Format(), fmt.Sprintf("Opened %s", filepath.Base(opts.FilePath)), nil
}
