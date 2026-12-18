package examcademy

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// CookieEnv lets users pass the login cookie without typing it into the menu.
const CookieEnv = "EXAMCADEMY_COOKIE"

// SessionFile is where the login cookie is remembered for the current user.
// On Windows the content is encrypted with DPAPI (only this Windows account
// can read it); elsewhere the file is readable by the owner only.
func SessionFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return "", errors.New("no user config directory available")
	}
	return filepath.Join(dir, "pretty-exam-downloader", "examcademy-session.dat"), nil
}

// SaveCookie stores the cookie for later runs.
func SaveCookie(cookie string) (string, error) {
	path, err := SessionFile()
	if err != nil {
		return "", err
	}
	data, err := protect([]byte(NormalizeCookie(cookie)))
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, data, 0o600)
}

// LoadCookie returns the remembered cookie or "" when there is none.
func LoadCookie() (string, error) {
	path, err := SessionFile()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	plain, err := unprotect(data)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(plain)), nil
}

// ForgetCookie deletes the remembered cookie.
func ForgetCookie() error {
	path, err := SessionFile()
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
