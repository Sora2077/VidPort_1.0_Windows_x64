package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

func (a app) arguments(m request) []string {
	order := "res"
	if m.Quality != "best" {
		order += ":" + m.Quality
	}
	return []string{
		"--ignore-config", "--no-plugin-dirs", "--no-remote-components", "--no-playlist",
		"--no-simulate", "--no-overwrites", "--no-mtime", "--encoding", "utf-8", "--color", "never",
		"--no-js-runtimes", "--js-runtimes", "deno:" + a.tool("deno"), "--ffmpeg-location", a.bin,
		"--socket-timeout", "25", "--retries", "4", "--fragment-retries", "4", "--abort-on-unavailable-fragments",
		"--match-filters", "!is_live", "-f", "bv+ba/b", "-S", order + ",vcodec:h264,acodec:m4a,ext:mp4:m4a",
		"--merge-output-format", "mp4", "--remux-video", "mp4", "-o", "movie.%(ext)s",
		"--newline", "--progress", "--progress-delta", "0.35",
		"--print", "before_dl:VP_TITLE\t%(title)j",
		"--progress-template", "download:VP_DL\t%(info.vcodec)s\t%(info.acodec)s\t%(progress.downloaded_bytes)s\t%(progress.total_bytes)s\t%(progress.total_bytes_estimate)s\t%(progress.speed)s",
		"--print", "after_move:VP_VERIFY\t%(ext)s",
		"--", "https://www.youtube.com/watch?v=" + m.ID,
	}
}

func number(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return v
}

type tracker struct {
	title, problem string
	pct            int
	emit           func(event)
}

func (p *tracker) line(line string) {
	line = strings.TrimSpace(line)
	if t, ok := strings.CutPrefix(line, "VP_TITLE\t"); ok {
		json.Unmarshal([]byte(t), &p.title)
		return
	}
	if strings.HasPrefix(line, "ERROR:") {
		p.problem = line
		return
	}
	if strings.HasPrefix(line, "VP_VERIFY\t") {
		p.emit(event{Type: "progress", Phase: "verify", Percent: 99})
		return
	}
	v := strings.Split(line, "\t")
	if len(v) != 7 || v[0] != "VP_DL" {
		return
	}
	stage, lo, hi := "both", 0, 98
	if v[1] == "none" {
		stage, lo = "audio", 90
	} else if v[2] == "none" {
		stage, hi = "video", 90
	}
	total := number(v[4])
	if total == 0 {
		total = number(v[5])
	}
	frac := 0.0
	if total > 0 {
		frac = math.Min(number(v[3])/total, 1)
	}
	p.pct = max(p.pct, lo+int(frac*float64(hi-lo)))
	if p.pct >= 98 {
		stage = "merge"
	}
	p.emit(event{Type: "progress", Phase: stage, Percent: p.pct, Rate: number(v[6])})
}

func explain(s string) string {
	s = strings.ToLower(s)
	switch {
	case strings.Contains(s, "drm"):
		return "Видео защищено DRM. Сохранить его нельзя."
	case strings.Contains(s, "sign in"), strings.Contains(s, "sign-in"), strings.Contains(s, "login"), strings.Contains(s, "private video"), strings.Contains(s, "members-only"), strings.Contains(s, "age-restricted"):
		return "YouTube требует вход или подтверждение. VidPort работает только с общедоступными роликами."
	case strings.Contains(s, "unavailable"), strings.Contains(s, "not available in your country"), strings.Contains(s, "removed"):
		return "YouTube не отдаёт этот ролик. Проверьте его доступность без входа в аккаунт."
	case strings.Contains(s, "403"), strings.Contains(s, "429"):
		return "YouTube отклонил запрос. Попробуйте позже или обновите yt-dlp через установщик."
	case strings.Contains(s, "timed out"), strings.Contains(s, "network"), strings.Contains(s, "unable to download"), strings.Contains(s, "connection"), strings.Contains(s, "resolve"):
		return "Нет соединения с YouTube. Проверьте доступ к сайту на компьютере и повторите попытку."
	case strings.Contains(s, "space left"), strings.Contains(s, "disk full"):
		return "Недостаточно места в папке загрузок."
	case strings.Contains(s, "permission"), strings.Contains(s, "access is denied"):
		return "Нет доступа к папке загрузок."
	case strings.Contains(s, "ffmpeg"), strings.Contains(s, "postprocessing"):
		return "Не удалось собрать MP4. Проверьте место на диске и переустановите компоненты."
	case strings.Contains(s, "requested format"):
		return "Нет подходящего видео со звуком. Попробуйте «Макс.» или обновите yt-dlp."
	default:
		return "Не удалось скачать видео. Проверьте доступ к YouTube и обновите yt-dlp через установщик."
	}
}

