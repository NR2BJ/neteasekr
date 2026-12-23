function downloadTags(loadedModules, lookup, completed) {
  'use strict';
  let installed = false;
  const valid = id=>/^[1-9]\d{0,14}$/.test(String(id));
  const blank = value=>!value || ['undefined','未知','未知歌曲','未知歌手','未知专辑'].includes(value);

  // 사용자가 이미 추가한 일반 곡만 대상으로 한다. 기존 파일, 로컬·클라우드 곡과 권한은 건드리지 않는다.
  function queued(store,row) {
    if (row?.type!=='track' || row.state!==0 || row.relativePath || row.newRelativePath ||
        !valid(row.trackId) || row.id!=='track-'+row.trackId) return;
    const id=String(row.trackId);
    const map=store.getState()?.download?.trackMap;
    const task=map?.get(row.trackId) || map?.get(id);
    const track=task?.origin;
    if (!track || task.offlineId!==row.id || task.download?.state!==0 || task.path ||
        String(track.id)!==id || String(row.detail?.id)!==id || track.songType===1 ||
        track.privilege?.cloudSong || track.isLocalTrack || track.programId ||
        [track.privilege?.id,row.detail.privilege?.id,row.typeExtra?.id].some(v=>v!=null && String(v)!==id)) return;
    if (blank(track.name) || !track.artists?.some(a=>!blank(a?.name)) || blank(track.album?.name)) return task;
  }

  function merge(track,song) {
    const album=track.album||{};
    const pic=song.cover?.split('?')[0];
    const artists=track.artists?.some(a=>!blank(a?.name)) ? track.artists : song.people;
    return {...track,
      name:blank(track.name)?song.name:track.name, artists,
      duration:track.duration||song.duration, position:track.position||song.position||0,
      cd:track.cd||song.disc||'', album:{...album,id:song.albumId,
        name:blank(album.name)?song.album:album.name, publishTime:album.publishTime||song.publishTime,
        artists:album.artists?.length?album.artists:(song.albumArtists||[]),
        picUrl:album.picUrl||pic||'', picId:album.picId||pic?.match(/\/(\d+)\.\w+$/)?.[1]||''
      }
    };
  }

  // 앱이 대기열을 만든 뒤 저장할 행을 모으는 시점이다. 실제 SQLite 트랜잭션은 이 호출 뒤에 시작된다.
  function install(db,store) {
    const original=db.put;
    db.put=function(options) {
      const args=arguments;
      if (options?.tableName!=='offlineTrack' || !Array.isArray(options.rows) || !Array.isArray(options.retTrans))
        return original.apply(this,args);
      let jobs;
      try {
        jobs=options.rows.map(row=>({row,task:queued(store,row),id:String(row?.trackId)})).filter(j=>j.task);
      } catch { return original.apply(this,args); }
      if (!jobs.length) return original.apply(this,args);
      const prepare=async()=>{
        const songs=await lookup([...new Set(jobs.map(j=>j.id))]);
        const updates=new Map();
        for (const {id,task,row} of jobs) {
          const song=songs.get(id);
          if (queued(store,row)!==task || !song?.name || !song.people?.length || !song.album ||
              !valid(song.albumId) || [task.origin,row.detail,row.typeExtra].some(t=>
                valid(t?.album?.id) && String(t.album.id)!==song.albumId)) continue;
          const origin=merge(task.origin,song);
          const detail=merge(row.detail,song);
          const saved={...row,detail,trackName:origin.name,artistName:origin.artists[0].name,
            albumId:'album'+origin.album.id,albumName:origin.album.name};
          if (row.typeExtra) saved.typeExtra=merge(row.typeExtra,song);
          updates.set(row,{task,origin,saved});
        }
        return updates;
      };
      return prepare().catch(()=>new Map()).then(async updates=>{
        if (!updates.size) return original.apply(this,args);
        const rows=options.rows.map(row=>updates.get(row)?.saved||row);
        const result=await original.call(this,{...options,rows});
        // 원본 재생목록 객체를 수정하면 다른 화면에도 영향이 가므로 작업용 복사본만 교체한다.
        for (const [row,{task,origin}] of updates) {
          if (queued(store,row)===task) task.origin=origin;
        }
        return result;
      });
    };
    installed=true;
  }

  // 앱이 직접 저장한 일반 FLAC만 후처리한다.
  function onSaved(storage,store) {
    const original=storage.addId3;
    storage.addId3=function(options) {
      const result=original.apply(this,arguments);
      try {
        const match=/^track-([1-9]\d{0,14})-image$/.exec(options?.id);
        const path=options?.ext?.media_rel_path;
        if (!match || !result?.then || options.ext?.encrypt || options.ext?.decrypt ||
            typeof path!=='string' || !/\.flac$/i.test(path)) return result;
        const id=match[1], map=store.getState()?.download?.trackMap;
        const task=map?.get(id)||map?.get(Number(id));
        const t=task?.origin;
        if (task?.offlineId!=='track-'+id || String(t?.id)!==id || t.songType===1 ||
            t.privilege?.cloudSong || t.isLocalTrack || (t.privilege?.id!=null && String(t.privilege.id)!==id)) return result;
        const a=t.album||{};
        const info={
          name:blank(t.name)?'':t.name, artists:(t.artists||[]).map(x=>x.name).filter(n=>!blank(n)).join(' / '),
          album:blank(a.name)?'':a.name,albumId:valid(a.id)?String(a.id):'',
          albumArtists:(a.artists||[]).map(x=>({name:x.name})),
          cover:a.picUrl||'',duration:Number(t.duration)||0,position:Number(t.position)||0,
          disc:String(t.cd||''),publishTime:Number(a.publishTime)||0
        };
        result.then(reply=>{
          if (reply?.status) completed({id,path,info});
        }).catch(()=>{});
      } catch {}
      return result;
    };
  }

  return store=>{
    if (installed) return;
    const runtime=loadedModules();
    if (!runtime) return;
    for (const mod of Object.values(runtime.c)) {
      const api=mod?.exports;
      if (!api || !Object.prototype.hasOwnProperty.call(api,'Database') ||
          !Object.prototype.hasOwnProperty.call(api,'Storage')) continue;
      if (typeof api.Database?.put==='function' && typeof api.Storage?.addId3==='function') {
        install(api.Database,store);
        onSaved(api.Storage,store);
        return;
      }
    }
  };
}
