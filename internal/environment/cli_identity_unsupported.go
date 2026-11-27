//go:build !linux && !darwin

package environment

import "os"

func cliObjectIdentity(info os.FileInfo) string { return "" }
