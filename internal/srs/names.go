package srs

// nameChars is the safe alphabet for category codes and attribute selector
// keys as they appear in file names: lowercase letters, digits, '!' and '-'.
const nameChars = "abcdefghijklmnopqrstuvwxyz0123456789!-"

// validName reports whether name consists solely of safe characters.
func validName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		ok := false
		for _, c := range nameChars {
			if r == c {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}
