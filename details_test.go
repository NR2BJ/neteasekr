package main

import (
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
)

type songTransport func(*http.Request) (*http.Response, error)

func (f songTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSongLookup(t *testing.T) {
	count := 0
	body := `{"code":200,"songs":[{"id":243,"name":"다른 곡"},{"id":123,"name":"원제","artists":[{"id":52,"name":"A"},{"id":0,"name":"B"}],"duration":250498,"album":{"id":123456,"name":"앨범","picUrl":"http://p2.music.126.net/a_b-c==/1234.jpg?old=1"}},{"id":55,"name":""}]}`
	c := &http.Client{Transport: songTransport(func(req *http.Request) (*http.Response, error) {
		count++
		if req.Method != "GET" || req.URL.Scheme != "https" || req.URL.Host != "music.163.com" || req.URL.Path != "/api/song/detail/" || req.URL.Query().Get("ids") != "[123,55]" || len(req.URL.Query()) != 1 || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
			t.Error("허용되지 않은 요청")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	for _, invalid := range [][]string{nil, {"123", "456&more=1"}, {"0"}, {"0123"}, {"1234567890123456"}, make([]string, 33)} {
		lookupSongs(c, invalid)
	}
	if count != 0 {
		t.Fatal("잘못된 ID 전송")
	}
	ids := []string{"123", "55", "123"}
	result := lookupSongs(c, ids)
	if count != 1 || len(result) != 1 || !reflect.DeepEqual(result["123"], songDetails{Name: "원제", Artists: "A / B", Album: "앨범", Duration: 250498, Cover: "https://p2.music.126.net/a_b-c==/1234.jpg?param=160y160", AlbumID: "123456", People: []artistRef{{"52", "A"}, {"", "B"}}}) {
		t.Fatal(result)
	}
	for _, body = range []string{`{"code":404,"songs":[{"id":123,"name":"오류"}]}`, `<html>오류</html>`} {
		if len(lookupSongs(c, ids)) != 0 {
			t.Fatal("오류 응답 사용")
		}
	}
}

func TestThumbnail(t *testing.T) {
	for _, raw := range []string{"", "data:image/png;base64,AA", "https://other.example/abc/123.jpg", "https://p1.music.126.net.example/abc/123.jpg", "https://p1.music.126.net/abc/123.mp3", "https://p1.music.126.net/../123.jpg", "https://p1.music.126.net@other.example/abc/123.jpg"} {
		if thumbnail(raw) != "" {
			t.Errorf("잘못된 표지 주소 허용 %s", raw)
		}
	}
}

// 명시적으로 지정한 곡 ID만 실제 넷이즈에서 확인한다. 평소에는 모의 응답만 쓴다.
func TestPublicSongDetails(t *testing.T) {
	input := os.Getenv("NETEASEKR_TEST_IDS")
	if input == "" {
		t.Skip("실제 조회 생략")
	}
	ids := strings.Split(input, ",")
	songs := lookupSongs(publicClient, ids)
	for i, id := range ids {
		s := songs[id]
		if s.Name == "" || s.Artists == "" || s.Album == "" || s.Duration <= 0 {
			t.Errorf("%d번째 정보 누락", i+1)
		}
		if s.AlbumID == "" || len(s.People) == 0 {
			t.Errorf("%d번째 페이지 ID 누락", i+1)
		}
		for _, person := range s.People {
			if person.ID == "" {
				t.Logf("%d번째 곡에 ID 없는 참여자 존재", i+1)
			}
		}
		if s.Cover == "" {
			t.Errorf("%d번째 표지 주소 누락", i+1)
			continue
		}
		resp, err := publicClient.Get(s.Cover)
		if err != nil {
			t.Errorf("%d번째 표지 요청 실패 %v", i+1, err)
			continue
		}
		pic, format, err := image.Decode(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if err != nil || resp.StatusCode != 200 {
			t.Errorf("%d번째 표지 해석 실패 %d %v", i+1, resp.StatusCode, err)
			continue
		}
		t.Log(i+1, format, pic.Bounds().Size())
	}
	t.Logf("요청 %d곡, 수신 %d곡", len(ids), len(songs))
}

func TestDownloadMetadata(t *testing.T) {
	body := `{"code":200,"songs":[{"id":101,"name":"제목","artists":[{"id":12,"name":"참여자"}],"duration":123000,"no":3,"position":0,"disc":"01","album":{"id":22,"name":"앨범","artists":[{"id":31,"name":"그룹"}],"picUrl":"https://p2.music.126.net/abc/1234.jpg"}}]}`
	c := &http.Client{Transport: songTransport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	s := lookupSongs(c, []string{"101"})["101"]
	if s.Position != 3 || s.Disc != "01" || s.AlbumID != "22" || len(s.AlbumArtists) != 1 || s.AlbumArtists[0].Name != "그룹" || s.People[0].ID != "12" {
		t.Fatal(s)
	}
}
