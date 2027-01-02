package main

/*
#cgo LDFLAGS: -framework CoreFoundation -framework AppKit
#include <stdlib.h>
#include <stdbool.h>
void serve(void);
bool takeReopen(void);
bool musicRunning(void);
char *musicExecutable(void);
bool alert(const char *,bool);
*/
import "C"
import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"unsafe"
)

const alreadyRunning = "넷이즈 뮤직이 이미 실행 중입니다. ⌘Q로 완전히 종료한 뒤 ‘다시 시도’를 선택하면 한국어로 열립니다."

func locate() string {
	path := C.musicExecutable()
	defer C.free(unsafe.Pointer(path))
	return C.GoString(path)
}
func clientRunning() bool   { return bool(C.musicRunning()) }
func reopenRequested() bool { return bool(C.takeReopen()) }

func dialog(s string, retry bool) bool {
	m := C.CString(s)
	defer C.free(unsafe.Pointer(m))
	return bool(C.alert(m, C.bool(retry)))
}
func report(s string)        { dialog(s, false) }
func askRetry(s string) bool { return dialog(s, true) }

func startClient(args []string, _ *exitGuard) error {
	if exec.Command("/usr/bin/open", append([]string{"-b", "com.netease.163music", "--args"}, args...)...).Run() != nil {
		return errors.New("넷이즈 뮤직을 열 수 없습니다. Mac용 3.x 앱이 설치되어 있는지 확인해 주세요.")
	}
	return nil
}

// 처음 실행한 뒤에도 Finder의 앱 열기 이벤트를 처리한다.
func init() { runtime.LockOSThread() }
func main() {
	go func() { worker(); os.Exit(0) }()
	C.serve()
}
