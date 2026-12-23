package main

import (
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

//go:embed ui/details.js
var detailsScript string

type artistRef struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

func pageID(id json.Number) string {
	if songID.MatchString(id.String()) {
		return id.String()
	}
	return ""
}

type songDetails struct {
	AlbumID      string      `json:"albumId,omitempty"`
	People       []artistRef `json:"people,omitempty"`
	Name         string      `json:"name"`
	Artists      string      `json:"artists"`
	Album        string      `json:"album"`
	Duration     int         `json:"duration"`
	Cover        string      `json:"cover,omitempty"`
	Position     int         `json:"position,omitempty"`
	Disc         string      `json:"disc,omitempty"`
	PublishTime  int64       `json:"publishTime,omitempty"`
	AlbumArtists []artistRef `json:"albumArtists,omitempty"`
}

var songID = regexp.MustCompile(`^[1-9][0-9]{0,14}$`)
var coverPath = regexp.MustCompile(`^https?://(p[0-9]{1,3}\.music\.126\.net/[A-Za-z0-9_-]{1,128}={0,2}/[0-9]{1,24}\.(?:jpg|jpeg|png))(?:\?[^#]*)?$`)

// 넷이즈 표지 경로만 허용하고 원래의 크기 지정 등은 전달하지 않는다.
func thumbnail(raw string) string {
	m := coverPath.FindStringSubmatch(raw)
	if m == nil {
		return ""
	}
	return "https://" + m[1] + "?param=160y160"
}

var publicClient = &http.Client{
	Timeout:       8 * time.Second,
	Transport:     &http.Transport{IdleConnTimeout: 30 * time.Second},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func getMetadata(client *http.Client, endpoint string, dst any) bool {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Referer", "https://music.163.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false
	}
	return json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(dst) == nil
}

// 쿠키와 로그인 정보를 사용하지 않는다. 화면에서 받은 주소나 문자열을 그대로 전송하지 않는다.
func lookupSongs(client *http.Client, ids []string) map[string]songDetails {
	out := make(map[string]songDetails)
	if len(ids) == 0 || len(ids) > 32 {
		return out
	}
	want := make(map[string]bool)
	var unique []string
	for _, id := range ids {
		if !songID.MatchString(id) {
			return out
		}
		if !want[id] {
			want[id] = true
			unique = append(unique, id)
		}
	}
	endpoint := "https://music.163.com/api/song/detail/?ids=" + url.QueryEscape("["+strings.Join(unique, ",")+"]")
	var body struct {
		Code  int
		Songs []publicTrack
	}
	if !getMetadata(client, endpoint, &body) || body.Code != 200 {
		return out
	}
	for _, s := range body.Songs {
		id := s.ID.String()
		if !want[id] || strings.TrimSpace(s.Name) == "" || len(s.Name) > 1024 {
			continue
		}
		var artists []string
		var people []artistRef
		for _, a := range s.Artists {
			if strings.TrimSpace(a.Name) != "" {
				artists = append(artists, a.Name)
				people = append(people, artistRef{pageID(a.ID), a.Name})
			}
		}
		artist := strings.Join(artists, " / ")
		if len(artist) > 4096 || len(s.Album.Name) > 1024 {
			continue
		}
		var albumArtists []artistRef
		for _, a := range s.Album.Artists {
			if a.Name != "" && len(a.Name) <= 1024 && len(albumArtists) < 64 {
				albumArtists = append(albumArtists, artistRef{pageID(a.ID), a.Name})
			}
		}
		position := s.No
		if position <= 0 {
			position = s.Position
		}
		out[id] = songDetails{
			Name: s.Name, Artists: artist, Album: s.Album.Name, Duration: s.Duration,
			Cover: thumbnail(s.Album.PicURL), AlbumID: pageID(s.Album.ID), People: people,
			Position: position, Disc: s.Disc, AlbumArtists: albumArtists, PublishTime: s.Album.PublishTime,
		}
	}
	return out
}

// 한 번에 한 요청만 처리한다. 화면이 새 항목을 발견할 때까지 Promise가 대기한다.
func serveDetails(c *websocket.Conn, client *http.Client) {
	const bridge = "location.protocol==='orpheus:' && location.host==='orpheus' && window[Symbol.for('neteasekr.details')]"
	jobs := make(chan completedTrack, 64)
	go finishDownloads(jobs, client)
	defer close(jobs)
	var result any
	for seq := 3; ; seq++ {
		data, _ := json.Marshal(result)
		expr := "(" + bridge + ")?.next(" + string(data) + ")"
		c.SetWriteDeadline(time.Now().Add(4 * time.Second))
		if c.WriteJSON(map[string]any{"id": seq, "method": "Runtime.evaluate", "params": map[string]any{
			"expression": expr, "returnByValue": true, "awaitPromise": true,
		}}) != nil {
			return
		}
		var ids []string
		var album albumRequest
		var file struct{ Completed *completedTrack }
		for {
			var reply struct {
				ID     int
				Result struct {
					Result struct{ Value json.RawMessage }
				}
			}
			if c.ReadJSON(&reply) != nil {
				return
			}
			if reply.ID != seq {
				continue
			}
			if json.Unmarshal(reply.Result.Result.Value, &ids) != nil {
				ids = nil
				if json.Unmarshal(reply.Result.Result.Value, &file) != nil {
					file.Completed = nil
				}
				if json.Unmarshal(reply.Result.Result.Value, &album) != nil {
					album = albumRequest{}
				}
			}
			break
		}
		result = nil
		if file.Completed != nil {
			jobs <- *file.Completed
			continue
		}
		if album.AlbumID != "" {
			result = lookupAlbum(client, album)
		} else if len(ids) == 0 {
			// 탐색 또는 새로고침 중에는 기존 실행 환경이 사라진다.
			time.Sleep(time.Second)
			continue
		} else {
			result = lookupSongs(client, ids)
		}
		time.Sleep(250 * time.Millisecond)
	}
}
