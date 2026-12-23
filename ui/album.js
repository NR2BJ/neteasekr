function albumFallback(fiberOf, lookup) {
  'use strict';
  const installed = new WeakSet();
  let getTracks;
  // 앱에 이미 로드된 조회 함수만 사용한다. 배포마다 달라지는 모듈 번호는 고정하지 않는다.
  function trackReader() {
    if (getTracks) return getTracks;
    const chunks = window.webpackJsonp;
    if (!Array.isArray(chunks) || chunks.push === Array.prototype.push) return;
    const key = 'neteasekrAlbum' + Date.now();
    let runtime;
    const entry = [[],{[key]:(module,exports,require)=>{runtime=require}},[[key]]];
    try {
      chunks.push(entry);
      if (!runtime?.m || !runtime.c) return;
      for (const id of Object.keys(runtime.c)) {
        const source = runtime.m[id]?.toString() || '';
        if (!source.includes('/api/album/privilege')) continue;
        const name = source.match(/(\w+)=Object\([\w.]+\)\(\{url:"\/api\/album\/privilege"/)?.[1];
        if (!name) continue;
        const match = Array.from(source.matchAll(/\.d\(\w+,"(\w+)",\(function\(\)\{return (\w+)\}\)\)/g))
          .find(m=>m[2]===name);
        const fn = match && runtime.c[id].exports[match[1]];
        if (typeof fn === 'function') return getTracks = fn;
      }
    } finally {
      if (chunks[chunks.length-1]===entry) chunks.pop();
      if (runtime?.m) delete runtime.m[key];
      if (runtime?.c) delete runtime.c[key];
    }
  }
  async function albumTracks(id) {
    const read = trackReader();
    if (!read) return [];
    let timeout;
    try {
      const response = await Promise.race([read({id}), new Promise(resolve=>{
        timeout = setTimeout(resolve,5000);
      })]);
      if (response?.code !== 200 || !Array.isArray(response.data)) return null;
      return response.data;
    } finally {
      clearTimeout(timeout);
    }
  }

  function connect(store) {
    if (!store || installed.has(store) || typeof store.dispatch !== 'function' ||
        typeof store.getState !== 'function' || !Object.getOwnPropertyDescriptor(store,'dispatch')?.writable) return;
    const dispatch = store.dispatch;
    let latest = 0;
    function active(id, seq) {
      const page = store.getState()?.['page:album'];
      return seq === latest && String(page?.id) === id && !!page?.entities;
    }
    function ready(id) {
      const album = store.getState()?.['page:album']?.entities?.[id];
      return String(album?.id) === id && !!album.name && !!album.tracks?.length;
    }
    async function recover(result, id, seq) {
      try {
        // 로그인, 권한, 연결 오류에는 원래 안내를 유지한다.
        const error = result?.error;
        if (error?.code !== 404 || error.status !== 200 || !active(id,seq)) return result;
        const url = new URL(error.url);
        if (url.protocol !== 'https:' || !/(^|\.)music\.163\.com$/.test(url.hostname) ||
            !/^\/(?:eapi|api)\/album\/v[34]\/detail$/.test(url.pathname)) return result;
        // 뒤로 가면 앱이 앨범을 먼저 복원하고 이어서 같은 조회를 다시 보낸다.
        if (ready(id)) return {};
        const rows = await albumTracks(id);
        if (!active(id,seq)) return result;
        if (ready(id)) return {};
        if (!rows) return result;
        const rights = new Map(rows.map(row=>[String(row.id),row]));
        if (rights.size !== rows.length || rights.size>500) return result;
        const data = await lookup(id,Array.from(rights.keys()));
        if (!active(id,seq)) return result;
        if (ready(id)) return {};
        if (data?.id !== id || !data.tracks?.length || !data.artists?.length) return result;
        const {id:albumId,name,picUrl,artists} = data;
        const album = {id:albumId,name,picUrl,artists,artist:artists[0],alias:data.alias||[],transNames:[]};
        const tracks = data.tracks.map(t=>({...t,album,alias:t.alias||[],transNames:[],privilege:rights.get(t.id)}));
        // 앱의 앨범 화면 상태만 채운다. 곡 DB에 쓰거나 재생 권한을 만들지 않는다.
        dispatch.call(store,{type:'page:album/setItem',payload:{
          ...data,...album,tracks,trackCount:tracks.length,size:tracks.length
        }});
        if (ready(id)) return {};
      } catch {}
      return result;
    }
    store.dispatch = function(action) {
      const result = dispatch.apply(this,arguments);
      if (action?.type !== 'page:album/requestAlbumDetail' || typeof result?.then !== 'function') return result;
      const id = String(action.payload?.id);
      if (!/^[1-9]\d{0,14}$/.test(id)) return result;
      const seq = ++latest;
      return result.then(value=>recover(value,id,seq));
    };
    installed.add(store);
  }
  return el => {
    for (let f=fiberOf(el); f; f=f.return) {
      const props = f.memoizedProps;
      const store = props?.value?.store || props?.store;
      if (store?.getState && store?.dispatch) {
        connect(store);
        return;
      }
    }
  };
}
