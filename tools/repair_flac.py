"""다운로드 목록에서 분리된 일반 FLAC 한 개를 곡 ID로 복구한다. Python 3.9+, Mutagen과 Pillow 필요."""
import argparse
import hashlib
import json
from io import BytesIO
import os
from pathlib import Path
import re
import shutil
import tempfile
from urllib.error import HTTPError
from urllib.request import Request, build_opener, HTTPRedirectHandler

from mutagen.flac import FLAC, Picture
from PIL import Image


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def fetch(url, limit):
    request = Request(url, headers={"User-Agent": "Mozilla/5.0", "Referer": "https://music.163.com/"})
    with build_opener(NoRedirect()).open(request, timeout=12) as response:
        data = response.read(limit + 1)
        if len(data) > limit or response.status != 200:
            raise ValueError("공개 정보 응답 오류")
        return data


def metadata(song_id):
    if not re.fullmatch(r"[1-9][0-9]{0,14}", song_id):
        raise ValueError("잘못된 곡 ID")
    result = json.loads(fetch("https://music.163.com/api/song/detail/?ids=%5B"+song_id+"%5D", 2 << 20))
    if result.get("code") != 200:
        raise ValueError("곡 정보 조회 실패")
    song, = result["songs"]
    if str(song["id"]) != song_id:
        raise ValueError("곡 ID 불일치")
    album = song["album"]
    names = lambda a: " / ".join(x["name"] for x in a if x.get("name"))
    fields = {"title": song["name"], "artist": names(song["artists"]), "album": album["name"]}
    if not all(fields.values()):
        raise ValueError("기본 정보 누락")
    if album.get("artists"):
        fields["albumartist"] = names(album["artists"])
    for key, val in (("tracknumber", song.get("no") or song.get("position")), ("discnumber", song.get("disc"))):
        if str(val).isdigit() and int(val) > 0:
            fields[key] = str(int(val))
    if album.get("publishTime"):
        from datetime import datetime, timezone, timedelta
        fields["date"] = datetime.fromtimestamp(album["publishTime"]/1000, timezone(timedelta(hours=8))).date().isoformat()
    return fields, song["duration"], album["picUrl"]


def cover(url):
    match = re.fullmatch(r"https?://(p[0-9]{1,3}\.music\.126\.net/[\w-]+={0,2}/\d+\.(?:png|jpe?g))(?:\?[^#]*)?", url, re.ASCII)
    if not match:
        raise ValueError("지원하지 않는 표지 주소")
    for query in ("", "?param=3000y3000", "?param=1500y1500"):
        try:
            data = fetch("https://"+match[1]+query, 0xffffff - 42)
            with Image.open(BytesIO(data), formats=("JPEG", "PNG")) as image:
                if max(image.size) > 8192 or image.width * image.height > 36_000_000:
                    continue
                image.load()
                pic = Picture()
                pic.type = 3
                pic.width, pic.height = image.size
                pic.depth = 8 * len(image.getbands())
                pic.mime = Image.MIME[image.format]
                pic.data = data
                return pic
        except HTTPError as error:
            if error.code not in (400, 404):
                raise
        except (ValueError, OSError, Image.DecompressionBombError):
            continue
    raise ValueError("사용 가능한 표지가 없습니다")


def improved_cover(url, pictures):
    fronts = [p for p in pictures if p.type == 3]
    if len(fronts) > 1:
        return None
    pic = cover(url)
    if fronts:
        try:
            with Image.open(BytesIO(fronts[0].data), formats=("JPEG", "PNG")) as old:
                if pic.width <= old.width or pic.height <= old.height:
                    return None
        except (ValueError, OSError, Image.DecompressionBombError):
            return None
    return pic


def digest(path, frames=False):
    h = hashlib.sha256()
    with path.open("rb") as f:
        if frames:
            if f.read(4) != b'fLaC':
                raise ValueError("일반 FLAC 파일만 지원")
            while True:
                block = f.read(4)
                if len(block) != 4:
                    raise ValueError("FLAC 메타데이터 오류")
                f.seek(int.from_bytes(block[1:], 'big'), 1)
                if block[0] & 128:
                    break
            if f.tell() >= path.stat().st_size:
                raise ValueError("오디오 프레임 누락")
        for chunk in iter(lambda: f.read(1 << 20), b''):
            h.update(chunk)
    return h.hexdigest()


