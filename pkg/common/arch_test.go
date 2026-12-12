package common

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetArch(t *testing.T) {
	arch := GetArch()
	assert.NotEmpty(t, arch)
	if runtime.GOARCH != "arm" {
		assert.Equal(t, runtime.GOARCH, arch)
	}
}

func TestParseARMArch(t *testing.T) {
	tests := []struct {
		machine string
		want    string
	}{{
		machine: "armv6l",
		want:    "armv6",
	}, {
		machine: " armv6l\n",
		want:    "armv6",
	}, {
		machine: "ARMv6",
		want:    "armv6",
	}, {
		machine: "armv7l",
		want:    "armv7",
	}, {
		machine: "armv8l",
		want:    "armv7",
	}, {
		machine: "armv5tel",
		want:    "armv5",
	}, {
		// a 64-bit kernel does not tell the generation of a 32-bit userland
		machine: "aarch64",
		want:    "",
	}, {
		machine: "x86_64",
		want:    "",
	}}
	for _, tt := range tests {
		t.Run(tt.machine, func(t *testing.T) {
			assert.Equal(t, tt.want, ParseARMArch(tt.machine))
		})
	}
}

func TestArmArchOfGoArm(t *testing.T) {
	tests := []struct {
		goarm  string
		want   string
		wantOK bool
	}{{
		goarm:  "5",
		want:   "armv5",
		wantOK: true,
	}, {
		goarm:  "6",
		want:   "armv6",
		wantOK: true,
	}, {
		goarm:  "7",
		want:   "armv7",
		wantOK: true,
	}, {
		goarm:  "",
		wantOK: false,
	}}
	for _, tt := range tests {
		t.Run(tt.goarm, func(t *testing.T) {
			got, ok := armArchOfGoArm(tt.goarm)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}
