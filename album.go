package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

//go:embed ui/album.js
var albumScript string

// 공개 응답에서 화면에 필요한 메타데이터만 골라낸다.
// 음원 주소와 권한, 계정별 보관 상태는 전달하지 않는다.
type albumArtist struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	PicURL string `json:"picUrl,omitempty"`
}
type albumTrack struct {
	ID              string        `json:"id"`
	Name            string        `json:"name"`
	Artists         []albumArtist `json:"artists"`
	Duration        int           `json:"duration"`
	Position        int           `json:"position"`
	Disc            string        `json:"cd"`
	Fee             int           `json:"fee"`
	Status          int           `json:"status"`
	Alias           []string      `json:"alias"`
	CommentThreadID string        `json:"commentThreadId"`
}
type albumDetails struct {
	ID              string        `json:"id"`
	Name            string        `json:"name"`
	PicURL          string        `json:"picUrl"`
	Artists         []albumArtist `json:"artists"`
	PublishTime     int64         `json:"publishTime"`
	Description     string        `json:"description"`
	Alias           []string      `json:"alias"`
	CommentThreadID string        `json:"commentThreadId"`
	CommentCount    int           `json:"commentCount"`
	SubCount        int           `json:"subscribedCount"`
	Tracks          []albumTrack  `json:"tracks"`
}
type publicArtist struct {
	ID           json.Number
	Name, PicURL string
}

func albumImage(raw string) string {
	return strings.TrimSuffix(thumbnail(raw), "?param=160y160")
}
func albumArtists(src []publicArtist) []albumArtist {
	var people []albumArtist
	for _, a := range src {
		if strings.TrimSpace(a.Name) != "" && len(a.Name) <= 1024 {
			people = append(people, albumArtist{pageID(a.ID), a.Name, albumImage(a.PicURL)})
		}
	}
	return people
}

type publicAlbum struct {
	ID                                         json.Number
	Name, PicURL, Description, CommentThreadID string
	Alias                                      []string
	Artist                                     publicArtist
	Artists                                    []publicArtist
	PublishTime                                int64
	Info                                       struct{ CommentCount, SubCount int }
}

type publicTrack struct {
	ID                                  json.Number
	Name, Disc, CommentThreadID         string
	Alias                               []string
	Album                               publicAlbum
	Duration, Position, No, Fee, Status int
	Artists                             []publicArtist
}

type albumRequest struct {
	AlbumID  string
	TrackIDs []string
}

func lookupAlbum(client *http.Client, request albumRequest) *albumDetails {
	id, ids := request.AlbumID, request.TrackIDs
	if !songID.MatchString(id) || len(ids) > 500 {
		return nil
	}
	want := map[string]bool{}
	for _, sid := range ids {
		if !songID.MatchString(sid) || want[sid] {
			return nil
		}
		want[sid] = true
	}
	var body struct {
		Code  int
		Album struct {
			publicAlbum
			Songs []publicTrack
		}
		Songs []publicTrack
	}
	var a publicAlbum
	var songs []publicTrack
	if len(ids) > 0 && len(ids) <= 32 {
		// 앱에서 확인한 수록 순서에 맞춰 곡별 응답을 다시 배열한다.
		endpoint := "https://music.163.com/api/song/detail/?ids=" + url.QueryEscape("["+strings.Join(ids, ",")+"]")
		if !getMetadata(client, endpoint, &body) || body.Code != 200 || len(body.Songs) != len(ids) {
			return nil
		}
		found := map[string]publicTrack{}
		for _, s := range body.Songs {
			found[pageID(s.ID)] = s
		}
		for _, sid := range ids {
			s, ok := found[sid]
			if !ok {
				return nil
			}
			songs = append(songs, s)
		}
		a = songs[0].Album
	} else {
		if !getMetadata(client, "https://music.163.com/api/album/"+id, &body) || body.Code != 200 {
			return nil
		}
		a, songs = body.Album.publicAlbum, body.Album.Songs
		if len(ids) > 0 && len(songs) != len(ids) {
			return nil
		}
	}
	if pageID(a.ID) != id || strings.TrimSpace(a.Name) == "" || len(a.Name) > 1024 || len(songs) == 0 || len(songs) > 500 {
		return nil
	}
	people := albumArtists(a.Artists)
	if len(people) == 0 {
		people = albumArtists([]publicArtist{a.Artist})
	}
	if len(people) == 0 {
		return nil
	}
	out := &albumDetails{ID: id, Name: a.Name, PicURL: albumImage(a.PicURL), Artists: people, PublishTime: a.PublishTime, Description: a.Description, Alias: a.Alias, CommentThreadID: a.CommentThreadID, CommentCount: a.Info.CommentCount, SubCount: a.Info.SubCount}
	seen := map[string]bool{}
	for _, s := range songs {
		sid := pageID(s.ID)
		artists := albumArtists(s.Artists)
		if sid == "" || (len(want) > 0 && !want[sid]) || seen[sid] || pageID(s.Album.ID) != id || strings.TrimSpace(s.Name) == "" || len(s.Name) > 1024 || len(artists) == 0 || s.Duration < 0 {
			return nil
		}
		seen[sid] = true
		out.Tracks = append(out.Tracks, albumTrack{ID: sid, Name: s.Name, Artists: artists, Duration: s.Duration, Position: s.Position, Disc: s.Disc, Fee: s.Fee, Status: s.Status, Alias: s.Alias, CommentThreadID: s.CommentThreadID})
	}
	return out
}