func (a app) save(ctx context.Context, m request, emit func(event)) event {
	if err := os.MkdirAll(a.folder, 0755); err != nil {
		return fail("Нет доступа к папке «Загрузки».")
	}
	work, err := os.MkdirTemp(a.folder, ".vidport-")
	if err != nil {
		return fail("Не удалось создать временную папку для загрузки.")
	}
	defer os.RemoveAll(work)
	emit(event{Type: "progress", Phase: "prepare"})
	cmd := exec.CommandContext(ctx, a.tool("yt-dlp"), a.arguments(m)...)
	cmd.Dir = work
	cmd.WaitDelay = 5 * time.Second
	prepare(cmd)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return fail("Не удалось подключиться к yt-dlp.")
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		if ctx.Err() != nil {
			return event{Type: "cancelled"}
		}
		return fail("Не удалось запустить yt-dlp. Повторите установку VidPort.")
	}
	p := tracker{emit: emit}
	scan := bufio.NewScanner(pipe)
	scan.Buffer(make([]byte, 8192), 1<<20)
	for scan.Scan() {
		p.line(scan.Text())
	}
	if scan.Err() != nil {
		pipe.Close()
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return event{Type: "cancelled"}
	}
	if err != nil || scan.Err() != nil {
		return fail(explain(p.problem))
	}
	src := filepath.Join(work, "movie.mp4")
	st, err := os.Lstat(src)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		if p.title == "" {
			return fail("Нет готового видео. Прямые эфиры можно скачать после публикации записи.")
		}
		return fail("Не удалось собрать MP4 со звуком.")
	}
	height, err := a.inspect(ctx, src)
	if ctx.Err() != nil {
		return event{Type: "cancelled"}
	}
	if err != nil {
		return fail("Не удалось проверить видео и звук. Готовый файл не сохранён.")
	}
	base := safeTitle(p.title) + " [" + m.ID + "]"
	name, err := publish(ctx, src, a.folder, base)
	if ctx.Err() != nil && err != nil {
		return event{Type: "cancelled"}
	}
	if err != nil {
		return fail("Не удалось записать файл. Проверьте место и доступ к папке «Загрузки».")
	}
	return event{Type: "done", File: name, Size: st.Size(), Height: height}
}

func (a app) inspect(ctx context.Context, path string) (int, error) {
	sub, stop := context.WithTimeout(ctx, 45*time.Second)
	defer stop()
	cmd := exec.CommandContext(sub, a.tool("ffprobe"), "-v", "error", "-show_entries", "stream=codec_type,width,height", "-of", "json", path)
	cmd.Dir = filepath.Dir(path)
	prepare(cmd)
	b, err := cmd.Output()
	if err != nil {
		return 0, err
	}
	var obj struct {
		Streams []struct {
			Kind          string `json:"codec_type"`
			Width, Height int
		} `json:"streams"`
	}
	if err := json.NewDecoder(bytes.NewReader(b)).Decode(&obj); err != nil {
		return 0, err
	}
	res, sound := 0, false
	for _, s := range obj.Streams {
		if s.Kind == "audio" {
			sound = true
		}
		if s.Kind == "video" {
			res = max(res, min(s.Width, s.Height))
		}
	}
	if !sound || res <= 0 {
		return 0, errors.New("missing stream")
	}
	return res, nil
}

var reservedDevice = regexp.MustCompile(`^(COM|LPT)[0-9¹²³]$`)

func safeTitle(s string) string {
	var b strings.Builder
	units := 0
	for _, r := range s {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			continue
		}
		if strings.ContainsRune(`<>:"/\|?*`, r) {
			r = ' '
		}
		units += utf16.RuneLen(r)
		if units > 110 {
			break
		}
		b.WriteRune(r)
	}
	s = strings.Trim(strings.Join(strings.Fields(b.String()), " "), " .")
	if s == "" {
		s = "YouTube"
	}
	// Windows rejects reserved names even when they are followed by a dot.
	head, _, _ := strings.Cut(strings.ToUpper(s), ".")
	if head == "CON" || head == "AUX" || head == "PRN" || head == "NUL" || reservedDevice.MatchString(head) {
		s = "_" + s
	}
	return s
}

// Hard-link into the final directory without replacing an earlier download.
// A filesystem without links (for example exFAT) gets an exclusive copy.
func publish(ctx context.Context, src, folder, base string) (string, error) {
	for i := 1; i <= 999; i++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		name := base
		if i > 1 {
			name += fmt.Sprintf(" (%d)", i)
		}
		name += ".mp4"
		dest := filepath.Join(folder, name)
		if err := os.Link(src, dest); err == nil {
			return name, nil
		} else if os.IsExist(err) {
			continue
		}
		f, err := os.Open(src)
		if err != nil {
			return "", err
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
		if err != nil {
			f.Close()
			if os.IsExist(err) {
				continue
			}
			return "", err
		}
		_, err = io.Copy(out, f)
		f.Close()
		cerr := out.Close()
		if err == nil {
			err = cerr
		}
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			os.Remove(dest)
			return "", err
		}
		return name, nil
	}
	return "", errors.New("too many copies")
}
