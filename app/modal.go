package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"ofam.dev/o-mmd/codec"
	"ofam.dev/o-mmd/domain"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/form"
	"ofam.dev/ochazuke/widgets/input"
	"ofam.dev/ochazuke/widgets/picker"
)

func openModal(s core.State, st *EditorState, kind, focusID, targetID string) core.State {
	st.ModalKind = kind
	st.ModalTargetID = targetID
	st.ModalNotice = ""
	frame := core.Frame{
		ID:      "modal",
		Kind:    core.FrameModal,
		Mode:    "modal",
		FocusID: focusID,
	}
	s.Modals = append(slices.Clone(s.Modals), frame)
	return s
}

func closeModal(s core.State, st *EditorState) core.State {
	st.ClearModal()
	if n := len(s.Modals); n > 0 {
		s.Modals = slices.Clone(s.Modals[:n-1])
	}
	return s
}

func openPropsModal(s core.State, st *EditorState) core.State {
	nv, ok := st.SelectedNode()
	if !ok {
		st.SetStatus("Select a node first", "muted")
		return s
	}
	st.ModalForm = ProjectNodeForm(nv)
	return openModal(s, st, ModalProps, "modal.form", nv.ID())
}

func openLabelModal(s core.State, st *EditorState) core.State {
	nv, ok := st.SelectedNode()
	if !ok {
		st.SetStatus("Select a node first", "muted")
		return s
	}
	st.ModalForm = ProjectLabelForm(nv)
	return openModal(s, st, ModalLabel, "modal.form", nv.ID())
}

func openExportModal(s core.State, st *EditorState) core.State {
	st.ModalForm = ProjectExportForm(st.Diagram(), st.Path)
	return openModal(s, st, ModalExport, "modal.form", "")
}

func openHelpModal(s core.State, st *EditorState) core.State {
	return openModal(s, st, ModalHelp, "modal.help", "")
}

func openPaletteModal(s core.State, st *EditorState) core.State {
	specs := CommandSpecs()
	items := make([]picker.Item, 0, len(specs))
	for _, sp := range specs {
		if sp.ID == "raw.key" || sp.ID == "modal.key" || sp.ID == "modal.enter" || sp.ID == "modal.escape" || sp.ID == "modal.submit" {
			continue
		}
		items = append(items, picker.Item{
			ID:       sp.ID,
			Title:    sp.ID,
			Subtitle: sp.Description,
			Keywords: []string{sp.ID, sp.Description},
		})
	}
	p := picker.New("Commands", items)
	p.Placeholder = "type command name..."
	p.Filtering = false
	st.ModalPalette = p
	return openModal(s, st, ModalPalette, "modal.palette", "")
}

func registerModalHandlers(eng *core.Engine, st *EditorState) {
	eng.HandleScope("modal", "motion.down", func(s core.State, cmd core.Command) core.StepResult {
		switch st.ModalKind {
		case ModalProps, ModalLabel, ModalExport:
			if st.ModalForm != nil {
				st.ModalForm.HandleCommand(cmd)
			}
		case ModalPalette:
			if st.ModalPalette != nil {
				st.ModalPalette.HandleCommand(cmd)
			}
		}
		return core.Next(s)
	})

	eng.HandleScope("modal", "motion.up", func(s core.State, cmd core.Command) core.StepResult {
		switch st.ModalKind {
		case ModalProps, ModalLabel, ModalExport:
			if st.ModalForm != nil {
				st.ModalForm.HandleCommand(cmd)
			}
		case ModalPalette:
			if st.ModalPalette != nil {
				st.ModalPalette.HandleCommand(cmd)
			}
		}
		return core.Next(s)
	})

	eng.HandleScope("modal", form.CmdToggle, func(s core.State, cmd core.Command) core.StepResult {
		if st.ModalForm != nil {
			res, _ := st.ModalForm.HandleCommand(cmd)
			if res.Submitted {
				return core.Next(applyModalSubmit(s, st))
			}
		}
		return core.Next(s)
	})

	eng.HandleScope("modal", form.CmdCycle, func(s core.State, cmd core.Command) core.StepResult {
		if st.ModalForm != nil {
			st.ModalForm.HandleCommand(cmd)
		}
		return core.Next(s)
	})

	eng.Handle("modal.escape", func(s core.State, _ core.Command) core.StepResult {
		switch st.ModalKind {
		case ModalProps, ModalExport:
			if st.ModalForm != nil && st.ModalForm.Editing {
				st.ModalForm.HandleCommand(core.Command{ID: form.CmdStop})
				return core.Next(s)
			}
		case ModalPalette:
			if st.ModalPalette != nil && (st.ModalPalette.Filtering || st.ModalPalette.Query != "") {
				st.ModalPalette.SetQuery("")
				st.ModalPalette.Filtering = false
				return core.Next(s)
			}
		}
		return core.Next(closeModal(s, st))
	})

	eng.Handle("modal.enter", func(s core.State, _ core.Command) core.StepResult {
		switch st.ModalKind {
		case ModalHelp:
			return core.Next(closeModal(s, st))
		case ModalPalette:
			if st.ModalPalette == nil {
				return core.Next(closeModal(s, st))
			}
			it, ok := st.ModalPalette.Focused()
			s = closeModal(s, st)
			if !ok {
				return core.Next(s)
			}
			return core.Next(s, core.EmitEffect{Command: core.Command{ID: it.ID, Source: "palette"}})
		case ModalLabel:
			if st.ModalForm == nil {
				return core.Next(closeModal(s, st))
			}
			return core.Next(applyModalSubmit(s, st))
		case ModalProps, ModalExport:
			if st.ModalForm == nil {
				return core.Next(closeModal(s, st))
			}
			if st.ModalForm.Editing {
				st.ModalForm.HandleCommand(core.Command{ID: form.CmdStop})
				return core.Next(s)
			}
			if st.ModalForm.OnSubmitRow() {
				return core.Next(applyModalSubmit(s, st))
			}
			if st.ModalForm.Editable() {
				st.ModalForm.HandleCommand(core.Command{ID: form.CmdEdit})
				return core.Next(s)
			}
			st.ModalForm.HandleCommand(core.Command{ID: form.CmdToggle})
			return core.Next(s)
		}
		return core.Next(closeModal(s, st))
	})

	eng.Handle("modal.submit", func(s core.State, _ core.Command) core.StepResult {
		switch st.ModalKind {
		case ModalProps, ModalLabel, ModalExport:
			return core.Next(applyModalSubmit(s, st))
		case ModalHelp:
			return core.Next(closeModal(s, st))
		}
		return core.Next(s)
	})

	eng.Handle("modal.key", func(s core.State, cmd core.Command) core.StepResult {
		key := cmd.Arg("key")
		text := cmd.Arg("text")
		return core.Next(handleModalPassThrough(s, st, key, text))
	})
}

