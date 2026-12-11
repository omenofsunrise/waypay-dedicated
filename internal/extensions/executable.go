package extensions

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"fmt"
)

func checkExecutable(data []byte, platform Platform) error {
	reader := bytes.NewReader(data)
	switch platform.OS {
	case "linux":
		binary, err := elf.NewFile(reader)
		if err == nil && (binary.Type == elf.ET_EXEC || binary.Type == elf.ET_DYN) && binary.Entry != 0 &&
			((platform.Arch == "amd64" && binary.Machine == elf.EM_X86_64) ||
				(platform.Arch == "arm64" && binary.Machine == elf.EM_AARCH64)) {
			return nil
		}
	case "darwin":
		binary, err := macho.NewFile(reader)
		if err == nil && binary.Type == macho.TypeExec &&
			((platform.Arch == "amd64" && binary.Cpu == macho.CpuAmd64) ||
				(platform.Arch == "arm64" && binary.Cpu == macho.CpuArm64)) {
			return nil
		}
	case "windows":
		binary, err := pe.NewFile(reader)
		if err == nil && binary.Characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE != 0 &&
			binary.Characteristics&pe.IMAGE_FILE_DLL == 0 &&
			((platform.Arch == "amd64" && binary.Machine == pe.IMAGE_FILE_MACHINE_AMD64) ||
				(platform.Arch == "arm64" && binary.Machine == pe.IMAGE_FILE_MACHINE_ARM64)) {
			return nil
		}
	}
	return fmt.Errorf("module is not an executable for %s", platform)
}
