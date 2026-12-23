function neteaseKorean(dictionary, missingSongs, albumFallback, downloadTags) {
  'use strict';
  if (window !== window.top || location.protocol !== 'orpheus:' ||
      location.host !== 'orpheus' || !/^\/(?:pub\/)?(?:v?\d+(?:\.\d+)*\/)?(app|subApp|index)(?:[.-][0-9a-f]{6,64})?\.html$/i.test(location.pathname)) return false;
  const key = Symbol.for('neteasekr.observer');
  if (window[key]) return true;

  const ko = new Map();
  for (const line of dictionary.split(/\r?\n/)) {
    const i = line.indexOf('=');
    if (i > 0 && !line.startsWith('#')) ko.set(line.slice(0, i), line.slice(i + 1));
  }
  function loadedModules() {
    const chunks = window.webpackJsonp;
    if (!Array.isArray(chunks) || chunks.push === Array.prototype.push) return;
    const key = 'neteasekrModules' + Date.now();
    let runtime;
    const entry = [[],{[key]:(module,exports,require)=>{runtime=require}},[[key]]];
    try {
      chunks.push(entry);
      if (!runtime?.m || !runtime.c) return;
      return runtime;
    } catch { return; } finally {
      if (chunks[chunks.length-1]===entry) chunks.pop();
      if (runtime?.m) delete runtime.m[key];
      if (runtime?.c) delete runtime.c[key];
    }
  }
  const watch = missingSongs(ko, (fiberOf,lookupAlbum)=>albumFallback(fiberOf,lookupAlbum,loadedModules));
  const connectDownloads = downloadTags(loadedModules,watch.lookup,watch.completed);
  let menuReady = false;
  // 이 메뉴는 HTML을 거치지 않는다. 앱이 만든 메뉴에서 동작과 연결된 표시 문구만 번역한다.
  function translateMenu(items) {
    if (!Array.isArray(items)) return;
    for (const item of items) {
      if (!item) continue;
      if (item.children) translateMenu(item.children);
      if (typeof item.text !== 'string' || (item.action_id == null && !item.children)) continue;
      const label = item.text.trim();
      const key = /^(.*?)(\s*[(（](?:[A-Za-z0-9+⌘⇧⌥⌃←→↑↓ ]+)[)）])$/.exec(label);
      const next = lookup(label) || (key && ko.has(key[1]) && ko.get(key[1])+' '+key[2].trim());
      if (next) item.text = next;
    }
  }
  function installMenu() {
    if (menuReady) return;
    const runtime = loadedModules();
    if (!runtime) return;
    for (const mod of Object.values(runtime.c)) {
      const exports = mod?.exports;
      if (!exports || !Object.prototype.hasOwnProperty.call(exports,'WindowHelper')) continue;
      const helper = exports.WindowHelper;
      if (typeof helper?.popMenu !== 'function') continue;
      const original = helper.popMenu;
      helper.popMenu = function(options) {
        // 원본 함수가 action_id를 menu_id로 바꾸므로 같은 항목을 그대로 넘긴다.
        try { translateMenu(options?.content); } catch {}
        return original.apply(this,arguments);
      };
      menuReady = true;
      break;
    }
  }
  const attrs = ['title', 'placeholder', 'aria-label', 'data-tooltip'];
  const ignore = 'script,style,noscript,code,pre,textarea,iframe,webview,[contenteditable]:not([contenteditable="false"]),[translate="no"]';
  const media = [
    '.cmd-metacard-content > .header', '.cmd-metacard-content > .title', '.cmd-metacard-content > .subtitle',
    '.cmd-metacard-content > .footer .voice-track', '.cmd-card-body > .cmd-typography',
    '[class*="Names_"]', '[class*="rankRowCls_"] .cmd-typography .cmd-typography',
    '[class*="StyledPodcastCard_"] .name-row', '.audio-name', '.albumName', '.artistName',
    '[class*="PlaylistCardHoverContentContainer_"] .name','[class*="ArtistWrapper_"] > .cmd-typography',
    '[class*="FixedRatioContainer_"] > [class*="Title_"]','.content > .cmd-typography.song-name',
    '.trackName', '.playlistName', '.user-name', '.userName', '.file-name', '.filename',
    '[data-testid="tid_eventcard_message"]', '[data-testid="tid_playlistcard_hover"] .name',
    '.hover-content .name', '.cmd-metacard-content .name', '.cmd-metacard-content .sub-title a',
    '[data-testid$="_nickname"]','[data-testid$="_username"]','[data-testid$="_songname"]',
    '[data-testid$="_artist_name"]','[data-testid$="_album_name"]','[data-testid$="_song_name"]',
    '[data-testid$="_playlist_name"]','[data-testid$="_comment_content"]',
    '.artist', '.artists', '.nickname', '.author', '.alias', '.lyric', '.lyric-line',
    '.comment-content', '.song-name', '.songName', '.playlist-name', '.album-name', '.background > .main',
    'h4.title.ellipsis', '.track-name', '.vinly-title', '.text-artists', '.text-title',
    '.one-line .title', '.two-line .title', '[class*="LyricLine"]', '[class*="LyricText"]',
    '[class*="lyricLine"]', '[class*="lyric-line"]', '[class*="lyricContent"]',
    '[data-testid="pet-lyrics"]', '[data-testid="tid_privateitem_nickname"]',
    '[data-testid="tid_track_album_link"]', '[data-testid="tid_tracktitle_artist"]',
    '[data-testid="tid_tracktitlecell_artist"]', '[data-testid="tid_tracktitle_album"]',
    '[data-testid="tid_commentcard_content"]', '[data-testid="tid_playlist_card_title"]',
    '[data-testid="tid_userdetail_header_title"]', '[data-testid="tid_searchresults_playlist_titlelink"]',
    '[data-testid="tid_voicetitlecell_title"]', '[data-testid="tid_voicetitlecell_audio_title"]',
    '[data-testid="tid_createplaylist_section"] .main',
    '[data-testid="tid_tracktitle_container"] .title', '[data-testid="tid_track_title_cell"] .title',
    '[data-testid="tid_playinglist_titlecell"] .title',
    'a[href*="/artist/"]', 'a[href*="/song/"]', 'a[href*="/album/"]', 'a[href*="/user/"]'
  ].join(',');
  const track = '[data-testid="tid_track_title_cell"],[data-testid="tid_tracktitle_container"],[data-testid="tid_playinglist_item_content"]';
  const tag = '.tag,.cmd-tag,.label,button,[role="button"],[data-testid$="_btn"]';
  const counts = /^(创建的歌单|收藏的歌单|播放全部|全部播放|歌单|收藏者|单曲|歌曲|评论|专辑|视频|播客|声音|全部|已下载|下载中|歌曲列表|粉丝|关注|播放列表|最近播放|查看评论)\s*([（(]?\s*[\d,.]+[万亿+]?\s*[)）]?)$/;
  function lookup(text) {
    if (ko.has(text)) return ko.get(text);
    const plain = text.replace(/[\u200b\ufe0e\ufe0f]/g,'').replace(/\s+/g,' ').trim();
    if (plain !== text && ko.has(plain)) return ko.get(plain);
    const stem = plain.replace(/(?:[！!。~～，,]|\.{3}|…)+$/,'');
    if (stem.length >= 3 && stem !== plain && ko.has(stem)) return ko.get(stem);
    let m = counts.exec(text);
    if (m) return ko.get(m[1]) + ' ' + m[2].replace('万','만').replace('亿','억');
    m = /^(\d+)\s*(秒|分钟|小时|天)前$/.exec(text);
    if (m) return m[1]+({秒:'초',分钟:'분',小时:'시간',天:'일'})[m[2]]+' 전';
    m = /^每\s*(\d+)\s*(分钟|小时|天|周|个月)更新$/.exec(text);
    if (m) return m[1]+({分钟:'분',小时:'시간',天:'일',周:'주',个月:'개월'})[m[2]]+'마다 업데이트';
    m = /^更新\s*(\d+)\s*首$/.exec(text);
    if (m) return m[1]+'곡 업데이트';
    m = /^(\d{4}[./-]\d{1,2}[./-]\d{1,2})到期$/.exec(text);
    if (m) return m[1]+' 만료';
    m = /^(\d{1,2})月黑胶乐签$/.exec(text);
    if (m) return m[1]+'월 '+ko.get('黑胶乐签');
    m = /^每周([一二三四五六日天])更新$/.exec(text);
    if (m) return '매주 '+'월화수목금토일일'['一二三四五六日天'.indexOf(m[1])]+'요일 업데이트';
    m = /^(?:每天|每日)\s*(\d{1,2}:\d{2})\s*更新$/.exec(text);
    if (m) return '매일 '+m[1]+' 업데이트';
    m = /^(\d{1,2})月(\d{1,2})日(更新)?$/.exec(text);
    if (m) return m[1]+'월 '+m[2]+'일'+(m[3]?' 업데이트':'');
    m = /^(\d{4})年(\d{1,2})月(\d{1,2})日$/.exec(text);
    if (m) return m[1]+'년 '+m[2]+'월 '+m[3]+'일';
    m = /^([^\d()（）]{1,18})\s*[(（]\s*([\d,.]+[万亿]?\+?)\s*[）)]$/.exec(text);
    if (m && ko.has(m[1].trim())) return ko.get(m[1].trim())+' ('+m[2].replace('万','만').replace('亿','억')+')';
    m = /^(?:Tag|标签)[:：]\s*(.+)$/.exec(text);
    if (m && ko.has(m[1])) return ko.get(m[1]);
    m = /^(播放|暂停|下一首|上一首|静音|音量|歌词|搜索|关闭)\s*[（(]([⌘⌥⇧⌃+ ]*)空格[）)]$/.exec(text);
    if (m) return ko.get(m[1])+' ('+m[2]+'스페이스바)';
    m = /^(今天|昨天|前天)\s*(\d{1,2}:\d{2}(?::\d{2})?)$/.exec(text);
    if (m) return ko.get(m[1])+' '+m[2];
    m = /^(共\s*)?([\d,]+)\s*(首歌曲|首歌|首|首音乐|个声音|张专辑|个歌单|条评论|集|期)$/.exec(text);
    if (m) return (m[1] ? '총 ' : '') + m[2] + (m[3].startsWith('首') ? '곡' : m[3] === '张专辑' ? '장' : /^(集|期)$/.test(m[3]) ? '회' : '개');
    m = /^([🔥\s]*)大家都在搜[：: ]*(.*)$/u.exec(text);
    if (m) return m[1] + '인기 검색어 ' + m[2];
    m = /^(播放|暂停|上一首|下一首|设置|关闭|音量|静音|搜索|歌词|喜欢|评论|下载|歌手|专辑|歌单|简介|标签|单曲|声音|艺人|播客|来源|创建者)([：:]|\s*[(（][^一-龥]+[）)])$/.exec(text);
    if (m) return ko.get(m[1]) + m[2].replace('：', ':');
    m = /^已(优先)?设置(标准|极高|无损|Hi-Res|超清母带|高清臻音|沉浸环绕声|臻音全景声)(音质)?(播放|下载)$/.exec(text);
    if (m) return (ko.get(m[2]) || m[2]) + ' 음질로 ' + ko.get(m[4]) + '하도록 설정했습니다';
    return null;
  }
  // 추천 카드에는 서버가 만든 안내 문구와 작품명이 섞여 있다. 정해진 문장 틀만 바꾼다.
  function contextual(el,t) {
    if (!/的(?:雷达歌单|宝藏歌单|专属歌单|私人雷达)$|^\d{2}后$|^超[\d.]+%|[万亿]\+?$|^(?:分|新|包含 「|」 等|首歌曲|有|条新动态[,，]?)$|^近三个月|^听|听起$|无限漫游$|日推$|推荐$|热门精选$|^\d+日$|^第\d+天|为你定制$|万人?(?:评论|红心|播放|收藏)$/.test(t)) return;
    let m;
    if (el.closest('.block-title,.cmd-tabs-tab,[class*="SectionTitle_"],[class*="TitleLinkWrapper_"],.new-home-style [class*="Title_"]')) {
      m = /^(.+?)的(雷达歌单|宝藏歌单|专属歌单|私人雷达)$/.exec(t);
      if (m) return m[1]+'님의 '+ko.get(m[2]);
      m = /^根据[「《](.+)[」》]为你推荐$/.exec(t);
      if (m) return '「'+m[1]+'」 기반 추천';
      m = /^(?:你)?(听过|常听|喜欢|关注)的(.+?)\s*为你定制$/.exec(t);
      if (m) return ({听过:'최근 들은',常听:'자주 듣는',喜欢:'좋아하는',关注:'팔로우한'})[m[1]]+' '+m[2]+' 맞춤 추천';
    }
    if (/^\d{1,2}日$/.test(t) && el.closest('[class*="ProgressBoxItem_"]')) return t.slice(0,-1)+'일';
    m = /^第(\d+)天，得$/.exec(t);
    if (m && el.closest('.info-wrapper')) return m[1]+'일 차 보상 ';
    if (el.closest('.cmd-tabs-tab,.cmd-tag,[class*="Category"],[class*="Filter"],[class*="category"]')) {
      m = /^(\d{2})后$/.exec(t);
      if (m) return (Number(m[1])<30?'20':'19')+m[1]+'년대생';
      m = /^超([\d.]+%)人(收藏|播放|喜欢|收听|分享)$/.exec(t);
      if (m) return m[1]+' 이상이 '+({收藏:'저장',播放:'재생',喜欢:'좋아요',收听:'청취',分享:'공유'})[m[2]];
      m = /^(十|百|千|[\d.]+)?万人?(评论|红心|播放|收藏)$/.exec(t);
      if (m) return ({评论:'댓글',红心:'좋아요',播放:'재생',收藏:'저장'})[m[2]]+' '+(({十:'10',百:'100',千:'1000'})[m[1]]||m[1]||'1')+'만';
    }
    if (el.closest('.play-count,.play-count-wrapper,[class*="PlayCount"],[class*="playCount"],.cmd-tag,[class*="Count_"]')) {
      m = /^([\d,.]+)\s*([万亿])(\+?)$/.exec(t);
      if (m) return m[1]+(m[2]==='万'?'만':'억')+m[3];
    }
    if (t==='分' && el.matches('.unit') && el.closest('[class*="ScoreContainer"],.extra-score')) return '점';
    if (t==='新' && el.matches('[class*="rankRowCls_"] > .cmd-typography')) return '신규';
    if (el.matches('.voice-track') && el.closest('.cmd-metacard-content')) {
      if (t==='包含 「') return '「';
      if (t==='」 等') return '」 등 ';
      if (t==='首歌曲') return '곡 수록';
    }
    if (el.closest('[data-testid="tid_community_newnotice"]')) {
      m = /^近三个月有(\d+)首新歌发布$/.exec(t);
      if (m) return '최근 3개월간 신곡 '+m[1]+'곡 발매';
    }
    if (el.closest('#page_pc_community [class*="HeaderWrapper"]')) {
      if (t==='有') return '새 소식 ';
      if (/^条新动态[,，]?$/.test(t)) return '개 · ';
    }
    if (!el.closest('#page_pc_home') || el.closest('.track-name,.artist,.song-name,[data-testid="tid_playlist_card_title"]')) return;
    if (el.closest('.mini .title')) {
      m = /^听·(.+)$/.exec(t);
      if (m) return m[1]+' 듣기';
    }
    if (el.closest('.title-wrap,[data-testid="tid_playlistcard_hover"] .name,.hover-content .name')) {
      m = /^(每日推荐[｜|])?(?:今天)?从[「《](.+)[」》](听起|开启无限漫游)$/.exec(t);
      if (m) return (m[1]?'오늘의 추천 · ':'')+'「'+m[2]+'」'+(m[3]==='听起'?'부터 듣기':'로 무한 믹스 시작');
      m = /^听(.+?)热门精选$/.exec(t);
      if (m) return m[1]+' 인기곡 듣기';
      m = /^(?:每日(.+)推荐|(.+)日推)$/.exec(t);
      if (m && ko.has(m[1]||m[2])) return '오늘의 '+ko.get(m[1]||m[2])+' 추천';
      if (t==='你的红心歌曲和更多相似推荐'||t==='从你喜欢的歌听起') return ko.get(t);
    }
  }
  function localized(el, raw, attr) {
    if (!raw || raw.length > 220 || !/[一-龥]/.test(raw)) return;
    const t = raw.trim();
    if (el.closest(ignore) && !(attr === 'placeholder' && el.matches('textarea') && !el.parentElement?.closest(ignore))) return;
    if (el.closest('[data-testid="tid_playlist_title"]') && t !== '我喜欢的音乐') return;
    if (!attr && /^(专辑|歌手|来源)：$/.test(t) && el.matches('.info-line > .info')) return ko.get(t.slice(0,-1)) + ' · ';
    if (!attr && t === '发布' && el.closest('#page_pc_album .time')) return ' 발매';
    let result = lookup(t);
    if (!result || t==='你的红心歌曲和更多相似推荐' || t==='从你喜欢的歌听起') {
      const specific = contextual(el,t);
      if (specific) return raw.replace(t,()=>specific);
    }
    if (!result) return;
    const fallback = ['未知歌曲', '未知歌手', '未知专辑'].includes(t);
    if (!fallback && el.closest(media) && !(t==='听过的有声书' && el.closest('[class*="AudioBookMetaCardWrapper"]'))) return;
    if (!fallback && el.closest(track) && !el.closest(tag) && (!attr || attr === 'title')) return;
    if (t === '关闭' && el.closest('label,[role="radio"]')) result = '끄기';
    if ((t === '创建' || t === '更新') && el.matches('.time') && /\d{4}[-/.]/.test(el.textContent))
      result = t === '创建' ? ' 생성' : ' 업데이트';
    return raw.replace(t, () => result);
  }
  function update(node, attr) {
    if (node.nodeType === 3 && node.parentElement) {
      if (watch(node)) return;
      const next = localized(node.parentElement, node.data);
      if (next) node.data = next;
    } else if (node.nodeType === 1) {
      if (!attr && node.matches('#topArea,.vinyl-page-bar-wrapper,.vinyl-page-bar-wrapper .title-container')) {
        const store = watch.album(node);
        if (store) { try { connectDownloads(store); } catch {} }
        try { installMenu(); } catch {}
      }
      if (!attr && node.matches('.two-line .title,.info-line .info.artist > span')) watch.player(node);
      if (node.matches('#topArea > .title')) node.parentElement.setAttribute('data-neteasekr-logo','');
      for (const name of attr ? [attr] : attrs) {
        if (watch(node, name)) continue;
        const next = localized(node, node.getAttribute(name), name);
        if (next) node.setAttribute(name, next);
      }
    }
  }
  function scan(node) {
    update(node);
    if (node.nodeType === 3) return;
    const walk = document.createTreeWalker(node, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
    while (walk.nextNode()) update(walk.currentNode);
  }
  function style() {
    if (!document.head || document.getElementById('neteasekr-style')) return;
    const css = document.createElement('style');
    css.id = 'neteasekr-style';
    css.textContent = `
      .neteasekr-links a:hover { text-decoration:underline }
      #topArea[data-neteasekr-logo] > .title { display:none !important }
      #topArea[data-neteasekr-logo]::after {
        content:"넷이즈 뮤직"; margin-left:6px; font-size:17px; letter-spacing:-.5px; font-weight:700; white-space:nowrap;
      }
    `;
    document.head.append(css);
  }
  const observer = new MutationObserver(records => {
    for (const r of records) {
      if (r.type === 'childList') {
        if (r.target.id === 'topArea' && !r.target.querySelector('.title')) r.target.removeAttribute('data-neteasekr-logo');
        for (const added of r.addedNodes) if (added.isConnected) scan(added);
        if (r.target.isConnected && r.target.matches?.('.two-line .title,.info-line .info.artist > span')) watch.player(r.target);
      } else if (r.target.isConnected) update(r.target, r.attributeName);
    }
  });
  window[key] = observer;
  observer.observe(document, {subtree:true, childList:true, characterData:true, attributes:true, attributeFilter:attrs});
  style();
  if (!document.head) document.addEventListener('DOMContentLoaded', style, {once:true});
  scan(document);
  return true;
}
