package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Wrappers and media tools are installed from the publishers only. Both the
// archive and the extracted program are checked before replacing installed files.
type component struct {
	name, url, sha string
	targets        map[string]string
}

var pinned = []component{
	{"yt-dlp", "https://github.com/yt-dlp/yt-dlp/releases/download/2026.12.12/yt-dlp.exe",
		"4ecf269cf8d492df9a1e5c8b52658a2b531bb18cb7739045229707fa3d8c76b6",
		map[string]string{"yt-dlp.exe": "4ecf269cf8d492df9a1e5c8b52658a2b531bb18cb7739045229707fa3d8c76b6"}},
	{"Deno", "https://github.com/denoland/deno/releases/download/v2.9.10/deno-x86_64-pc-windows-msvc.zip",
		"a450f28de01bcad49005eb4a1963883e871c19a0a1f642292882e5d079f3482d",
		map[string]string{"deno.exe": "428008ea031e5de664a50d321e1f628bde45d6d40d333e861868b1af412340b2"}},
	{"FFmpeg", "https://github.com/GyanD/codexffmpeg/releases/download/9.1/ffmpeg-9.1-essentials_build.zip",
		"b9bbbb3acece000cbeec994f856649354e52c773807841e78908374b24d658fd",
		map[string]string{"ffmpeg.exe": "ed8f66cb877087a96f5bbb40a2944f0e764f2ad8870d5cb647360d912e62bc07", "ffprobe.exe": "df0199f606faa88e9ad192732a7c3987acfb647663534c297772e17730611a08"}},
}

var httpClient = &http.Client{Timeout: 20 * time.Minute, CheckRedirect: func(r *http.Request, prev []*http.Request) error {
	if len(prev) > 6 || r.URL.Scheme != "https" {
		return errors.New("недопустимое перенаправление")
	}
	return nil
}}

func fetch(url string) (*http.Response, error) {
	r, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", "VidPort/"+version)
	resp, err := httpClient.Do(r)
	if err != nil {
		return nil, fmt.Errorf("нет соединения с GitHub (%s). Проверьте подключение и повторите установку", r.URL.Hostname())
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub вернул код %d", resp.StatusCode)
	}
	return resp, nil
}
func latestDownloader() (component, error) {
	resp, err := fetch("https://api.github.com/repos/yt-dlp/yt-dlp/releases/latest")
	if err != nil {
		return component{}, err
	}
	defer resp.Body.Close()
	var rel struct {
		Assets []struct {
			URL    string `json:"browser_download_url"`
			Digest string
		}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return component{}, err
	}
	pat := regexp.MustCompile(`^https://github\.com/yt-dlp/yt-dlp/releases/download/[0-9.]+/yt-dlp\.exe$`)
	for _, a := range rel.Assets {
		if pat.MatchString(a.URL) && regexp.MustCompile(`^sha256:[a-f0-9]{64}$`).MatchString(a.Digest) {
			sha := strings.TrimPrefix(a.Digest, "sha256:")
			return component{"yt-dlp", a.URL, sha, map[string]string{"yt-dlp.exe": sha}}, nil
		}
	}
	return component{}, errors.New("не удалось подтвердить выпуск yt-dlp")
}
func matches(path, want string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return hex.EncodeToString(h.Sum(nil)) == want
}

type meter struct {
	total, n int64
	last     time.Time
}

func (m *meter) Write(b []byte) (int, error) {
	m.n += int64(len(b))
	if time.Since(m.last) > 400*time.Millisecond {
		if m.total > 0 {
			fmt.Printf("\r    %3d%%   %.1f МБ", m.n*100/m.total, float64(m.n)/1e6)
		} else {
			fmt.Printf("\r    %.1f МБ", float64(m.n)/1e6)
		}
		m.last = time.Now()
	}
	return len(b), nil
}
func download(c component, dest string) error {
	resp, err := fetch(c.url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	_, err = io.Copy(io.MultiWriter(f, &meter{total: resp.ContentLength}), io.LimitReader(resp.Body, 220<<20))
	closed := f.Close()
	if err != nil {
		return err
	}
	if closed != nil {
		return closed
	}
	if !matches(dest, c.sha) {
		return fmt.Errorf("контрольная сумма %s не совпала. Загрузите пакет заново", c.name)
	}
	fmt.Print("\r    Проверка SHA-256 пройдена.     \n")
	return nil
}
func copyOut(to string, r io.Reader) error {
	f, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.LimitReader(r, 320<<20))
	closed := f.Close()
	if err != nil {
		return err
	}
	return closed
}
func copyLocal(to, from string) error {
	r, err := os.Open(from)
	if err != nil {
		return err
	}
	defer r.Close()
	return copyOut(to, r)
}
func installPart(c component, bin, offline string) error {
	ready := true
	for n, sha := range c.targets {
		if !matches(filepath.Join(bin, n), sha) {
			ready = false
			break
		}
	}
	if ready {
		fmt.Println("    Уже установлен.")
		return nil
	}
	tmp, err := os.MkdirTemp(bin, "stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	name := filepath.Base(c.url)
	archive := filepath.Join(offline, name)
	if matches(archive, c.sha) {
		fmt.Println("    Проверен локальный пакет.")
	} else {
		archive = filepath.Join(tmp, "package")
		if err := download(c, archive); err != nil {
			return fmt.Errorf("%w\nАдрес для ручной загрузки: %s", err, c.url)
		}
	}
	if strings.HasSuffix(c.url, ".zip") {
		zr, err := zip.OpenReader(archive)
		if err != nil {
			return err
		}
		defer zr.Close()
		for _, item := range zr.File {
			n := filepath.Base(item.Name)
			if _, ok := c.targets[n]; !ok || !item.Mode().IsRegular() {
				continue
			}
			r, err := item.Open()
			if err != nil {
				return err
			}
			err = copyOut(filepath.Join(tmp, n), r)
			r.Close()
			if err != nil {
				return err
			}
		}
	} else if err := copyLocal(filepath.Join(tmp, name), archive); err != nil {
		return err
	}
	for n, sha := range c.targets {
		if !matches(filepath.Join(tmp, n), sha) {
			return fmt.Errorf("невозможно проверить %s", n)
		}
	}
	for n := range c.targets {
		if err := os.Rename(filepath.Join(tmp, n), filepath.Join(bin, n)); err != nil {
			return err
		}
	}
	return nil
}