func handleModalPassThrough(s core.State, st *EditorState, key, text string) core.State {
	switch st.ModalKind {
	case ModalHelp:
		if key == "q" || key == "?" {
			return closeModal(s, st)
		}
		return s

	case ModalPalette:
		p := st.ModalPalette
		if p == nil {
			return s
		}
		switch key {
		case "/":
			p.Filtering = true
		case "backspace":
			p.BackspaceQuery()
		case "space":
			p.Filtering = true
			p.AppendQuery(" ")
		default:
			if text != "" {
				p.Filtering = true
				p.AppendQuery(text)
			}
		}
		return s

	case ModalProps, ModalLabel, ModalExport:
		f := st.ModalForm
		if f == nil {
			return s
		}
		if f.Editing {
			switch key {
			case "backspace":
				f.HandleCommand(core.Command{ID: form.CmdBackspace})
			case "space":
				f.HandleCommand(core.Command{ID: form.CmdInsert, Args: map[string]any{"text": " "}})
			case "ctrl+u":
				f.HandleCommand(core.Command{ID: input.CmdKillLineBack})
			case "ctrl+w":
				f.HandleCommand(core.Command{ID: input.CmdKillWordBack})
			case "ctrl+a", "home":
				f.HandleCommand(core.Command{ID: input.CmdLineStart})
			case "ctrl+e", "end":
				f.HandleCommand(core.Command{ID: input.CmdLineEnd})
			case "left":
				f.HandleCommand(core.Command{ID: input.CmdCharLeft})
			case "right":
				f.HandleCommand(core.Command{ID: input.CmdCharRight})
			default:
				if text != "" {
					f.HandleCommand(core.Command{ID: form.CmdInsert, Args: map[string]any{"text": text}})
				}
			}
			return s
		}
		// Not editing a text field: allow quick 'i' to begin editing, 'q' to close.
		// All other keys (including background canvas keys) are absorbed cleanly!
		switch key {
		case "i":
			if f.Editable() {
				f.HandleCommand(core.Command{ID: form.CmdEdit})
			}
		case "q":
			return closeModal(s, st)
		}
		return s
	}
	return s
}

func applyModalSubmit(s core.State, st *EditorState) core.State {
	if st.ModalForm == nil {
		return closeModal(s, st)
	}
	res, _ := st.ModalForm.HandleCommand(core.Command{ID: form.CmdSubmit})
	if !res.Submitted {
		st.ModalNotice = "Fix fields: " + strings.Join(res.ErrorFields, ", ")
		return s
	}

	switch st.ModalKind {
	case ModalLabel:
		return submitLabelForm(s, st)
	case ModalProps:
		return submitPropsForm(s, st)
	case ModalExport:
		return submitExportForm(s, st, res.Values)
	}
	return closeModal(s, st)
}

func submitLabelForm(s core.State, st *EditorState) core.State {
	lbl := strings.TrimSpace(fmt.Sprint(st.ModalForm.Values["label"]))
	next, cs, err := st.Diagram().SetNodeProp(st.Path, st.ModalTargetID, "label", lbl)
	if err != nil {
		st.ModalNotice = err.Error()
		return s
	}
	st.CommitDiagram(next, cs, true)
	return closeModal(s, st)
}

