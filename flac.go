package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type flacBlock struct {
	kind byte
	data []byte
}

var invalidFLAC = errors.New("지원하지 않거나 불완전한 FLAC")
var le = binary.LittleEndian
var be = binary.BigEndian

// 원본 스트림 정보와 탐색 표는 그대로 두고 메타데이터 뒤의 압축 프레임만 복사한다.
func readFLAC(r io.Reader, ms int) ([]flacBlock, error) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil || string(h[:]) != "fLaC" {
		return nil, invalidFLAC
	}
	var blocks []flacBlock
	total := 0
	for i := 0; i < 256; i++ {
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return nil, invalidFLAC
		}
		kind := h[0] & 127
		size := int(be.Uint32(h[:]) & 0xffffff)
		total += size
		if total > 32<<20 || kind == 127 || (i == 0) != (kind == 0) {
			return nil, invalidFLAC
		}
		data := make([]byte, size)
		if _, err := io.ReadFull(r, data); err != nil {
			return nil, invalidFLAC
		}
		if kind == 0 {
			if size != 34 {
				return nil, invalidFLAC
			}
			desc := be.Uint64(data[10:18])
			rate := desc >> 44
			samples := desc & 0xfffffffff
			if rate == 0 || ms <= 0 {
				return nil, invalidFLAC
			}
			delta := int(samples*1000/rate) - ms
			if delta > 1000 || delta < -1000 {
				return nil, errors.New("재생 시간 불일치")
			}
		}
		blocks = append(blocks, flacBlock{kind, data})
		if h[0]&128 != 0 {
			return blocks, nil
		}
	}
	return nil, invalidFLAC
}

func appendText(dst []byte, text string) []byte {
	dst = le.AppendUint32(dst, uint32(len(text)))
	return append(dst, text...)
}
func readText(data *[]byte) (string, error) {
	b := *data
	if len(b) < 4 {
		return "", invalidFLAC
	}
	n := int(le.Uint32(b))
	if n > len(b)-4 {
		return "", invalidFLAC
	}
	*data = b[4+n:]
	return string(b[4 : 4+n]), nil
}

func fillComments(raw []byte, fields map[string]string) ([]byte, bool, error) {
	vendor, err := readText(&raw)
	if err != nil || len(raw) < 4 {
		return nil, false, invalidFLAC
	}
	count := le.Uint32(raw)
	raw = raw[4:]
	if count > 65535 {
		return nil, false, invalidFLAC
	}
	var comments []string
	have := map[string]bool{}
	for i := uint32(0); i < count; i++ {
		text, err := readText(&raw)
		if err != nil {
			return nil, false, err
		}
		k, v, ok := strings.Cut(text, "=")
		if !ok {
			return nil, false, invalidFLAC
		}
		k = strings.ToUpper(k)
		if k == "ALBUM ARTIST" {
			k = "ALBUMARTIST"
		}
		if fields[k] != "" {
			switch strings.TrimSpace(v) {
			case "", "undefined", "未知", "未知歌曲", "未知歌手", "未知专辑":
				continue
			}
			have[k] = true
		}
		comments = append(comments, text)
	}
	if len(raw) != 0 {
		return nil, false, invalidFLAC
	}
	changed := false
	for _, k := range []string{"TITLE", "ARTIST", "ALBUM", "ALBUMARTIST", "TRACKNUMBER", "DISCNUMBER", "DATE"} {
		if v := fields[k]; !have[k] && v != "" {
			comments = append(comments, k+"="+v)
			changed = true
		}
	}
	dst := le.AppendUint32(appendText(nil, vendor), uint32(len(comments)))
	for _, text := range comments {
		dst = appendText(dst, text)
	}
	return dst, changed, nil
}

// FLAC 블록 길이는 24비트다. 앞표지의 고정 필드 32바이트와 MIME 형식을 제외한다.
const maxPictureBytes = 0xffffff - 32 - len("image/jpeg")

type artwork struct {
	block         []byte
	width, height int
}

func frontCover(data []byte) (*artwork, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || cfg.Width < 1 || cfg.Height < 1 ||
		cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 36000000 || len(data) > maxPictureBytes {
		return nil, errors.New("표지 형식 또는 크기 오류")
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return nil, err
	}
	mime := "image/" + format
	dst := be.AppendUint32(nil, 3)
	dst = be.AppendUint32(dst, uint32(len(mime)))
	dst = append(dst, mime...)
	for _, v := range []int{0, cfg.Width, cfg.Height, 24, 0, len(data)} {
		dst = be.AppendUint32(dst, uint32(v))
	}
	return &artwork{append(dst, data...), cfg.Width, cfg.Height}, nil
}

