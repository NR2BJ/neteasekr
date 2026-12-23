package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstalledMacClient(t *testing.T) {
	p := locate()
	if p == "" {
		t.Skip("넷이즈 뮤직 미설치 또는 경로 조회 불가")
	}
	if filepath.Base(p) != "NeteaseMusic" {
		t.Fatalf("원본 실행 파일 경로 불일치 %q", p)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	t.Logf("원본 앱 위치 확인 완료. 실행 여부 %t", clientRunning())
}
