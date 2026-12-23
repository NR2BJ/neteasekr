package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type completedTrack struct {
	ID   string      `json:"id"`
	Path string      `json:"path"`
	Info songDetails `json:"info"`
}

type fileTags struct {
	ID       string
	Duration int
	Fields   map[string]string
	Cover    string
}

func tagsFor(id string, s songDetails) fileTags {
	fields := map[string]string{"TITLE": s.Name, "ARTIST": s.Artists, "ALBUM": s.Album}
	names := []string{}
	for _, a := range s.AlbumArtists {
		if a.Name != "" {
			names = append(names, a.Name)
		}
	}
	if len(names) > 0 {
		fields["ALBUMARTIST"] = strings.Join(names, " / ")
	}
	if s.Position > 0 {
		fields["TRACKNUMBER"] = strconv.Itoa(s.Position)
	}
	if d, err := strconv.Atoi(s.Disc); err == nil && d > 0 {
		fields["DISCNUMBER"] = strconv.Itoa(d)
	}
	if s.PublishTime > 0 {
		fields["DATE"] = time.UnixMilli(s.PublishTime).In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
	}
	return fileTags{ID: id, Duration: s.Duration, Fields: fields, Cover: albumImage(s.Cover)}
}

// 원본 이미지를 다시 인코딩하지 않는다. 원본을 담을 수 없을 때만 작은 크기로 요청한다.
func getArtwork(c *http.Client, url string) *artwork {
	base := albumImage(url)
	if base == "" {
		return nil
	}
	for _, query := range []string{"", "?param=3000y3000", "?param=1500y1500"} {
		r, err := c.Get(base + query)
		if err != nil {
			return nil
		}
		if r.StatusCode != http.StatusOK {
			r.Body.Close()
			if r.StatusCode == http.StatusNotFound || r.StatusCode == http.StatusBadRequest {
				continue
			}
			return nil
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, int64(maxPictureBytes)+1))
		r.Body.Close()
		if err == nil {
			if pic, err := frontCover(data); err == nil {
				return pic
			}
		}
	}
	return nil
}

// 화면에서 절대 경로를 지정할 수 없도록 허용된 다운로드 폴더 안의 상대 경로로 한정한다.
func downloadFolder() string {
	if dir := os.Getenv("NETEASEKR_DOWNLOAD_DIR"); filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}
	if runtime.GOOS == "windows" {
		return `C:\CloudMusic`
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Music", "网易云音乐")
}

func downloadName(raw string) string {
	raw = strings.TrimPrefix(strings.ReplaceAll(raw, "\\", "/"), "/")
	if raw == "" || len(raw) > 1024 || strings.ContainsAny(raw, ":\x00") || !filepath.IsLocal(raw) {
		return ""
	}
	for _, part := range strings.Split(raw, "/") {
		if part == "" || strings.HasPrefix(part, ".") {
			return ""
		}
	}
	rel := filepath.FromSlash(raw)
	if strings.EqualFold(filepath.Ext(rel), ".flac") {
		return rel
	}
	return ""
}

func processTrack(root *os.Root, client *http.Client, job completedTrack) error {
	rel := downloadName(job.Path)
	if !songID.MatchString(job.ID) || rel == "" {
		return errors.New("다운로드 경로 또는 ID 오류")
	}
	info, err := root.Lstat(rel)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || time.Since(info.ModTime()) > 10*time.Minute {
		return errors.New("새로 받은 파일을 찾지 못함")
	}
	s := job.Info
	if s.Name == "" || s.Duration <= 0 || s.Artists == "" || s.Album == "" || s.Position == 0 || s.PublishTime == 0 || s.Cover == "" {
		if detail, ok := lookupSongs(client, []string{job.ID})[job.ID]; ok && (s.AlbumID == "" || detail.AlbumID == s.AlbumID) {
			if s.Name == "" {
				s.Name = detail.Name
			}
			if s.Artists == "" {
				s.Artists = detail.Artists
			}
			if s.Album == "" {
				s.Album = detail.Album
			}
			if s.Duration <= 0 {
				s.Duration = detail.Duration
			}
			if s.Position <= 0 {
				s.Position = detail.Position
			}
			if s.Disc == "" {
				s.Disc = detail.Disc
			}
			if len(s.AlbumArtists) == 0 {
				s.AlbumArtists = detail.AlbumArtists
			}
			if s.PublishTime == 0 {
				s.PublishTime = detail.PublishTime
			}
			if s.Cover == "" {
				s.Cover = detail.Cover
			}
		}
	}
	if s.Name == "" || s.Artists == "" || s.Album == "" || s.Duration <= 0 {
		return errors.New("곡 정보 부족")
	}
	meta := tagsFor(job.ID, s)
	return tagFLAC(root, rel, meta, getArtwork(client, meta.Cover))
}

func finishDownloads(jobs <-chan completedTrack, client *http.Client) {
	dir := downloadFolder()
	for job := range jobs {
		root, err := os.OpenRoot(dir)
		if err != nil {
			continue
		}
		err = processTrack(root, client, job)
		root.Close()
		if err != nil {
			fmt.Fprintln(os.Stderr, "다운로드 태그 보완 실패:", err)
		}
	}
}
