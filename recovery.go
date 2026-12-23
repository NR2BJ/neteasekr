package main

import (
	"errors"
	"os"
	"time"
)

const reconnectWindow = 20 * time.Second

// 업데이트로 원본 앱이 교체된 경우만 안내한다. 평소 종료에는 개입하지 않는다.
func replaced(old, current os.FileInfo) bool {
	return old != nil && current != nil && (!os.SameFile(old, current) || old.Size() != current.Size() || !old.ModTime().Equal(current.ModTime()))
}

type recovery struct {
	started   time.Time
	ready     bool
	lostSince time.Time
}

type outcome int

const (
	wait outcome = iota
	stop
	retry
	ask
	incompatible
)

type observation struct {
	connected  bool // 메인 화면에 번역 적용 완료
	reached    bool // 앱의 로컬 연결 응답
	recognized bool // 지원하는 메인 화면 발견
	changed    bool // 원본 실행 파일 교체
	reopened   bool // 사용자가 대기 중 실행기를 다시 열었음
}

// 시작 지연, 창 재생성, 앱 교체를 구분한다. 원본 앱 종료나 재실행을 강제하지 않는다.
func (r *recovery) step(now time.Time, status observation) outcome {
	if status.connected {
		r.ready = true
		r.lostSince = time.Time{}
		return wait
	}
	if !r.ready {
		if now.Sub(r.started) < 30*time.Second {
			return wait
		}
		return incompatible
	}
	if status.reopened && !status.reached {
		return retry
	}
	if r.lostSince.IsZero() {
		r.lostSince = now
	}
	if now.Sub(r.lostSince) < reconnectWindow {
		return wait
	}
	// 종료 직전 빈 페이지 목록을 한 번 돌려줄 수 있어 마지막 응답으로 판단한다.
	if status.reached {
		return incompatible
	}
	if status.changed {
		return ask
	}
	return stop
}

func (s observation) problem() error {
	if s.recognized {
		return errors.New("넷이즈 뮤직 창에 연결했지만 번역을 적용할 수 없습니다. 새 버전의 화면 동작과 한국어 실행기의 호환성을 확인해 주세요.")
	}
	if s.reached {
		return errors.New("넷이즈 뮤직에 연결했지만 지원하는 메인 화면을 찾지 못했습니다. 업데이트로 내부 화면 경로가 바뀌었을 수 있습니다.")
	}
	return errors.New("로컬 연결을 열 수 없습니다. 넷이즈 뮤직을 완전히 종료한 뒤 한국어 실행기를 다시 열어 주세요. 새 버전에서 로컬 디버깅을 지원하지 않을 수도 있습니다.")
}

func run() error {
	for {
		if clientRunning() {
			if !askRetry(alreadyRunning) {
				return nil
			}
			continue
		}
		original, _ := os.Stat(locate())
		action, err := session(original)
		if err != nil {
			return err
		}
		if action == ask {
			if !askRetry("넷이즈 뮤직의 앱 파일이 교체되고 한국어 연결이 끊겼습니다. 업데이트 완료 후 넷이즈 뮤직이 열려 있으면 완전히 종료하고 ‘다시 시도’를 선택하세요. 나중에 한국어 실행기를 열어도 됩니다.") {
				return nil
			}
		} else if action != retry {
			return nil
		}
	}
}