func submitPropsForm(s core.State, st *EditorState) core.State {
	targetID := st.ModalTargetID
	lv := st.ActiveLevel()
	nv, ok := lv.Node(targetID)
	if !ok {
		st.ModalNotice = fmt.Sprintf("node %q not found", targetID)
		return s
	}

	next := st.Diagram()
	changed := false
	newID := targetID

	// Apply every property exposed by nv.Properties() uniformly (zero omissions).
	for _, prop := range nv.Properties() {
		rawVal, exists := st.ModalForm.Values[prop.Key]
		if !exists {
			continue
		}
		val := strings.TrimSpace(fmt.Sprint(rawVal))
		if rawVal == nil {
			val = ""
		}
		if prop.Key == "id" {
			newID = val
			continue
		}
		if val == prop.Value {
			continue
		}
		updated, _, err := next.SetNodeProp(st.Path, targetID, prop.Key, val)
		if err != nil {
			st.ModalNotice = fmt.Sprintf("%s: %v", prop.Key, err)
			return s
		}
		next = updated
		changed = true
	}

	// Optional new custom property ("key=value").
	if rawNew, ok := st.ModalForm.Values["newProp"]; ok && rawNew != nil {
		spec := strings.TrimSpace(fmt.Sprint(rawNew))
		if spec != "" {
			k, v, hasEq := strings.Cut(spec, "=")
			k = strings.TrimSpace(k)
			v = strings.TrimSpace(v)
			if !hasEq || k == "" {
				st.ModalNotice = "newProp must be key=value"
				return s
			}
			updated, _, err := next.SetNodeProp(st.Path, targetID, k, v)
			if err != nil {
				st.ModalNotice = err.Error()
				return s
			}
			next = updated
			changed = true
		}
	}

	// Apply ID rename last so all prior SetNodeProp calls addressed targetID cleanly.
	if newID != targetID {
		updated, _, err := next.SetNodeProp(st.Path, targetID, "id", newID)
		if err != nil {
			st.ModalNotice = fmt.Sprintf("id: %v", err)
			return s
		}
		next = updated
		changed = true
		if st.SelectedID == targetID {
			st.SelectedID = newID
		}
		if st.ConnectFromID == targetID {
			st.ConnectFromID = newID
		}
	}

	if changed {
		st.CommitDiagram(next, domain.ChangeSet{
			Op:      "edit-node-props",
			Summary: fmt.Sprintf("updated properties of %s", newID),
			Path:    st.Path,
			Target:  newID,
		}, true)
	} else {
		st.SetStatus("No property changes", "muted")
	}
	return closeModal(s, st)
}

func submitExportForm(s core.State, st *EditorState, vals map[string]any) core.State {
	kind := strings.ToLower(strings.TrimSpace(fmt.Sprint(vals["kind"])))
	outPath := strings.TrimSpace(fmt.Sprint(vals["output"]))
	depth := 0
	if d, ok := vals["depth"].(int); ok {
		depth = d
	} else if ds := strings.TrimSpace(fmt.Sprint(vals["depth"])); ds != "" && ds != "<nil>" {
		depth, _ = strconv.Atoi(ds)
	}
	theme := ""
	if tv, ok := vals["theme"]; ok && tv != nil {
		theme = strings.TrimSpace(fmt.Sprint(tv))
	}

	var data []byte
	var err error
	switch kind {
	case "level":
		data, err = codec.ExportLevel(st.Diagram(), st.Path)
	case "flatten":
		data, err = codec.ExportFlattened(st.Diagram(), depth)
	case "markdown":
		data, err = codec.ExportMarkdownBundle(st.Diagram())
	case "ommd":
		data, err = codec.OMMD().Encode(st.Diagram(), codec.DefaultEncodeOptions())
	case "svg", "png", "html":
		mmd, merr := codec.ExportLevel(st.Diagram(), st.Path)
		if merr != nil {
			st.ModalNotice = merr.Error()
			return s
		}
		res, eerr := codec.ExportViaOMermaid(mmd, codec.ExportOptions{
			Format: kind,
			Theme:  theme,
			Output: outPath,
		})
		if eerr != nil {
			st.ModalNotice = eerr.Error()
			return s
		}
		st.SetStatus(fmt.Sprintf("Exported %s (%d bytes) -> %s", res.Format, res.Bytes, res.Path), "accent")
		return closeModal(s, st)
	default:
		st.ModalNotice = fmt.Sprintf("unknown export kind %q", kind)
		return s
	}
	if err != nil {
		st.ModalNotice = err.Error()
		return s
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		st.ModalNotice = err.Error()
		return s
	}
	st.SetStatus(fmt.Sprintf("Exported %s (%d bytes) -> %s", kind, len(data), outPath), "accent")
	return closeModal(s, st)
}
