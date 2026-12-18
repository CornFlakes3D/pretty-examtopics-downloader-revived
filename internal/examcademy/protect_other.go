//go:build !windows

package examcademy

// Outside Windows there is no per-user encryption API in the standard
// library; the session file is written with 0600 permissions instead.
func protect(data []byte) ([]byte, error)   { return data, nil }
func unprotect(data []byte) ([]byte, error) { return data, nil }
