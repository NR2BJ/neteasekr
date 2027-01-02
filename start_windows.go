package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func dialog(s string, flags uintptr) uintptr {
	text, _ := syscall.UTF16PtrFromString(s)
	title, _ := syscall.UTF16PtrFromString("NetEaseMusic KO")
	result, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), flags)
	return result
}
func report(s string)        { dialog(s, 0x30) }
func askRetry(s string) bool { return dialog(s, 0x35) == 4 }
func reopenRequested() bool  { return false }

const alreadyRunning = "넷이즈 뮤직이 실행 중입니다. 시스템 트레이의 넷이즈 뮤직 메뉴에서 완전히 종료한 뒤 다시 시도하세요."

func clientRunning() bool {
	path := locate()
	if path == "" {
		return false
	}
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(snapshot)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	query := syscall.NewLazyDLL("kernel32.dll").NewProc("QueryFullProcessImageNameW")
	for err = syscall.Process32First(snapshot, &e); err == nil; err = syscall.Process32Next(snapshot, &e) {
		if !strings.EqualFold(syscall.UTF16ToString(e.ExeFile[:]), "cloudmusic.exe") {
			continue
		}
		h, err := syscall.OpenProcess(0x1000, false, e.ProcessID)
		if err != nil {
			continue
		}
		buf := make([]uint16, 32768)
		size := uint32(len(buf))
		ok, _, _ := query.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
		syscall.CloseHandle(h)
		if ok != 0 && strings.EqualFold(syscall.UTF16ToString(buf[:size]), path) {
			return true
		}
	}
	return false
}

func registeredPath(root syscall.Handle, key, name string, view uint32) string {
	k, _ := syscall.UTF16PtrFromString(key)
	n, _ := syscall.UTF16PtrFromString(name)
	var h syscall.Handle
	if syscall.RegOpenKeyEx(root, k, 0, syscall.KEY_QUERY_VALUE|view, &h) != nil {
		return ""
	}
	defer syscall.RegCloseKey(h)
	data := make([]uint16, 32768)
	size := uint32(len(data) * 2)
	var kind uint32
	if syscall.RegQueryValueEx(h, n, nil, &kind, (*byte)(unsafe.Pointer(&data[0])), &size) != nil || kind != syscall.REG_SZ {
		return ""
	}
	return strings.Trim(syscall.UTF16ToString(data), "\"")
}
func locate() string {
	if len(os.Args) > 1 {
		return validPath(os.Args[1])
	}
	for _, root := range []syscall.Handle{syscall.HKEY_CURRENT_USER, syscall.HKEY_LOCAL_MACHINE} {
		for _, view := range []uint32{syscall.KEY_WOW64_32KEY, syscall.KEY_WOW64_64KEY} {
			file := registeredPath(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\cloudmusic.exe`, "", view)
			if path := validPath(file); path != "" {
				return path
			}
			dir := registeredPath(root, `SOFTWARE\Netease\CloudMusic`, "InstallPath", view)
			if path := validPath(filepath.Join(dir, "cloudmusic.exe")); path != "" {
				return path
			}
		}
	}
	for _, key := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if path := validPath(filepath.Join(os.Getenv(key), "NetEase", "CloudMusic", "cloudmusic.exe")); path != "" {
			return path
		}
	}
	return ""
}
func validPath(path string) string {
	if filepath.IsAbs(path) && strings.EqualFold(filepath.Base(path), "cloudmusic.exe") {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}
func startClient(args []string, guard *exitGuard) error {
	path := locate()
	if path == "" {
		return errors.New("설치한 넷이즈 뮤직의 cloudmusic.exe 파일을 한국어 실행기 위로 끌어 놓아 주세요.")
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = filepath.Dir(path)
	if err := cmd.Start(); err != nil {
		return errors.New("넷이즈 뮤직을 실행할 수 없습니다. 설치 경로를 확인해 주세요.")
	}
	if !guard.attach(cmd.Process) {
		return cmd.Process.Release()
	}
	return nil
}

func main() { worker() }
