package tiling

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// StateSchemaVersion is the version of the persisted layout state. A file with
// any other version is rejected and the caller falls back to the default.
const StateSchemaVersion = 1

// savedState is the on-disk shape of the one global layout: the full tree,
// including closed leaves, plus the active block's stable panel ID.
type savedState struct {
	SchemaVersion int     `json:"schemaVersion"`
	Tree          *Node   `json:"tree"`
	Active        PanelID `json:"active"`
}

// EncodeState serialises the layout as pretty JSON ending in a newline. The
// closed state of every view is part of the tree, so a restart restores both
// the shape and which views were hidden.
func (l *Layout) EncodeState() ([]byte, error) {
	if l == nil {
		return nil, errors.New("tiling: nil layout")
	}
	if err := validateTree(l.root); err != nil {
		return nil, err
	}
	active := l.active
	if active == "" && len(l.VisiblePanels()) > 0 {
		active = l.VisiblePanels()[0]
	}
	data, err := json.MarshalIndent(savedState{
		SchemaVersion: StateSchemaVersion,
		Tree:          l.root,
		Active:        active,
	}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("tiling: encode layout: %w", err)
	}
	return append(data, '\n'), nil
}

// DecodeState parses and validates persisted layout state. Invalid state is an
// error rather than a silently repaired layout; callers fall back to Default.
func DecodeState(data []byte) (*Layout, error) {
	var state savedState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("tiling: decode layout: %w", err)
	}
	if state.SchemaVersion != StateSchemaVersion {
		return nil, fmt.Errorf("tiling: layout schemaVersion %d, want %d", state.SchemaVersion, StateSchemaVersion)
	}
	if err := validateTree(state.Tree); err != nil {
		return nil, err
	}
	l := &Layout{root: state.Tree, active: state.Active}
	// The active block must name a visible panel; anything else (unknown,
	// closed, empty) falls back to the first visible panel in tree order.
	if n := l.leaf(l.active); n == nil || n.Closed {
		l.active = ""
		if visible := l.VisiblePanels(); len(visible) > 0 {
			l.active = visible[0]
		}
	}
	return l, nil
}

// validateTree proves that root is a well-formed layout for this prototype: a
// binary tree whose leaves are exactly the three known panels, each once, with
// unique non-empty split IDs, a valid axis and a ratio strictly between 0 and 1.
func validateTree(root *Node) error {
	if root == nil {
		return errors.New("tiling: layout tree is missing")
	}
	seenPanels := map[PanelID]bool{}
	seenIDs := map[string]bool{}
	var walk func(n *Node) error
	walk = func(n *Node) error {
		if n == nil {
			return errors.New("tiling: layout tree has a missing node")
		}
		switch n.Kind {
		case KindLeaf:
			if !n.Panel.Known() {
				return fmt.Errorf("tiling: unknown panel %q", n.Panel)
			}
			if seenPanels[n.Panel] {
				return fmt.Errorf("tiling: duplicate panel %q", n.Panel)
			}
			seenPanels[n.Panel] = true
			return nil
		case KindSplit:
			if n.ID == "" {
				return errors.New("tiling: split has no ID")
			}
			if seenIDs[n.ID] {
				return fmt.Errorf("tiling: duplicate split ID %q", n.ID)
			}
			seenIDs[n.ID] = true
			if n.Axis != AxisHorizontal && n.Axis != AxisVertical {
				return fmt.Errorf("tiling: split %q has invalid axis %q", n.ID, n.Axis)
			}
			if !(n.Ratio > 0 && n.Ratio < 1) {
				return fmt.Errorf("tiling: split %q ratio %v is not between 0 and 1", n.ID, n.Ratio)
			}
			if n.First == nil || n.Second == nil {
				return fmt.Errorf("tiling: split %q needs two children", n.ID)
			}
			if err := walk(n.First); err != nil {
				return err
			}
			return walk(n.Second)
		default:
			return fmt.Errorf("tiling: unknown node kind %q", n.Kind)
		}
	}
	if err := walk(root); err != nil {
		return err
	}
	for _, panel := range Panels() {
		if !seenPanels[panel] {
			return fmt.Errorf("tiling: layout is missing panel %q", panel)
		}
	}
	return nil
}

// SaveFile writes the state atomically: the JSON goes to a temporary file in
// the destination directory, is synced, and is renamed over path. A crash
// leaves either the old complete file or the new complete file, never a
// half-written layout. Missing parent directories are created.
func (l *Layout) SaveFile(path string) error {
	data, err := l.EncodeState()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("tiling: create state directory %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".layout-*.tmp")
	if err != nil {
		return fmt.Errorf("tiling: create temporary state file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("tiling: write state: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("tiling: sync state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("tiling: close state: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("tiling: set state permissions: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("tiling: replace state %s: %w", path, err)
	}
	return nil
}

// LoadFile reads layout state from path. A missing file is a fresh install and
// yields the default layout with no error. Unreadable, corrupt or invalid state
// yields the default layout together with the diagnostic error, so the
// prototype can open and tell the user instead of failing to start.
func LoadFile(path string) (*Layout, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), fmt.Errorf("tiling: read layout state %s: %w", path, err)
	}
	l, err := DecodeState(data)
	if err != nil {
		return Default(), fmt.Errorf("tiling: layout state %s: %w", path, err)
	}
	return l, nil
}
