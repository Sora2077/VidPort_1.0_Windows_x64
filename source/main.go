package main

import (
	"context"
	"embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const hostName = "local.vidport.downloader"
const version = "1.0.0"

//go:embed id.txt
var publicID string

//go:embed extension
var assets embed.FS

func origin() string { return "chrome-extension://" + strings.TrimSpace(publicID) + "/" }

var validID = regexp.MustCompile(`^[a-zA-Z0-9_-]{11}$`)

type request struct {
	Op      string `json:"op"`
	ID      string `json:"id"`
	Quality string `json:"quality"`
}
type event struct {
	Type    string  `json:"type"`
	Message string  `json:"message,omitempty"`
	Phase   string  `json:"phase,omitempty"`
	Percent int     `json:"percent,omitempty"`
	Rate    float64 `json:"rate,omitempty"`
	File    string  `json:"file,omitempty"`
	Size    int64   `json:"size,omitempty"`
	Height  int     `json:"height,omitempty"`
	Folder  string  `json:"folder,omitempty"`
	Version string  `json:"version,omitempty"`
}
type app struct{ bin, folder string }

func fail(s string) event { return event{Type: "error", Message: s} }

func readRequest(r io.Reader) (request, error) {
	var n uint32
	var msg request
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return msg, err
	}
	if n == 0 || n > 4096 {
		return msg, errors.New("bad message size")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return msg, err
	}
	if err := json.Unmarshal(b, &msg); err != nil {
		return msg, err
	}
	return msg, nil
}
func send(w io.Writer, e event) error {
	msg, err := json.Marshal(e)
	if err != nil {
		return err
	}
	buf := make([]byte, len(msg)+4)
	binary.LittleEndian.PutUint32(buf, uint32(len(msg)))
	copy(buf[4:], msg)
	_, err = w.Write(buf)
	return err
}
func validQuality(q string) bool {
	switch q {
	case "best", "1080", "720", "480":
		return true
	}
	return false
}
func (a app) tool(name string) string { return filepath.Join(a.bin, name+exeSuffix) }
func (a app) ready() error {
	for _, name := range []string{"yt-dlp", "ffmpeg", "ffprobe", "deno"} {
		if st, err := os.Stat(a.tool(name)); err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			return fmt.Errorf("Не найден %s. Запустите установку VidPort ещё раз.", name)
		}
	}
	return nil
}

// One browser port owns one job. Only a fixed video ID and a preset cross the boundary.
func (a app) serve(r io.Reader, w io.Writer) {
	msg, err := readRequest(r)
	if err != nil {
		send(w, fail("Повреждён запрос расширения."))
		return
	}
	switch msg.Op {
	case "folder":
		if err := a.openFolder(); err != nil {
			send(w, fail("Не удалось открыть папку загрузок."))
		} else {
			send(w, event{Type: "opened"})
		}
		return
	case "ping":
		if err := a.ready(); err != nil {
			send(w, fail(err.Error()))
			return
		}
		send(w, event{Type: "ready", Folder: a.folder, Version: version})
		return
	case "save":
		if !validID.MatchString(msg.ID) || !validQuality(msg.Quality) {
			send(w, fail("Проверьте адрес видео и качество."))
			return
		}
	default:
		send(w, fail("Неизвестная команда."))
		return
	}
	if err := a.ready(); err != nil {
		send(w, fail(err.Error()))
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		next, err := readRequest(r)
		if err != nil || next.Op == "cancel" {
			cancel()
		}
	}()
	emit := func(e event) {
		if send(w, e) != nil {
			cancel()
		}
	}
	emit(a.save(ctx, msg, emit))
}

func main() {
	if len(os.Args) > 1 {
		if os.Args[1] != origin() {
			return
		}
		exe, err := os.Executable()
		if err != nil {
			return
		}
		path, err := downloads()
		if err != nil {
			send(os.Stdout, fail("Не удаётся найти папку «Загрузки»."))
			return
		}
		app{filepath.Join(filepath.Dir(exe), "bin"), filepath.Join(path, "VidPort")}.serve(os.Stdin, os.Stdout)
		return
	}
	setup()
}
