function missingSongs(ko, albumFallback) {
  'use strict';
  const fields = new Map([['未知歌曲','name'],['未知歌手','artists'],['未知专辑','album'],['00:00','duration'],['0:00','duration']]);
  const slots = new Map(), cache = new Map(), failed = new Map();
  const downloads = new Set(), completed = [];
  const covers = new Map(), retryCover = new Map();
  let waiting, pending = [], timer;

  // React가 같은 DOM을 다른 곡에 재사용하면 현재 화면에 연결된 쪽을 선택한다.
  function current(fiber) {
    if (!fiber?.alternate) return fiber;
    let root = fiber;
    while (root.return) root = root.return;
    return root.stateNode?.current === root.alternate ? fiber.alternate : fiber;
  }
  const validId = id => /^[1-9]\d{0,14}$/.test(String(id));
  function fiberOf(el) {
    if (!el) return;
    const key = Object.keys(el).find(k => k.startsWith('__reactFiber$') || k.startsWith('__reactInternalInstance$'));
    return key && current(el[key]);
  }
  // 목록과 달리 재생바는 curPlaying.track, 펼친 재생 화면은 currentTrack을 쓴다.
  const largeCover = '.cover-area [data-testid="tid_vinylcover_cover"],.cover-area [class*="CenterImg_"][class*="Cover_"]';
  const expanded = '[class*="TrackTitleContainer_"],[data-testid="tid_tracktitle_container"]';
  function identify(el, field) {
    if (el.matches(largeCover) || el.closest(expanded)) {
      // 일부 화면은 미리 생성되어 이전 곡의 속성을 잠시 갖고 있다.
      const bar = document.querySelector('.vinyl-page-bar-wrapper .title-container,.vinyl-page-bar-wrapper .vinly-title');
      if (bar) return readID(bar,field);
    }
    return readID(el,field);
  }
  function readID(el, field) {
    let f = fiberOf(el);
    for (let depth=0; f && depth<48; depth++, f=f.return) {
      const p = f.memoizedProps;
      if (!p) continue;
      const row = p.row || (p.primaryValue != null && p.data ? p : null);
      const playing = p.curPlaying;
      const track = row ? row.data : (p.currentTrack || playing?.track);
      if (row) {
        if (!track) return;
        const primary = String(row.primaryValue);
        const id = String(track.id ?? track.origin?.id);
        if (!validId(id)) return;
        // 다운로드한 곡의 제목 열은 곡 ID, 앨범 열은 track-곡ID 형식의 다운로드 키를 쓴다.
        if (track.download && track.origin) {
          const origin = track.origin;
          const byTrack = primary===id && track.id!=null;
          const byDownload = primary==='track-'+id && track.offlineId===primary;
          if ((!byTrack && !byDownload) || track.type!=='track' || String(origin.id)!==id ||
              (track.offlineId!=null && track.offlineId!=='track-'+id) ||
              [track.privilege?.id,origin.privilege?.id].some(v=>v!=null && String(v)!==id) ||
              origin.name || origin.artists?.length || (field==='cover' && origin.album?.picUrl)) return;
        } else if (primary!==id || track.id==null || String(track.privilege?.id)!==id) return;
        if (track.name || track.artists?.length || (field==='cover' && track.album?.picUrl)) return;
        return id;
      }
      if (!playing && !p.currentTrack) continue;
      const type = p.resourceType || playing?.resourceType;
      if (field==='duration' || p.isLocalTrack || p.curVoice || playing?.voice || p.isVoice ||
          (type && type!=='track') || (!type && playing?.localTrack)) return;
      const id = String(playing?.trackId || track?.id || p.onlineResourceId || playing?.resourceId);
      if (!validId(id) || [track?.id,track?.privilege?.id,p.resourcePrivilege?.id,p.onlineResourceId]
          .some(v=>v && String(v)!==id)) return;
      if (!track && !p.resourcePrivilege && !playing?.trackId) continue;
      if (field==='cover' && (track?.album?.picUrl || p.imgSrc)) return;
      if (field==='name' && (p.resourceName || p.playingResourceName || track?.name) &&
          !fields.has(p.resourceName || p.playingResourceName || track?.name)) return;
      if (field==='artists' && (p.resourceArtists || p.playingRresourceArtists || track?.artists)?.some(a=>a?.name)) return;
      if (field==='album' && track?.album?.name) return;
      return id;
    }
  }

  // 앱이 메모리 안에서 관리하는 탐색 기록을 사용해야 뒤로 가기도 유지된다.
  function router(el) {
    for (let f=fiberOf(el); f; f=f.return) {
      const p = f.memoizedProps;
      for (const h of [p?.value?.history, p?.history, f.stateNode?.history]) {
        if (typeof h?.push === 'function' && h.location && typeof h.listen === 'function') return h;
      }
    }
  }
  function linkGroup(el, field, song, id) {
    const album = field === 'album';
    const parts = album ? [{name:song.album,id:song.albumId}] : song.people;
    if (!parts?.some(item=>validId(item.id))) return;
    const group = document.createElement('span');
    group.className = 'neteasekr-links';
    group.setAttribute('translate','no');
    parts.forEach((item,i)=>{
      if (i) group.append(' / ');
      if (!validId(item.id)) return group.append(item.name);
      const path = (album ? '/album/' : '/userDetail/artist/') + item.id;
      const a = document.createElement('a');
      a.textContent = item.name;
      a.href = '#';
      a.title = item.name;
      a.draggable = false;
      a.style.cssText = 'color:inherit;cursor:pointer';
      for (const event of ['mousedown','mouseup','dblclick']) a.addEventListener(event,e=>e.stopPropagation());
      a.addEventListener('click', e=>{
        e.preventDefault();
        e.stopPropagation();
        if (!group.isConnected || identify(el, field)!==id) return;
        const history = router(el);
        if (history && history.location.pathname !== path) history.push(path);
      });
      group.append(a);
    });
    return group;
  }
  function clearLinks(slot) {
    slot.group?.remove();
    slot.group = null;
  }
  function renderLinks(node,slot,el,song,id) {
    if (slot.group && (slot.id!==id || !slot.group.isConnected)) clearLinks(slot);
    if (slot.attr || !song || !['artists','album'].includes(slot.field)) return false;
    if (!slot.group) {
      const group = linkGroup(el,slot.field,song,id);
      if (!group) return false;
      slot.group = group;
      slot.id = id;
      node.after(group);
    }
    return true;
  }
  function duration(ms) {
    if (!(ms>0)) return '';
    const seconds = Math.floor(ms / 1000);
    return [Math.floor(seconds/60),seconds%60].map(n=>String(n).padStart(2,'0')).join(':');
  }
  // 원래 표지와 재생 버튼은 그대로 두고, 같은 행에서 로딩이 끝난 표지만 덧댄다.
  function syncCovers(wanted) {
    for (const [box, entry] of covers) {
      if (wanted.get(box) === entry.id) continue;
      entry.img.onload = entry.img.onerror = null;
      entry.img.remove();
      covers.delete(box);
    }
    for (const [box, id] of wanted) {
      const url = box.matches(largeCover) ? cache.get(id).cover.split('?')[0] : cache.get(id).cover;
      if (covers.has(box) || retryCover.get(url) > Date.now()) continue;
      const img = new Image();
      img.alt = '';
      img.draggable = false;
      img.referrerPolicy = 'no-referrer';
      img.className = 'neteasekr-cover';
      img.style.cssText = 'position:absolute;inset:0;width:100%;height:100%;object-fit:cover;pointer-events:none;border-radius:inherit';
      if (box.matches('.miniVinylWrapper')) {
        img.style.cssText += ';width:68.75%;height:68.75%;margin:auto;border-radius:50%';
      }
      covers.set(box, {img, id});
      img.onload = () => {
        if (covers.get(box)?.img !== img) return;
        if (!box.isConnected || identify(box, 'cover') !== id) {
          covers.delete(box);
          return;
        }
        retryCover.delete(url);
        box.insertBefore(img, box.querySelector(':scope > .cover-play'));
      };
      img.onerror = () => {
        if (covers.get(box)?.img !== img) return;
        covers.delete(box);
        retryCover.set(url, Date.now() + 300000);
      };
      img.src = url;
    }
  }
  // 곡 조회와 같은 로컬 연결을 사용하되, 새로 연 앨범을 먼저 처리한다.
  let queuedAlbum, sentAlbum;
  function requestAlbum(id,trackIds) {
    return new Promise(resolve => {
      queuedAlbum?.finish(null);
      const job = {id, trackIds, finish(value) {
        clearTimeout(timeout);
        if (queuedAlbum === job) queuedAlbum = null;
        resolve(value);
      }};
      const timeout = setTimeout(()=>job.finish(null), 18000);
      queuedAlbum = job;
      sendAlbum();
    });
  }
  function sendAlbum() {
    if (!waiting || !queuedAlbum) return;
    sentAlbum = queuedAlbum;
    queuedAlbum = null;
    waiting({albumId:sentAlbum.id,trackIds:sentAlbum.trackIds});
    waiting = null;
  }
  function reconcile() {
    clearTimeout(timer);
    // 전환 중에 뒤늦게 나타나는 빈 제목과 가수 칸도 다시 확인한다.
    for (const root of document.querySelectorAll(expanded)) {
      for (const el of root.querySelectorAll('.two-line .title,.info-line .info.artist > span')) watch.player(el);
      for (const node of root.querySelector('.info.album')?.childNodes || []) {
        if (node.nodeType===3 && node.data==='未知' && !slots.has(node)) watch(node);
      }
    }
    const ids = new Set();
    // 다운로드 대기열은 현재 화면에 없는 항목도 포함한다. 목록에서 조회한 정보도 재사용한다.
    for (const job of downloads) {
      for (const id of job.ids) {
        if (cache.has(id)) job.ids.delete(id);
        else if (ids.size<32) ids.add(id);
      }
      if (!job.ids.size) job.finish();
    }
    const wanted = new Map();
    for (const [node, slot] of slots) {
      const {attr, field, base} = slot;
      const el = attr ? node : node.parentElement;
      const value = attr ? node.getAttribute(attr) : node.data;
      if (!node.isConnected || value !== slot.last) {
        clearLinks(slot);
        slots.delete(node);
        continue;
      }
      const id = identify(el, field);
      if (slot.inserted && !id) {
        clearLinks(slot);
        slots.delete(node);
        node.remove();
        continue;
      }
      const song = cache.get(id);
      if (field === 'name' && song?.cover) {
        const cell = el.closest('[data-testid="tid_track_title_cell"],[class*="StyledTitleCell_"]');
        const box = cell?.querySelector('.cover') || el.closest('.side .left')?.querySelector('.miniVinylWrapper');
        if (box && identify(box, 'cover') === id) wanted.set(box, id);
      }
      const text = field === 'duration' ? duration(song?.duration) : song?.[field];
      const next = renderLinks(node, slot, el, song, id) ? '' : text || base;
      if (next !== value) {
        slot.last = next;
        if (attr) node.setAttribute(attr, next);
        else node.data = next;
      }
      if (!id) slots.delete(node);
      else if (!song && !(failed.get(id)>Date.now()) && ids.size<32) ids.add(id);
    }
    for (const box of document.querySelectorAll(largeCover)) {
      const id = identify(box, 'cover');
      if (cache.get(id)?.cover) wanted.set(box, id);
    }
    syncCovers(wanted);
    if (waiting && completed.length) {
      waiting({completed:completed.shift()});
      waiting = null;
    }
    sendAlbum();
    if (waiting && ids.size) {
      pending = Array.from(ids);
      waiting(pending);
      waiting = null;
    }
    clearTimeout(timer);
    if (slots.size) timer = setTimeout(reconcile, 1000);
  }
  window[Symbol.for('neteasekr.details')] = {
    next(result) {
      if (sentAlbum) {
        sentAlbum.finish(result);
        sentAlbum = null;
      }
      for (const id of pending) {
        if (result?.[id]?.name) cache.set(id, result[id]);
        else {
          failed.set(id, Date.now()+300000);
          for (const job of downloads) job.ids.delete(id);
        }
      }
      pending = [];
      return new Promise(resolve => {
        waiting = resolve;
        reconcile();
      });
    }
  };
  function watch(node, attr) {
    if (attr && attr !== 'title') return false;
    const raw = attr ? node.getAttribute(attr) : node.data;
    if (!raw) return false;
    if (slots.get(node)?.last === raw) return true;
    const field = fields.get(raw) || (raw === '未知' && !attr && node.parentElement.matches('.info.album') ? 'album' : null);
    if (!field) return false;
    const el = attr ? node : node.parentElement;
    if (!identify(el, field)) return false;
    const base = ko.get(raw) || (field === 'album' ? ko.get('未知专辑') : raw);
    if (slots.has(node)) clearLinks(slots.get(node));
    slots.set(node, {attr, field, base, last:base});
    if (attr) node.setAttribute(attr, base);
    else if (raw !== base) node.data = base;
    clearTimeout(timer);
    timer = setTimeout(reconcile, 60);
    return true;
  }
  // 펼친 재생 화면은 제목과 참여자가 비면 글자 자체를 만들지 않는다.
  watch.player = el => {
    const field = el.matches('.two-line .title') ? 'name' : 'artists';
    if (!identify(el,field) || el.querySelector('.neteasekr-links')) return;
    if (Array.from(el.childNodes).some(n=>n.nodeType===3 && (n.data.trim() || slots.has(n)))) return;
    if (field==='artists' && el.children.length) return;
    const node = document.createTextNode(field==='name' ? '未知歌曲' : '未知歌手');
    if (field==='name') el.insertBefore(node,el.querySelector(':scope > span.label'));
    else el.append(node);
    if (watch(node)) slots.get(node).inserted = true;
  };
  watch.completed = job=>{
    completed.push(job);
    reconcile();
  };
  watch.lookup = ids => new Promise(resolve=>{
    const job = {ids:new Set(ids),finish() {
      clearTimeout(deadline);
      downloads.delete(job);
      resolve(new Map(ids.map(id=>[id,cache.get(id)])));
    }};
    const deadline = setTimeout(job.finish, 9000);
    downloads.add(job);
    reconcile();
  });
  watch.album = albumFallback(fiberOf,requestAlbum);
  return watch;
}
