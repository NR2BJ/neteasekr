package main

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"testing"
)

func TestFilePath(t *testing.T) {
	for _, bad := range []string{"//server/file.flac", "../foo.flac", "C:/file.flac", "/foo/../file.flac", "/foo/.t.flac", "a.mp3", "a.ncm", "A.NCM", "a.ncm.tags.json", "/../test.ncm"} {
		if downloadName(bad) != "" {
			t.Fatal(bad)
		}
	}
	if downloadName("/가수 - 곡.flac") != "가수 - 곡.flac" {
		t.Fatal("파일명 오류")
	}
}

func TestPreserveTags(t *testing.T) {
	raw := le.AppendUint32(appendText(nil, "test"), 3)
	for _, s := range []string{"title=원래 곡", "ARTIST=未知歌手", "OTHER=기타"} {
		raw = appendText(raw, s)
	}
	b, changed, err := fillComments(raw, map[string]string{"TITLE": "다른 곡", "ARTIST": "가수"})
	if err != nil || !changed || !bytes.Contains(b, []byte("title=원래 곡")) || !bytes.Contains(b, []byte("ARTIST=가수")) || !bytes.Contains(b, []byte("OTHER=기타")) {
		t.Fatal("기존 태그 보존 실패")
	}
}

func TestIgnoreNCM(t *testing.T) {
	dir := t.TempDir()
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.WriteFile("곡.ncm", []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := processTrack(r, nil, completedTrack{ID: "123", Path: "곡.ncm"}); err == nil {
		t.Fatal("NCM 작업을 허용함")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatal("추가 파일 생성")
	}
	if data, err := r.ReadFile("곡.ncm"); err != nil || string(data) != "unchanged" {
		t.Fatal("원본 파일 변경")
	}
}

func TestFLACTags(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	// 모의 메타데이터 블록과 비교용 바이트만 구성한다.
	var payload bytes.Buffer
	stream := make([]byte, 34)
	be.PutUint64(stream[10:], uint64(48000)<<44|48000)
	if err := writeHeader(&payload, []flacBlock{{0, stream}}); err != nil {
		t.Fatal(err)
	}
	payload.WriteString("sample-payload")
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	art, err := frontCover(pic.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	info := songDetails{Name: "곡", Artists: "가수", Album: "앨범", Duration: 1000, Position: 2, Disc: "01", PublishTime: 1503417600000, AlbumArtists: []artistRef{{"123", "그룹"}}}
	meta := tagsFor("123", info)
	if err := r.WriteFile("곡.flac", payload.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := tagFLAC(r, "곡.flac", meta, art); err != nil {
		t.Fatal(err)
	}
	data, _ := r.ReadFile("곡.flac")
	for _, x := range []string{"TITLE=곡", "ARTIST=가수", "ALBUM=앨범", "ALBUMARTIST=그룹", "DATE=2017-08-23", "TRACKNUMBER=2", "DISCNUMBER=1", "image/png", "sample-payload"} {
		if !bytes.Contains(data, []byte(x)) {
			t.Fatal(x)
		}
	}
	if err := tagFLAC(r, "곡.flac", meta, art); err != nil {
		t.Fatal(err)
	}
	backups, err := os.ReadDir(r.Name() + "/.neteasekr-backups")
	if err != nil || len(backups) != 1 {
		t.Fatal("백업 중복")
	}
	orig, _ := r.ReadFile(".neteasekr-backups/" + backups[0].Name())
	if !bytes.Equal(orig, payload.Bytes()) {
		t.Fatal("백업 내용 불일치")
	}
	meta.Duration = 5000
	if err := tagFLAC(r, "곡.flac", meta, nil); err == nil {
		t.Fatal("재생 시간 불일치 허용")
	}
}

// 지정된 검사 폴더에 직접 준비한 사본에서만 실행한다.
func TestTagSample(t *testing.T) {
	dir := os.Getenv("NETEASEKR_TEST_TAG_SAMPLE")
	if dir == "" {
		t.Skip("사본 복구 시험 생략")
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	id := os.Getenv("NETEASEKR_TEST_IDS")
	s := lookupSongs(publicClient, []string{id})[id]
	if s.Name == "" || s.Position == 0 || s.PublishTime == 0 {
		t.Fatal("메타데이터 누락")
	}
	job := completedTrack{ID: id, Path: "sample.flac", Info: s}
	if err := processTrack(r, publicClient, job); err != nil {
		t.Fatal(err)
	}
	f, err := r.Open(job.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	blocks, err := readFLAC(f, s.Duration)
	if err != nil {
		t.Fatal(err)
	}
	var title, cover bool
	for _, b := range blocks {
		if b.kind == 4 && bytes.Contains(b.data, []byte("TITLE="+s.Name)) {
			title = true
		}
		if b.kind == 6 && len(b.data) > 4 && be.Uint32(b.data) == 3 {
			cover = true
		}
	}
	if !title || !cover {
		t.Fatal("제목 또는 앞표지 누락")
	}
}

func TestOriginalArtwork(t *testing.T) {
	const base = "https://p1.music.126.net/a_3==/123.jpg"
	var big, small bytes.Buffer
	if err := png.Encode(&big, image.NewGray(image.Rect(0, 0, 3000, 3000))); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&small, image.NewGray(image.Rect(0, 0, 800, 800))); err != nil {
		t.Fatal(err)
	}
	original := big.Bytes()
	calls := 0
	client := &http.Client{Transport: songTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != base {
			t.Fatalf("원본 URL 오류 %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(original))}, nil
	})}
	meta := tagsFor("123", songDetails{Cover: base + "?param=160y160"})
	pic := getArtwork(client, meta.Cover)
	if calls != 1 || pic == nil || pic.width != 3000 || !bytes.HasSuffix(pic.block, original) {
		t.Fatal("원본 표지 변경")
	}
	old, err := frontCover(small.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	back := bytes.Clone(old.block)
	be.PutUint32(back, 4)
	blocks, changed, err := fillFLAC([]flacBlock{{6, old.block}, {6, back}}, nil, pic)
	if err != nil || !changed || len(blocks) != 3 || !bytes.Equal(blocks[0].data, pic.block) || !bytes.Equal(blocks[1].data, back) {
		t.Fatal("앞표지 교체 또는 뒷표지 보존 실패")
	}
	for _, candidate := range []*artwork{old, pic, nil} {
		if _, changed, err := fillFLAC(blocks, nil, candidate); err != nil || changed {
			t.Fatal("원본 표지가 바뀜")
		}
	}
}

func TestArtworkFallback(t *testing.T) {
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewGray(image.Rect(0, 0, 1500, 1500))); err != nil {
		t.Fatal(err)
	}
	queries := []string{"", "param=3000y3000", "param=1500y1500"}
	client := &http.Client{Transport: songTransport(func(req *http.Request) (*http.Response, error) {
		if len(queries) == 0 || req.URL.RawQuery != queries[0] {
			t.Fatalf("잘못된 크기 순서 %s", req.URL)
		}
		queries = queries[1:]
		body := []byte("bad")
		if len(queries) == 0 {
			body = img.Bytes()
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	if pic := getArtwork(client, "https://p1.music.126.net/abc/123.jpg?param=800y800"); pic == nil || pic.width != 1500 || pic.height != 1500 {
		t.Fatal("대체 표지 오류")
	}
}
