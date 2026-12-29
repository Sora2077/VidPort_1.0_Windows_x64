package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const exeSuffix = ".exe"
const appExe = "VidPort.exe"

func downloads() (string, error) {
	path, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	if err == nil && path != "" {
		return path, nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Downloads"), err
}

func launch(path string) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, p, nil, nil, windows.SW_SHOWNORMAL)
}
func (a app) openFolder() error {
	if err := os.MkdirAll(a.folder, 0755); err != nil {
		return err
	}
	return launch(a.folder)
}
func prepare(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	// yt-dlp.exe starts a child and may have ffmpeg attached. Cancel only this process tree.
	c.Cancel = func() error {
		dir, err := windows.GetSystemDirectory()
		if err == nil {
			stop := exec.Command(filepath.Join(dir, "taskkill.exe"), "/PID", fmt.Sprint(c.Process.Pid), "/T", "/F")
			stop.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
			if stop.Run() == nil {
				return nil
			}
		}
		return c.Process.Kill()
	}
}

var hostKeys = []string{
	`Software\Google\Chrome\NativeMessagingHosts\` + hostName,
	`Software\Microsoft\Edge\NativeMessagingHosts\` + hostName,
}

func register(path string) error {
	for _, key := range hostKeys {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.SET_VALUE)
		if err != nil {
			return err
		}
		err = k.SetStringValue("", path)
		k.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
func unregister(path string) error {
	for _, key := range hostKeys {
		k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
		if err == registry.ErrNotExist {
			continue
		}
		if err != nil {
			return err
		}
		val, _, err := k.GetStringValue("")
		k.Close()
		if err == nil && strings.EqualFold(val, path) {
			if err := registry.DeleteKey(registry.CURRENT_USER, key); err != nil {
				return err
			}
		}
	}
	return nil
}
func setup() {
	windows.SetConsoleOutputCP(65001)
	base, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil || !filepath.IsAbs(base) {
		fmt.Println("Не найдена папка LocalAppData.")
		pause()
		return
	}
	installer(filepath.Join(base, "VidPort"))
}
