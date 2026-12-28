package pane

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"runtime/debug"
	"sync"
	"time"

	"github.com/aaronjanse/3mux/ecma48"
	"github.com/aaronjanse/3mux/vterm"
	"github.com/aaronjanse/3mux/wm"
	"github.com/aaronjanse/pty"
)

// A Pane is a tiling unit representing a terminal
type Pane struct {
	born bool

	ptmx  *os.File
	cmd   *exec.Cmd
	vterm *vterm.VTerm

	selected     bool
	renderRect   wm.Rect
	renderer     ecma48.Renderer
	rendererSwap *rendererSwap

	activityMu      sync.Mutex
	activityHandler func()
	lastActivity    time.Time

	searchMode            bool
	searchText            string
	searchPos             int
	searchBackupScrollPos int
	searchDidShiftUp      bool
	searchResultsMode     bool
	searchDirection       SearchDirection

	Dead    bool
	OnDeath func(error)
}

func NewPane(renderer ecma48.Renderer, realShell bool, sessionID string, startDir string) wm.Node {
	shellPath, err := getShellPath()
	if err != nil {
		panic(err)
	}

	if !realShell {
		shellPath = "cat"
	}

	cmd := exec.Command(shellPath)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color") // FIXME we should decide whether we want 256color in $TERM
	cmd.Env = append(cmd.Env, fmt.Sprintf("THREEMUX=%s", sessionID))
	if startDir != "" {
		cmd.Dir = startDir
	}
	swap := &rendererSwap{target: renderer}
	t := &Pane{
		born:         false,
		renderer:     swap,
		rendererSwap: swap,
		cmd:          cmd,
	}

	ptmx, err := pty.Start(t.cmd)
	if err != nil {
		panic(err)
	}
	t.ptmx = ptmx

	parentSetCursor := func(x, y int) {
		if t.selected {
			t.renderer.SetCursor(x+t.renderRect.X, y+t.renderRect.Y)
		}
	}

	t.vterm = vterm.NewVTerm(swap, parentSetCursor)
	t.vterm.OnOutput = t.notifyActivity

	return t
}

func (t *Pane) SetRenderer(renderer ecma48.Renderer) {
	if t.rendererSwap != nil {
		t.rendererSwap.set(renderer)
	}
}

func (t *Pane) HandleMouse(x, y int, event ecma48.Parsed) bool {
	if t.vterm == nil || t.ptmx == nil {
		return false
	}
	if t.searchMode {
		return false
	}
	data := t.vterm.EncodeMouse(x, y, event)
	if len(data) == 0 {
		return false
	}
	if _, err := t.ptmx.Write(data); err != nil {
		return false
	}
	return true
}

func (t *Pane) SetActivityHandler(fn func()) {
	t.activityMu.Lock()
	t.activityHandler = fn
	t.activityMu.Unlock()
}

func (t *Pane) notifyActivity() {
	t.activityMu.Lock()
	if t.activityHandler == nil || time.Since(t.lastActivity) < 50*time.Millisecond {
		t.activityMu.Unlock()
		return
	}
	t.lastActivity = time.Now()
	fn := t.activityHandler
	t.activityMu.Unlock()
	fn()
}

var (
	ownProcessNameOnce sync.Once
	ownProcessName     string
)

func getOwnProcessName() string {
	ownProcessNameOnce.Do(func() {
		ownProcessName = processName(os.Getpid())
	})
	return ownProcessName
}

func (t *Pane) foregroundID() int {
	if t.ptmx != nil {
		if pgid := foregroundProcessID(t.ptmx); pgid > 0 {
			return pgid
		}
	}
	if t.cmd != nil && t.cmd.Process != nil {
		return t.cmd.Process.Pid
	}
	return 0
}

func (t *Pane) Title() string {
	pid := t.foregroundID()
	if pid <= 0 {
		return ""
	}
	name := processName(pid)
	if name == "" {
		return ""
	}
	if t.cmd != nil && t.cmd.Process != nil && pid == t.cmd.Process.Pid && name == getOwnProcessName() {
		// The forked shell has not exec'd yet; its comm still reports 3mux.
		return ""
	}
	return name
}

func (t *Pane) WorkingDir() string {
	pid := t.foregroundID()
	if pid <= 0 {
		return ""
	}
	return processCwd(pid)
}

func (t *Pane) SetRenderRect(fullscreen bool, x, y, w, h int) {
	t.renderRect = wm.Rect{X: x, Y: y, W: w, H: h}

	if !t.born {
		go func() {
			defer func() {
				if r := recover(); r != nil {
					t.Dead = true
					t.OnDeath(fmt.Errorf("%s\n%s",
						r.(error), debug.Stack(),
					))
				}
			}()

			t.vterm.ProcessStdout(bufio.NewReader(t.ptmx))

			t.Dead = true
			t.OnDeath(nil)
		}()
		t.born = true
	}

	if !t.vterm.IsPaused {
		t.vterm.Reshape(x, y, w, h)
		t.vterm.RedrawWindow()
	}

	t.resizeShell(w, h)
}

func (t *Pane) resizeShell(w, h int) {
	err := pty.Setsize(t.ptmx, &pty.Winsize{
		Rows: uint16(h), Cols: uint16(w),
		X: 16 * uint16(w), Y: 16 * uint16(h),
	})
	if err != nil {
		panic(err)
	}
}

func (t *Pane) ScrollDown() {
	t.vterm.ScrollbackDown()
}

func (t *Pane) ScrollUp() {
	t.vterm.ScrollbackUp()
}

func (t *Pane) IsDead() bool {
	return t.Dead
}

func (t *Pane) SetDeathHandler(onDeath func(error)) {
	t.OnDeath = onDeath
}

func (t *Pane) UpdateSelection(selected bool) {
	t.selected = selected
	if selected {
		t.vterm.RefreshCursor()
	}
}

func (t *Pane) HandleStdin(in ecma48.Output) {
	if t.searchMode {
		t.handleSearchStdin(string(in.Raw))
	} else {
		t.vterm.ScrollbackReset()
		_, err := t.ptmx.Write(t.vterm.ProcessStdin(in))
		if err != nil {
			panic(err)
		}
		t.vterm.RefreshCursor()
	}
}

func (t *Pane) Kill() {
	t.vterm.Kill()
	// FIXME: handle error
	t.ptmx.Close()
	// FIXME: handle error
	t.cmd.Process.Kill()

	t.Dead = true
}

func (t *Pane) SetPaused(pause bool) {
	t.vterm.ChangePause <- pause
	t.vterm.IsPaused = pause
}

func (t *Pane) Serialize() string {
	out := fmt.Sprintf("Term[%d,%d %dx%d]", t.renderRect.X, t.renderRect.Y, t.renderRect.W, t.renderRect.H)
	if t.selected {
		return out + "*"
	}
	return out
}

func (t *Pane) GetRenderRect() wm.Rect {
	return t.renderRect
}
