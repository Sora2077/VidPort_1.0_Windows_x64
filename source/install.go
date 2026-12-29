package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var console = bufio.NewReader(os.Stdin)

func ask(prompt string) string {
	fmt.Print(prompt)
	s, err := console.ReadString('\n')
	if err != nil {
		return "quit"
	}
	return strings.TrimSpace(s)
}
func pause()                              { ask("\nНажмите Enter, чтобы закрыть это окно.") }
func manifestLocation(root string) string { return filepath.Join(root, hostName+".json") }
func hostManifest(root string) []byte {
	data, _ := json.MarshalIndent(map[string]any{"name": hostName, "description": "VidPort • YouTube", "path": filepath.Join(root, appExe), "type": "stdio", "allowed_origins": []string{origin()}}, "", "  ")
	return data
}
func installApp(root, exe string) error {
	dest := filepath.Join(root, appExe)
	if !strings.EqualFold(dest, exe) {
		stage, err := os.MkdirTemp(root, "update-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(stage)
		tmp := filepath.Join(stage, appExe)
		if err := copyLocal(tmp, exe); err != nil {
			return err
		}
		if err := os.Rename(tmp, dest); err != nil {
			return err
		}
	}
	err := fs.WalkDir(assets, "extension", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(root, filepath.FromSlash(path))
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		data, err := assets.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0644)
	})
	if err != nil {
		return err
	}
	m := manifestLocation(root)
	if err := os.WriteFile(m, hostManifest(root), 0644); err != nil {
		return err
	}
	return register(m)
}

// Remove only known app files. The user's Downloads folder is never an uninstall target.
func uninstall(root, exe string) error {
	if strings.EqualFold(exe, filepath.Join(root, appExe)) {
		return errors.New("для удаления запустите VidPort.exe из распакованного архива")
	}
	if err := unregister(manifestLocation(root)); err != nil {
		return err
	}
	files := []string{manifestLocation(root), filepath.Join(root, appExe)}
	for _, c := range pinned {
		for name := range c.targets {
			files = append(files, filepath.Join(root, "bin", name))
		}
	}
	fs.WalkDir(assets, "extension", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, filepath.Join(root, filepath.FromSlash(path)))
		}
		return err
	})
	for _, file := range files {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	for _, p := range []string{"extension/icons", "extension", "bin", "."} {
		os.Remove(filepath.Join(root, p))
	}
	return nil
}

// Fail early if Windows cannot start an installed program.
func checkPrograms(bin string) error {
	for _, name := range []string{"yt-dlp", "deno", "ffmpeg", "ffprobe"} {
		flag := "--version"
		if name == "ffmpeg" || name == "ffprobe" {
			flag = "-version"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		cmd := exec.CommandContext(ctx, filepath.Join(bin, name+exeSuffix), flag)
		cmd.Dir = bin
		prepare(cmd)
		err := cmd.Run()
		cancel()
		if err != nil {
			return fmt.Errorf("не удалось запустить %s (%w)", name, err)
		}
	}
	return nil
}

func installer(root string) {
	fmt.Print("\n  VidPort   /   " + version + "      •      Chrome и Microsoft Edge\n")
	defer pause()
	exe, err := os.Executable()
	if err != nil {
		fmt.Println(err)
		return
	}
	bin := filepath.Join(root, "bin")
	_, err = os.Stat(manifestLocation(root))
	installed := err == nil
	fmt.Println("  Папка программы:", root)
	fmt.Print("  Видео сохраняются в «Загрузки» → VidPort.\n")
	fmt.Println("  1   Установить или восстановить VidPort")
	if installed {
		fmt.Println("  2   Обновить только yt-dlp с GitHub")
		fmt.Println("  3   Открыть инструкцию для браузера")
		fmt.Println("  4   Удалить программу, оставив скачанные видео")
	}
	fmt.Print("  0   Выйти\n")
	fmt.Println("  При установке будут загружены yt-dlp, Deno и FFmpeg с GitHub.")
	fmt.Print("  Для первой установки потребуется около 187 МБ трафика.\n")
	option := ask("  Выберите пункт и нажмите Enter [1]: ")
	guide := filepath.Join(root, "extension", "help.html")
	if installed && option == "4" {
		if ask("  Сначала удалите расширение из браузера. Для удаления программы введите 4: ") != "4" {
			return
		}
		if err := uninstall(root, exe); err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println("  VidPort удалён. Сохранённые ролики оставлены на месте.")
		return
	}
	if installed && option == "2" {
		fmt.Println("  Проверяю опубликованную версию yt-dlp…")
		c, err := latestDownloader()
		if err == nil {
			err = installPart(c, bin, filepath.Dir(exe))
		}
		if err != nil {
			fmt.Println("  Обновление не установлено.", err)
			return
		}
		fmt.Println("  Готово. Установлена последняя стабильная версия yt-dlp.")
		return
	}
	if option == "1" || option == "" {
		if err := os.MkdirAll(bin, 0755); err != nil {
			fmt.Println(err)
			return
		}
		for i, c := range pinned {
			fmt.Printf("\n  %d/3   %s\n", i+1, c.name)
			if err := installPart(c, bin, filepath.Dir(exe)); err != nil {
				fmt.Println("\n  Установка остановлена.", err)
				fmt.Println("  Повторите запуск. Уже проверенные компоненты сохранятся.")
				return
			}
		}
		fmt.Println("\n  Проверяю запуск компонентов…")
		if err := checkPrograms(bin); err != nil {
			fmt.Println("  Установка остановлена.", err)
			fmt.Println("  Проверьте, что у вас Windows 10 или 11 x64 и запуск компонентов разрешён.")
			return
		}
		if err := installApp(root, exe); err != nil {
			fmt.Println("  Не удалось установить VidPort.", err)
			return
		}
		fmt.Println("\n  Программа установлена. Осталось добавить расширение.")
	} else if option != "3" || !installed {
		return
	}
	fmt.Println("  Откройте chrome://extensions или edge://extensions")
	fmt.Println("  Включите режим разработчика → Загрузить распакованное расширение.")
	fmt.Println("  Выберите папку", filepath.Join(root, "extension"))
	if err := launch(guide); err != nil {
		fmt.Println("  Инструкция:", guide)
	}
}