def repair(src, song_id, backup_root, apply):
    if src.suffix.lower() != '.flac' or src.is_symlink() or not src.is_file():
        raise ValueError("일반 FLAC만 지정하세요")
    src = src.absolute()
    audio = FLAC(src)
    fields, ms, url = metadata(song_id)
    if ms <= 0 or abs(audio.info.length * 1000 - ms) > 1000:
        raise ValueError("재생 시간 불일치")
    missing = ('', 'undefined', '未知', '未知歌曲', '未知歌手', '未知专辑')
    changes = {}
    for key, value in fields.items():
        current = audio.get(key, [''])[0].strip()
        if current in missing:
            changes[key] = value
        elif key in ('title','artist','album') and current != value:
            raise ValueError("기존 태그와 충돌: "+key)
    filename = re.sub(r'[\\/:*?"<>|\x00-\x1f]', '／', fields['artist']+' - '+fields['title']).strip('. ')
    if not filename or len(filename.encode()) > 240:
        raise ValueError("파일명 확인 필요")
    dest = src.with_name(filename+'.flac')
    pairs = [(src, dest)]
    lyric = src.with_suffix('.lrc')
    if lyric.is_file() and not lyric.is_symlink():
        pairs.append((lyric, dest.with_suffix('.lrc')))
    for _, target in pairs:
        if os.path.lexists(target):
            raise FileExistsError(target)
    picture = improved_cover(url, audio.pictures)
    print(dest.name, changes, '앞표지', f'{picture.width}×{picture.height}' if picture else '유지', 'LRC 동반', len(pairs)==2)
    if not apply:
        return
    backup_root.mkdir(parents=True, exist_ok=True, mode=0o700)
    backup = Path(tempfile.mkdtemp(prefix=song_id+'-', dir=backup_root))
    print("백업", backup)
    for original, _ in pairs:
        copy = backup/original.name
        shutil.copy2(original, copy)
        if digest(original) != digest(copy):
            raise ValueError("백업 검증 실패")
    with tempfile.TemporaryDirectory(dir=src.parent) as work:
        tmp = Path(work)/dest.name
        shutil.copy2(backup/src.name, tmp)
        updated = FLAC(tmp)
        for key, value in changes.items():
            updated[key] = value
        if picture:
            others = [p for p in updated.pictures if p.type != 3]
            updated.clear_pictures()
            for other in others:
                updated.add_picture(other)
            updated.add_picture(picture)
        updated.save()
        check = FLAC(tmp)
        if any(check.get(key) != [value] for key, value in changes.items()):
            raise ValueError("태그 검증 실패")
        if picture and not any(p.type == 3 and p.data == picture.data for p in check.pictures):
            raise ValueError("표지 검증 실패")
        if digest(backup/src.name, True) != digest(tmp, True):
            raise ValueError("음원 프레임 변경 감지")
        for original, _ in pairs:
            if original.is_symlink() or digest(original) != digest(backup/original.name):
                raise ValueError("원본 파일 변경 감지")
        # 기존 파일이 있으면 덮어쓰지 않는다. 두 결과가 모두 준비된 뒤에만 이전 경로를 정리한다.
        os.link(tmp, dest)
        if len(pairs) == 2:
            os.link(lyric, dest.with_suffix('.lrc'))
        for original, _ in pairs:
            original.unlink()
    print("복구 완료", dest)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('file', type=Path)
    parser.add_argument('song_id')
    parser.add_argument('--apply', action='store_true', help='백업과 검증 후 파일 및 이름 변경')
    parser.add_argument('--backup-root', type=Path, default=Path.home()/'.neteasekr-backups')
    args = parser.parse_args()
    repair(args.file, args.song_id, args.backup_root, args.apply)