// 태그에 기록된 너비와 높이가 0인 파일도 있어 실제 그림의 크기를 대조한다.
func (pic *artwork) largerThan(block []byte) bool {
	if len(block) < 4 {
		return false
	}
	data := block[4:]
	for i := 0; i < 2; i++ { // MIME 형식과 설명
		if len(data) < 4 {
			return false
		}
		n := int(be.Uint32(data))
		if n < 0 || n > len(data)-4 {
			return false
		}
		data = data[4+n:]
	}
	if len(data) < 20 || int(be.Uint32(data[16:])) != len(data)-20 {
		return false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data[20:]))
	return err == nil && pic.width > cfg.Width && pic.height > cfg.Height
}

func fillFLAC(blocks []flacBlock, fields map[string]string, picture *artwork) ([]flacBlock, bool, error) {
	index := -1
	front := -1
	for i, b := range blocks {
		if b.kind == 4 {
			if index >= 0 {
				return nil, false, invalidFLAC
			}
			index = i
		}
		if b.kind == 6 && len(b.data) >= 4 && be.Uint32(b.data) == 3 {
			if front != -1 {
				picture = nil
			} // 앞표지가 여러 장이면 모두 보존한다.
			front = i
		}
	}
	if index < 0 {
		index = len(blocks)
		blocks = append(blocks, flacBlock{4, le.AppendUint32(appendText(nil, "NetEaseMusic KO"), 0)})
	}
	data, changed, err := fillComments(blocks[index].data, fields)
	if err != nil {
		return nil, false, err
	}
	blocks[index].data = data
	if picture != nil {
		if front < 0 {
			blocks = append(blocks, flacBlock{6, picture.block})
			changed = true
		} else if picture.largerThan(blocks[front].data) {
			blocks[front].data = picture.block
			changed = true
		}
	}
	return blocks, changed, nil
}

func writeHeader(w io.Writer, blocks []flacBlock) error {
	if _, err := io.WriteString(w, "fLaC"); err != nil {
		return err
	}
	for i, b := range blocks {
		if len(b.data) > 0xffffff {
			return invalidFLAC
		}
		kind := b.kind
		if i == len(blocks)-1 {
			kind |= 128
		}
		header := be.AppendUint32(nil, uint32(kind)<<24|uint32(len(b.data)))
		if _, err := w.Write(header); err != nil {
			return err
		}
		if _, err := w.Write(b.data); err != nil {
			return err
		}
	}
	return nil
}

// 같은 디렉터리에 새 파일을 완성하고, 프레임 검증과 원본 백업이 모두 성공해야 교체한다.
func tagFLAC(root *os.Root, rel string, meta fileTags, picture *artwork) error {
	if !strings.EqualFold(filepath.Ext(rel), ".flac") {
		return invalidFLAC
	}
	before, err := root.Lstat(rel)
	if err != nil || !before.Mode().IsRegular() {
		return invalidFLAC
	}
	src, err := root.Open(rel)
	if err != nil {
		return err
	}
	defer src.Close()
	if info, err := src.Stat(); err != nil || !os.SameFile(info, before) {
		return invalidFLAC
	}
	blocks, err := readFLAC(src, meta.Duration)
	if err != nil {
		return err
	}
	blocks, changed, err := fillFLAC(blocks, meta.Fields, picture)
	if err != nil || !changed {
		return err
	}
	nonce := strconv.FormatInt(time.Now().UnixNano(), 10)
	temp := filepath.Join(filepath.Dir(rel), ".neteasekr-"+nonce+".tmp")
	dst, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_RDWR, before.Mode().Perm())
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	defer dst.Close()
	if err = writeHeader(dst, blocks); err != nil {
		return err
	}
	original := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, original), src)
	if err != nil || n < 4 {
		return invalidFLAC
	}
	if err = dst.Sync(); err != nil {
		return err
	}
	if _, err = dst.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err = readFLAC(dst, meta.Duration); err != nil {
		return err
	}
	check := sha256.New()
	if _, err = io.Copy(check, dst); err != nil || !bytes.Equal(check.Sum(nil), original.Sum(nil)) {
		return invalidFLAC
	}
	if err = dst.Close(); err != nil {
		return err
	}
	if err = src.Close(); err != nil {
		return err
	}
	cur, err := root.Lstat(rel)
	if err != nil || !os.SameFile(before, cur) || before.Size() != cur.Size() || !before.ModTime().Equal(cur.ModTime()) {
		return errors.New("원본 변경 감지")
	}
	if err = root.MkdirAll(".neteasekr-backups", 0700); err != nil {
		return err
	}
	backup := filepath.Join(".neteasekr-backups", fmt.Sprintf("%s-%s.flac.bak", meta.ID, nonce))
	if err = root.Link(rel, backup); err != nil {
		return err
	}
	return root.Rename(temp, rel)
}
