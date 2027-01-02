package srs

import "os"

// osMkdirAll wraps os.MkdirAll for the output directory.
func osMkdirAll(dir string) error {
	return os.MkdirAll(dir, 0o755)
}
