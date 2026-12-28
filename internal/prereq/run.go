package prereq

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"time"
)

func outputWithin(cmd *exec.Cmd, d time.Duration) ([]byte, error) {
	type res struct {
		out []byte
		err error
	}
	ch := make(chan res, 1)
	go func() { o, e := cmd.Output(); ch <- res{o, e} }()
	select {
	case r := <-ch:
		return r.out, r.err
	case <-time.After(d):
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		return nil, errors.New("timed out")
	}
}

// openTerminal writes the script and opens it in a new terminal window.
func openTerminal(s script) error {
	path, err := writeScript(s)
	if err != nil {
		return err
	}
	switch runtime.GOOS {
	case "windows":
		// Start-Process opens a new window in the person's session. The
		// argument string is quoted by hand, as Start-Process joins a list
		// without quoting it.
		arg := `-NoProfile -ExecutionPolicy Bypass -NoExit -File "` + path + `"`
		cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command",
			"Start-Process powershell -ArgumentList "+psQuote(arg))
		hide(cmd)
		if err := cmd.Run(); err != nil {
			os.Remove(path)
			return ErrNoTerminal
		}
		return nil
	case "darwin":
		if err := exec.Command("open", "-a", "Terminal", path).Run(); err != nil {
			os.Remove(path)
			return ErrNoTerminal
		}
		return nil
	}
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		os.Remove(path)
		return ErrNoTerminal
	}
	for _, t := range linuxTerminals(path) {
		if _, err := exec.LookPath(t[0]); err != nil {
			continue
		}
		cmd := exec.Command(t[0], t[1:]...)
		if err := cmd.Start(); err == nil {
			go cmd.Wait()
			return nil
		}
	}
	os.Remove(path)
	return ErrNoTerminal
}

func linuxTerminals(path string) [][]string {
	var list [][]string
	if t := os.Getenv("TERMINAL"); t != "" {
		list = append(list, []string{t, "-e", "sh", path})
	}
	return append(list,
		[]string{"x-terminal-emulator", "-e", "sh", path},
		[]string{"gnome-terminal", "--", "sh", path},
		[]string{"konsole", "-e", "sh", path},
		[]string{"xfce4-terminal", "-x", "sh", path},
		[]string{"kgx", "--", "sh", path},
		[]string{"tilix", "-e", "sh " + path},
		[]string{"kitty", "sh", path},
		[]string{"alacritty", "-e", "sh", path},
		[]string{"foot", "sh", path},
		[]string{"wezterm", "start", "--", "sh", path},
		[]string{"xterm", "-e", "sh", path},
	)
}
