package main

// Linux build used for local integration tests and for developers with a manually registered host.
import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const exeSuffix = ""
const appExe = "VidPort"

func downloads() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Downloads"), err
}
func launch(path string) error { return exec.Command("/usr/bin/xdg-open", path).Start() }
func (a app) openFolder() error {
	if err := os.MkdirAll(a.folder, 0755); err != nil {
		return err
	}
	return launch(a.folder)
}
func prepare(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
}
func register(path string) error   { return fmt.Errorf("Windows only") }
func unregister(path string) error { return fmt.Errorf("Windows only") }
func setup() {
	fmt.Println("Настройка через установщик доступна в Windows.")
}
