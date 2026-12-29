package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManifests(t *testing.T) {
	b, err := assets.ReadFile("extension/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Key, Version string
		Permissions  []string
	}
	if err := json.Unmarshal(b, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Version != version {
		t.Fatal("mismatched version")
	}
	der, err := base64.StdEncoding.DecodeString(manifest.Key)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(der)
	var id string
	for _, b := range sum[:16] {
		id += string([]byte{'a' + b/16, 'a' + b%16})
	}
	if id != strings.TrimSpace(publicID) {
		t.Fatal(id, publicID)
	}
	var config struct {
		Name, Path, Type string
		Allowed          []string `json:"allowed_origins"`
	}
	root := "C:\\Users\\Алексей П\\AppData\\Local\\VidPort"
	if err := json.Unmarshal(hostManifest(root), &config); err != nil {
		t.Fatal(err)
	}
	if len(config.Allowed) != 1 || config.Allowed[0] != "chrome-extension://"+id+"/" || config.Path != filepath.Join(root, appExe) || config.Name != hostName || config.Type != "stdio" {
		t.Fatal(config)
	}
	worker, _ := assets.ReadFile("extension/worker.mjs")
	if !bytes.Contains(worker, []byte("'"+hostName+"'")) {
		t.Fatal("wrong native host")
	}
}

func TestMessages(t *testing.T) {
	for _, s := range []string{"", "x", "abc", "\x01\x00\x00\x00~", "\xff\xff\xff\xff"} {
		if _, err := readRequest(strings.NewReader(s)); err == nil {
			t.Fatal("malformed frame accepted")
		}
	}
	for _, raw := range []string{`{"op":"save","id":"../../rce","quality":"480"}`, `{"op":"save","id":"Abcde_123-0","quality":"720 &"}`, `{"op":"exec"}`} {
		var in, out bytes.Buffer
		binary.Write(&in, binary.LittleEndian, uint32(len(raw)))
		in.WriteString(raw)
		app{}.serve(&in, &out)
		var size uint32
		if binary.Read(&out, binary.LittleEndian, &size) != nil || int(size) != out.Len() {
			t.Fatal("invalid reply")
		}
		var reply event
		if json.Unmarshal(out.Bytes(), &reply) != nil || reply.Type != "error" {
			t.Fatal(reply)
		}
	}
}

func TestDownloadSpec(t *testing.T) {
	for _, q := range []string{"best", "1080", "720", "480"} {
		if !validQuality(q) {
			t.Fatal(q)
		}
		a := app{bin: "folder with spaces"}
		args := a.arguments(request{ID: "vA_z-123456", Quality: q})
		if args[len(args)-1] != "https://www.youtube.com/watch?v=vA_z-123456" || args[len(args)-2] != "--" {
			t.Fatal("incorrect link")
		}
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "--no-playlist") || !strings.Contains(joined, "--ignore-config") || strings.Contains(joined, "--cookies") {
			t.Fatal("unsafe flags")
		}
		if q != "best" && !strings.Contains(joined, "res:"+q+",") {
			t.Fatal(q)
		}
	}
}
func TestProgress(t *testing.T) {
	var events []event
	tr := tracker{emit: func(v event) { events = append(events, v) }}
	for _, line := range []string{"VP_TITLE\t\"Лес и горы\"", "VP_DL\tavc\tnone\t50\t100\tNA\t234.5", "VP_DL\tavc\tnone\t40\tNA\t100\tNA", "VP_DL\tnone\taac\t50\t100\tNA\tNA", "VP_VERIFY\tmp4"} {
		tr.line(line)
	}
	if tr.title != "Лес и горы" || len(events) != 4 || events[0].Percent != 45 || events[1].Percent != 45 || events[2].Percent != 94 || events[3].Percent != 99 {
		t.Fatal(events, tr.title)
	}
}
func TestNaming(t *testing.T) {
	for _, s := range []string{"../..", "...", "Ночь： дождь? / * <:!", "AUX.a", "COM1.b", "hello\nworld", "\u202e"} {
		name := safeTitle(s)
		if name == "" || strings.ContainsAny(name, `<>:"/\|?*`) || !filepath.IsLocal(name) || strings.HasPrefix(name, ".") {
			t.Fatal(name)
		}
	}
	folder := t.TempDir()
	src := filepath.Join(folder, "input")
	if err := os.WriteFile(src, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < 4; i++ {
		got, err := publish(context.Background(), src, folder, "Дубна")
		want := "Дубна.mp4"
		if i > 1 {
			want = fmt.Sprintf("Дубна (%d).mp4", i)
		}
		if got != want || err != nil {
			t.Fatal(got, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := publish(ctx, src, folder, "should-not-exist"); err == nil {
		t.Fatal("cancel ignored")
	}
}
func TestOfflineComponents(t *testing.T) {
	offline := os.Getenv("VIDPORT_TEST_PACKAGES")
	if offline == "" {
		t.Skip("set VIDPORT_TEST_PACKAGES to a local folder containing the three original packages")
	}
	folder := t.TempDir()
	for _, part := range pinned {
		if !matches(filepath.Join(offline, filepath.Base(part.url)), part.sha) {
			t.Fatal("missing or invalid offline package", part.name)
		}
		if err := installPart(part, folder, offline); err != nil {
			t.Fatal(err)
		}
		for exe, digest := range part.targets {
			if !matches(filepath.Join(folder, exe), digest) {
				t.Fatal("bad binary", exe)
			}
		}
	}
}

// Opt in explicitly because this test contacts GitHub and downloads the release packages.
func TestDownloadPackages(t *testing.T) {
	if os.Getenv("VIDPORT_TEST_NETWORK") != "1" {
		t.Skip("set VIDPORT_TEST_NETWORK=1 to test installer downloads")
	}
	off := t.TempDir()
	if _, err := latestDownloader(); err != nil {
		t.Error(err)
	}
	for i := range pinned {
		part := pinned[i]
		t.Run(part.name, func(t *testing.T) {
			t.Parallel()
			if err := installPart(part, t.TempDir(), off); err != nil {
				t.Fatal(err)
			}
		})
	}
}
