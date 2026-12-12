package common

import (
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
)

var (
	hostArch     string
	hostArchOnce sync.Once
)

// GetArch returns the architecture of the current host machine.
//
// runtime.GOARCH is "arm" for every 32-bit ARM CPU, which is not enough to
// choose the right release asset. An ARMv7 build gets "Illegal instruction"
// on an ARMv6 CPU such as the Raspberry Pi 1B, so the ARM generation has to
// be reported. ARMv6 and ARMv7 assets are named like the GOARM variants of
// the Go toolchain (armv6, armv7), which is the naming of most of the Go
// projects' releases.
func GetArch() string {
	hostArchOnce.Do(func() {
		hostArch = detectArch()
	})
	return hostArch
}

func detectArch() string {
	if runtime.GOARCH != "arm" {
		return runtime.GOARCH
	}

	// the kernel reports the ARM generation of the machine, which is the
	// only reliable source on Linux, /proc/cpuinfo says "CPU architecture: 7"
	// even on an ARMv6 Raspberry Pi 1B
	if runtime.GOOS == "linux" {
		if arch := archFromUname(); arch != "" {
			return arch
		}
	}

	// fall back to the target the binary was built for: a GOARM=6 binary
	// runs on all of the 32-bit ARM CPUs, a GOARM=7 binary cannot even start
	// on an ARMv6 one
	if arch := archFromGoArm(); arch != "" {
		return arch
	}
	return runtime.GOARCH
}

func archFromUname() string {
	// #nosec G204 -- the arguments are constant and no shell is involved
	output, err := exec.Command("uname", "-m").Output()
	if err != nil {
		return ""
	}
	return ParseARMArch(string(output))
}

func archFromGoArm() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, setting := range info.Settings {
		if setting.Key != "GOARM" {
			continue
		}
		if arch, ok := armArchOfGoArm(setting.Value); ok {
			return arch
		}
	}
	return ""
}

func armArchOfGoArm(goarm string) (arch string, ok bool) {
	switch strings.TrimSpace(goarm) {
	case "5":
		return "armv5", true
	case "6":
		return "armv6", true
	case "7":
		return "armv7", true
	}
	return "", false
}

// ParseARMArch converts the machine name reported by "uname -m" into the arch
// name of a Go binary. It returns an empty string if the machine name does not
// tell the ARM generation of the CPU.
func ParseARMArch(machine string) string {
	switch strings.ToLower(strings.TrimSpace(machine)) {
	case "armv5l", "armv5tel", "armv5":
		return "armv5"
	case "armv6l", "armv6":
		return "armv6"
	// there is no 32-bit armv8 build of Go, a 32-bit binary targets ARMv7 on
	// an ARMv8 CPU
	case "armv7l", "armv7", "armv8l", "armv8":
		return "armv7"
	}
	return ""
}
