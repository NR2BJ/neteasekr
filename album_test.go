package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestAlbumMetadata(t *testing.T) {
	const sample = `{"code":200,"album":{"id":56,"name":"앨범","picUrl":"http://p2.music.126.net/abc/12.jpg","artist":{"id":8,"name":"A"},"songs":[{"id":91,"name":"곡","artists":[{"id":7,"name":"B"}],"album":{"id":56},"mp3Url":"unused","privilege":{"id":91},"duration":23500}]}}`
	body := sample
	calls := 0
	c := &http.Client{Transport: songTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.URL.String() != "https://music.163.com/api/album/56" || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
			t.Fatal("잘못된 주소 또는 헤더")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	for _, id := range []string{"", "0", "56?more=1", "../56", "056", "1234567890123456"} {
		lookupAlbum(c, albumRequest{AlbumID: id})
	}
	if calls != 0 {
		t.Fatal("잘못된 ID 요청")
	}
	a := lookupAlbum(c, albumRequest{AlbumID: "56"})
	if a == nil || a.ID != "56" || a.PicURL != "https://p2.music.126.net/abc/12.jpg" || len(a.Tracks) != 1 || a.Artists[0].ID != "8" || a.Tracks[0].Artists[0].ID != "7" || a.Tracks[0].Duration != 23500 {
		t.Fatal(a)
	}
	raw, _ := json.Marshal(a)
	if strings.Contains(string(raw), "unused") || strings.Contains(string(raw), "privilege") {
		t.Fatal("화면에 불필요한 항목 전달")
	}
	for _, bad := range []string{strings.Replace(sample, "200", "404", 1), strings.Replace(sample, "56", "57", 1), strings.Replace(sample, "56}", "57}", 1), strings.Replace(sample, "곡", " ", 1), "<html>", `{"code":200,"album":{"id":56,"name":"빈 앨범"}}`} {
		body = bad
		if lookupAlbum(c, albumRequest{AlbumID: "56"}) != nil {
			t.Fatal("잘못된 정보 사용")
		}
	}
}

func TestPublicAlbum(t *testing.T) {
	id := os.Getenv("NETEASEKR_TEST_ALBUM")
	if id == "" {
		t.Skip("실제 조회 생략")
	}
	var ids []string
	if input := os.Getenv("NETEASEKR_ALBUM_TRACKS"); input != "" {
		ids = strings.Split(input, ",")
	}
	a := lookupAlbum(publicClient, albumRequest{id, ids})
	if a == nil || a.ID != id || a.PicURL == "" || len(a.Tracks) == 0 {
		t.Fatal("앨범 정보 누락")
	}
	t.Log(a.Name, len(a.Tracks), a.Artists[0].Name)
	for _, s := range a.Tracks {
		t.Log(s.ID, s.Name, s.Artists[0].Name, s.Duration)
	}
}

func TestAlbumFromTracks(t *testing.T) {
	const song = `{"id":91,"name":"곡","duration":100,"artists":[{"id":7,"name":"B"}],"album":{"id":56,"name":"앨범","artists":[{"id":8,"name":"A"}]}}`
	body := `{"code":200,"songs":[` + song + "," + strings.Replace(song, "91", "92", 1) + "]}"
	calls := 0
	client := &http.Client{Transport: songTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host != "music.163.com" || req.URL.Path != "/api/song/detail/" || req.URL.Query().Get("ids") != "[92,91]" {
			t.Fatal("잘못된 곡 정보 조회")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	for _, bad := range [][]string{{"0"}, {"91", "91"}, {"3?"}} {
		if lookupAlbum(client, albumRequest{"56", bad}) != nil {
			t.Fatal("잘못된 ID 사용")
		}
	}
	if calls != 0 {
		t.Fatal("잘못된 요청")
	}
	input := albumRequest{"56", []string{"92", "91"}}
	a := lookupAlbum(client, input)
	if a == nil || len(a.Tracks) != 2 || a.Tracks[0].ID != "92" || a.Tracks[1].ID != "91" {
		t.Fatal("수록 순서 불일치")
	}
	body = strings.Replace(body, "56", "99", 1)
	if lookupAlbum(client, input) != nil {
		t.Fatal("다른 앨범 곡 혼입")
	}
}
