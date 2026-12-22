package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func rememberedPathFile() string {
	if local := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(local) {
		return filepath.Join(local, "SimHubGameSwitcher", "simhub-path.txt")
	}
	return ""
}

func isSimHubExecutable(path string) bool {
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Base(path), "SimHubWPF.exe") {
		return false
	}
	f, err := os.Stat(path)
	return err == nil && f.Mode().IsRegular()
}

func rememberRunningSimHub(pid uint32) {
	f := rememberedPathFile()
	if f == "" {
		return
	}
	path, err := hubPath(pid)
	if err != nil || !isSimHubExecutable(path) {
		return
	}
	previous, _ := os.ReadFile(f)
	if strings.EqualFold(strings.TrimSpace(string(previous)), path) {
		return
	}
	if os.MkdirAll(filepath.Dir(f), 0700) == nil {
		// Best effort; a missing cache never blocks the regular switch command.
		_ = os.WriteFile(f, []byte(path+"\r\n"), 0600)
	}
}

func findSimHub() (string, error) {
	if own, err := os.Executable(); err == nil {
		sidecar := filepath.Join(filepath.Dir(own), "SimHubPath.txt")
		if b, err := os.ReadFile(sidecar); err == nil {
			path := strings.Trim(strings.TrimSpace(strings.TrimPrefix(string(b), "\uFEFF")), "\"")
			if !isSimHubExecutable(path) {
				return "", errors.New("SimHubPath.txt needs the full path to SimHubWPF.exe")
			}
			return path, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("can't read SimHubPath.txt: %w", err)
		}
	}
	if f := rememberedPathFile(); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			if path := strings.TrimSpace(string(b)); isSimHubExecutable(path) {
				return path, nil
			}
		}
	}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramW6432", "ProgramFiles"} {
		base := os.Getenv(env)
		if !filepath.IsAbs(base) {
			continue
		}
		if candidate := filepath.Join(base, "SimHub", "SimHubWPF.exe"); isSimHubExecutable(candidate) {
			return candidate, nil
		}
	}
	return "", errors.New("SimHub was not found. Open it once with the switcher running so it can remember the path")
}

func launchSimHub(path string) (<-chan error, error) {
	cmd := exec.Command(path)
	cmd.Dir = filepath.Dir(path)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	result := make(chan error, 1)
	go func() { result <- cmd.Wait() }()
	return result, nil
}
