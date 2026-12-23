import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {JSDOM} from 'jsdom';
const load = file => readFileSync(new URL('../ui/'+file,import.meta.url),'utf8');
const dict = load('ko.txt');
const code = '('+load('translate.js')+')';
function setup(html, url='orpheus://orpheus/app.html#/playlist/123') {
  const {window:w} = new JSDOM(html, {url,runScripts:'outside-only'});
  const run=()=>w.eval(code)(dict,w.eval('('+load('details.js')+')'),w.eval('('+load('album.js')+')'));
  const ok=run();
  return {d:w.document,ok,run,w};
}
const tick = () => new Promise(resolve=>setImmediate(resolve));

test('사전 항목 중복과 빈 번역 확인',()=>{
  const keys = new Set();
  for(const line of dict.trim().split(/\r?\n/)){
    if (line.startsWith('#')) continue;
    const [zh,ko,...rest] = line.split('=');
    assert.ok(zh && ko && !rest.length && !keys.has(zh),line);
    keys.add(zh);
  }
  console.log('사전 항목 수',keys.size);
});

test('앱 내부의 허용한 화면에만 적용',()=>{
  for(const url of ['https://music.163.com/app.html','orpheus://orpheus/login.html','orpheus://other/app.html']){
    const {ok,d}=setup('<p>下载</p>',url);
    assert.equal(ok,false);
    assert.equal(d.body.textContent,'下载');
  }
  for(const file of ['pub/app.html','pub/subApp.html','app.html','index.html']){
    const {ok,d,run}=setup('<p>下载</p>','orpheus://orpheus/'+file);
    assert.ok(ok && run());
    assert.equal(d.body.textContent,'다운로드');
    assert.equal(d.querySelectorAll('#neteasekr-style').length,1);
  }
});

test('표시 문구와 속성만 바꾸고 버튼과 입력 내용 보존',()=>{
  const {d}=setup('<button title="下一首" aria-label="播放"> 播放全部 </button><input value="设置" placeholder="🔥大家都在搜 ミク"><textarea placeholder="说点什么吧">删除</textarea><div contenteditable>全部</div>');
  const btn=d.querySelector('button');
  assert.equal(btn.textContent,' 전체 재생 ');
  assert.equal(btn.title,'다음 곡');
  assert.equal(btn.getAttribute('aria-label'),'재생');
  assert.equal(d.querySelector('input').placeholder,'🔥인기 검색어 ミク');
  assert.equal(d.querySelector('input').value,'设置');
  assert.equal(d.querySelector('textarea').value,'删除');
  assert.equal(d.querySelector('textarea').placeholder,'내용을 입력하세요');
  assert.equal(d.querySelector('div').textContent,'全部');
});

test('가상 목록 행 재사용과 팝업 및 날짜 문맥',async()=>{
  const {d}=setup('<div class="time"></div><button>创建</button><b>收藏的歌单 2</b>');
  d.querySelector('.time').append('2026-01-01','创建');
  assert.equal(d.querySelector('b').textContent,'저장한 목록 2');
  d.querySelector('b').firstChild.data='评论(38)';
  d.querySelector('button').setAttribute('title','设置');
  d.body.insertAdjacentHTML('beforeend','<em>共 739 首</em><strong>快捷键</strong>');
  await tick();
  assert.equal(d.querySelector('.time').textContent,'2026-01-01 생성');
  assert.equal(d.querySelector('button').textContent,'만들기');
  assert.equal(d.querySelector('button').title,'설정');
  assert.equal(d.querySelector('b').textContent,'댓글 (38)');
  assert.equal(d.querySelector('em').textContent,'총 739곡');
  assert.equal(d.querySelector('strong').textContent,'단축키');
});

test('곡명, 가사, 댓글, 사용자 목록과 음질 표시 구분',()=>{
  const {d}=setup('<div data-testid="tid_track_title_cell"><h4 class="title">喜欢</h4><span class="tag">超清母带</span><h5 class="artists">时间</h5></div><div class="lyric-line">播放</div><div class="comment-content">推荐</div><div class="background"><span class="main">流行</span></div><h2 data-testid="tid_playlist_title">我的</h2><h2 data-testid="tid_playlist_title">我喜欢的音乐</h2>');
  assert.equal(d.body.textContent,'喜欢마스터时间播放推荐流行我的좋아하는 음악');
});

test('누락 안내만 번역하고 실제 정보로 교체되면 유지',async()=>{
  const {d}=setup('<div data-testid="tid_track_title_cell"><h4 class="title">未知歌曲</h4><h5 class="artists">未知歌手</h5></div>');
  assert.equal(d.body.textContent,'알 수 없는 곡알 수 없는 아티스트');
  d.querySelector('h4').textContent='喜欢';
  await tick();
  assert.equal(d.querySelector('h4').textContent,'喜欢');
});

test('업데이트로 달라진 버전 경로와 빌드 해시는 허용하고 다른 화면은 제외',()=>{
  for(const suffix of ['pub/3.2.1/app.d0ba76a.html?source=abc','v4/index-83bcda.html#/subApp.html','pub/v4/subApp.fedcba.html']){
    const {ok,d}=setup('<button>设置</button>','orpheus://orpheus/'+suffix);
    assert.equal(ok,true);
    assert.equal(d.body.textContent,'설정');
  }
  for(const suffix of ['pub/v4/login.html','pub/other/app.html','pub/app.login.html','pub/3.2/checkout.html','pub/%61pp.html']){
    assert.equal(setup('<button>设置</button>','orpheus://orpheus/'+suffix).ok,false);
  }
});

function missingRow(d, id) {
  const row=d.createElement('div');
  row.innerHTML='<h4 title="未知歌曲">未知歌曲</h4><h5>未知歌手</h5><span>未知专辑</span><time>00:00</time>';
  const data=Object.freeze({id,privilege:{id},artists:[]});
  const props={row:{primaryValue:String(id),data}};
  for(const el of row.children) el.__reactFiber$test={return:{memoizedProps:props}};
  d.body.append(row);
  return {row,props,data};
}
test('누락 정보만 합쳐서 조회하고 원본과 일반 곡은 유지',async t=>{
  const {w,d}=setup('<p>未知歌曲</p><time>00:00</time>');
  t.after(()=>w.close());
  const {row,data}=missingRow(d,101);
  const other=missingRow(d,202);
  other.props.row.data={...other.data,name:'기존 곡'};
  await tick();
  const bridge=w[Symbol.for('neteasekr.details')];
  assert.deepEqual(Array.from(await bridge.next(null)),['101']);
  bridge.next({'101':{name:'<b>喜欢</b>',artists:'시간',album:'앨범',duration:250498}});
  await tick();
  assert.equal(row.textContent,'<b>喜欢</b>시간앨범04:10');
  assert.equal(row.firstChild.title,'<b>喜欢</b>');
  assert.equal(d.querySelector('b'),null);
  assert.equal(data.name,undefined);
  assert.equal(d.querySelector('time').textContent,'00:00');
  assert.equal(other.row.firstChild.textContent,'알 수 없는 곡');
});
test('응답 전에 교체된 행, 실패한 조회와 뒤늦게 도착한 원본 정보',async t=>{
  const {w,d}=setup('');
  t.after(()=>w.close());
  const {row,props}=missingRow(d,101);
  const bridge=w[Symbol.for('neteasekr.details')];
  await tick();
  assert.deepEqual(Array.from(await bridge.next(null)),['101']);
  props.row={primaryValue:202,data:{id:202,privilege:{id:202},artists:[]}};
  assert.deepEqual(Array.from(await bridge.next({'101':{name:'이전 곡'}})),['202']);
  bridge.next({});
  assert.equal(row.firstChild.textContent,'알 수 없는 곡');
  row.firstChild.textContent='정상으로 갱신';
  await tick();
  assert.equal(row.firstChild.textContent,'정상으로 갱신');
});
test('권한 ID가 다른 곡은 건너뛰고 새로 그린 행은 기존 조회 결과 재사용',async t=>{
  const {w,d}=setup('');
  t.after(()=>w.close());
  const {row}=missingRow(d,101);
  const mismatch=missingRow(d,202);
  mismatch.props.row.data={id:202,privilege:{id:303}};
  await tick();
  const bridge=w[Symbol.for('neteasekr.details')];
  assert.deepEqual(Array.from(await bridge.next(null)),['101']);
  bridge.next({'101':{name:'곡명',artists:'가수',duration:183000,album:'앨범'}});
  row.remove();
  const again=missingRow(d,101);
  await new Promise(resolve=>setTimeout(resolve,100));
  assert.equal(again.row.textContent,'곡명가수앨범03:03');
  assert.equal(mismatch.row.firstChild.textContent,'알 수 없는 곡');
});

function coverFixture(t) {
  const {w,d}=setup('');
  t.after(()=>w.close());
  const requests=[];
  w.Image=function() {
    const img=d.createElement('img');
    requests.push(img);
    return img;
  };
  function add(id) {
    const item=missingRow(d,id);
    item.row.className='StyledTitleCell_test';
    const box=d.createElement('div');
    box.className='cover';
    box.innerHTML='<span class="placeholder"></span><button class="cover-play"></button>';
    box.__reactFiber$test={return:{memoizedProps:item.props}};
    item.row.prepend(box);
    return {...item,box};
  }
  return {requests,add,bridge:w[Symbol.for('neteasekr.details')]};
}
const coverInfo={name:'제목',cover:'https://p2.music.126.net/abc/123.jpg?param=160y160'};
test('표지를 불러온 뒤 해당 행에만 표시하고 재생 버튼과 원본 표지 유지',async t=>{
  const {requests,add,bridge}=coverFixture(t);
  const a=add(101), b=add(202);
  b.props.row.data={...b.data,album:{picUrl:'원본'}};
  await tick();
  await bridge.next(null);
  bridge.next({'101':coverInfo,'202':coverInfo});
  assert.equal(requests.length,1);
  const [img]=requests;
  assert.equal(img.src,coverInfo.cover);
  assert.equal(a.box.querySelector('img'),null);
  img.onload();
  assert.equal(img.nextSibling,a.box.querySelector('button'));
  assert.ok(a.box.querySelector('.placeholder'));
  assert.equal(img.style.pointerEvents,'none');
  assert.equal(b.box.querySelector('img'),null);
  a.props.row={primaryValue:303,data:{id:303,privilege:{id:303},artists:[]}};
  add(404);
  await new Promise(resolve=>setTimeout(resolve,100));
  assert.equal(a.box.querySelector('img'),null);
});
test('표지가 늦게 오거나 오류가 나도 다른 곡에 적용하지 않고 텍스트 유지',async t=>{
  const {requests,add,bridge}=coverFixture(t);
  const a=add(101), b=add(202);
  await tick();
  await bridge.next(null);
  bridge.next({'101':coverInfo,'202':{...coverInfo,cover:coverInfo.cover.replace('123','456')}});
  assert.equal(requests.length,2);
  a.props.row={primaryValue:303,data:{id:303,privilege:{id:303},artists:[]}};
  requests[0].onload();
  requests[1].onerror();
  assert.equal(a.box.querySelector('img'),null);
  assert.equal(b.box.querySelector('img'),null);
  assert.equal(b.row.querySelector('h4').textContent,'제목');
  assert.ok(b.box.querySelector('.placeholder'));
});

const linkedSong = {...coverInfo, album:'앨범명', albumId:'93', artists:'가수1 / 가수2',
  people:[{id:'91',name:'가수1'},{id:'92',name:'가수2'}]};
function connectView(elements,props,paths) {
  const history={listen(){},location:{pathname:'/playlist/1'},push(path){paths.push(path)}};
  const router={memoizedProps:{value:{history}}};
  for(const el of elements) el.__reactFiber$test={return:{memoizedProps:props,return:router}};
}
test('목록 참여자별 이동과 앨범 이동, 재사용 직후의 오래된 링크 차단',async t=>{
  const {w,d}=setup('');
  t.after(()=>w.close());
  const {row,props}=missingRow(d,101);
  const paths=[];
  connectView(row.children,props,paths);
  row.onclick=()=>paths.push('행 클릭');
  const bridge=w[Symbol.for('neteasekr.details')];
  await tick();
  await bridge.next(null);
  bridge.next({'101':linkedSong});
  await tick();
  const links=row.querySelectorAll('a');
  assert.equal(links.length,3);
  for(const link of links) link.click();
  props.row={primaryValue:202,data:{id:202,privilege:{id:202}}};
  links[0].click();
  assert.deepEqual(paths,['/userDetail/artist/91','/userDetail/artist/92','/album/93']);
});
test('목록 없이 현재 곡만으로 재생바와 펼친 화면의 제목, 개별 링크, 표지를 보완',async t=>{
  const {w,d}=setup('');
  t.after(()=>w.close());
  const paths=[],images=[];
  w.Image=function(){const img=d.createElement('img');images.push(img);return img};
  const bar=d.createElement('div');
  bar.innerHTML='<div class="side"><div class="left"><div class="miniVinylWrapper"></div><div class="title-container"><div class="title"><span>未知歌曲</span></div><div class="author"><span>未知歌手</span></div></div></div></div><time>00:00</time>';
  const props={resourceType:'track',curPlaying:{trackId:'101',track:{id:'101',artists:[]}},onlineResourceId:'101',resourceArtists:[]};
  connectView(bar.querySelectorAll('*'),props,paths);
  const full=d.createElement('div');
  full.innerHTML='<div class="two-line"><div class="title"><div class="label"></div><span class="label"></span></div></div><ul class="info-line"><li class="info album">未知</li><li class="info artist"><span></span></li></ul>';
  connectView(full.querySelectorAll('*'),{currentTrack:props.curPlaying.track,curPlaying:props.curPlaying},paths);
  d.body.append(bar,full);
  const bridge=w[Symbol.for('neteasekr.details')];
  await tick();
  assert.deepEqual(Array.from(await bridge.next(null)),['101']);
  bridge.next({'101':linkedSong});
  await tick();
  images[0].onload();
  assert.equal(bar.querySelector('.title').textContent,'제목');
  assert.equal(bar.querySelector('.author').textContent,'가수1 / 가수2');
  assert.ok(bar.querySelector('.miniVinylWrapper img'));
  assert.equal(bar.querySelector('time').textContent,'00:00');
  assert.equal(full.querySelector('.title').textContent,'제목');
  bar.querySelectorAll('.author a')[1].click();
  full.querySelector('.album a').click();
  full.querySelector('.artist a').click();
  assert.deepEqual(paths,['/userDetail/artist/92','/album/93','/userDetail/artist/91']);
});
test('펼친 재생 화면이 먼저 생성된 경우와 큰 표지, 다음 곡의 정상 정보 보존',async t=>{
  const {w,d}=setup('<div class="TrackTitleContainer_test"><div class="two-line"><div class="title"></div></div><ul class="info-line"><li class="info album">专辑：未知</li><li class="info artist">歌手：<span></span></li></ul></div><div class="cover-area"><div class="CenterImg_test Cover_test"></div></div>');
  t.after(()=>w.close());
  const images=[];
  w.Image=function(){const img=d.createElement('img');images.push(img);return img};
  const bar=d.createElement('div');
  bar.className='vinyl-page-bar-wrapper';
  bar.innerHTML='<span class="title-container"><span class="vinly-title">未知歌曲</span></span>';
  const props={resourceType:'track',curPlaying:{trackId:'101',track:{id:'101',artists:[]}}};
  connectView(bar.querySelectorAll('*'),props,[]);
  d.body.append(bar);
  await tick();
  const bridge=w[Symbol.for('neteasekr.details')];
  await bridge.next(null);
  bridge.next({'101':linkedSong});
  await tick();
  assert.equal(d.querySelector('.two-line').textContent,'제목');
  assert.equal(d.querySelector('.artist a').textContent,'가수1');
  assert.ok(images[0].src.endsWith('800y800'));
  images[0].onload();
  assert.ok(d.querySelector('.cover-area img'));
  props.curPlaying={trackId:'102',track:{id:102,name:'새 제목',artists:[{name:'새 가수'}],album:{picUrl:'원본'}}};
  bar.querySelector('.vinly-title').textContent='새 제목';
  d.querySelector('.two-line .title').textContent='새 제목';
  await new Promise(resolve=>setTimeout(resolve,1100));
  assert.equal(d.querySelector('.two-line').textContent,'새 제목');
  assert.equal(d.querySelector('.cover-area img'),null);
});

function albumPage() {
  const {w,d}=setup('<main></main>');
  const state={id:'56',entities:{}};
  const failure={error:{code:404,status:200,url:'https://interface.music.163.com/eapi/album/v4/detail'}};
  const store={
    getState:()=>({'page:album':state}),
    dispatch(action){
      if (action.type==='page:album/requestAlbumDetail') return Promise.resolve(action.value);
      if (action.type==='page:album/setItem') state.entities[action.payload.id]=action.payload;
      return action;
    }
  };
  const bar=d.createElement('div');
  bar.id='topArea';
  bar.__reactFiber$test={memoizedProps:{value:{store}}};
  d.body.append(bar);
  const request=(value=failure,id='56')=>store.dispatch({type:'page:album/requestAlbumDetail',payload:{id},value});
  return {w,state,failure,store,request,bridge:w[Symbol.for('neteasekr.details')]};
}
const sampleAlbum={id:'56',name:'앨범',artists:[{id:'98',name:'가수'}],tracks:[{id:'83',name:'곡'}]};
test('앱의 앨범 상세 404만 보완하고 일반 동작은 그대로 전달',async()=>{
  const {w,store,state,request,bridge,failure}=albumPage();
  await tick();
  const action={type:'page:album/setKeyword'};
  assert.equal(store.dispatch(action),action);
  for(const value of [{},null,{error:{...failure.error,code:403}},{error:{...failure.error,status:404}},{error:{...failure.error,url:'https://other.example/api/album/v3/detail'}}]){
    assert.equal(await request(value),value);
  }
  const pending=request();
  const job=await bridge.next(null);
  assert.equal(job.albumId,'56');
  bridge.next(sampleAlbum);
  assert.equal((await pending).error,undefined);
  assert.equal(state.entities['56'].tracks[0].album.name,'앨범');
  assert.equal(state.entities['56'].tracks[0].privilege,undefined);
  w.close();
});
test('앨범 전환, 내용 불일치, 조회 실패 시 늦은 응답을 버리고 원래 오류 보존',async()=>{
  for (const scenario of ['move','wrong','empty','native']) {
    const {w,state,request,bridge,failure}=albumPage();
    await tick();
    const pending=request();
    await bridge.next(null);
    if (scenario==='move') state.id='57';
    if (scenario==='native') state.entities['56']={id:'56',name:'앨범',tracks:[{name:'정상'}]};
    bridge.next(scenario==='empty'?null:scenario==='wrong'?{...sampleAlbum,id:'57'}:sampleAlbum);
    const result=await pending;
    if (scenario==='native') assert.equal(result.error,undefined);
    else assert.equal(result,failure);
    assert.equal(state.entities['56']?.tracks[0].name,scenario==='native'?'정상':undefined);
    w.close();
  }
});

test('뒤로 가기에서 넷이즈가 이미 복원한 같은 앨범은 추가 조회 없이 다시 표시',async()=>{
  const {w,state,request,failure}=albumPage();
  await tick();
  state.entities['56']=sampleAlbum;
  assert.equal((await request()).error,undefined);
  assert.equal(state.entities['56'],sampleAlbum);
  const denied={error:{...failure.error,code:403}};
  assert.equal(await request(denied),denied);
  w.close();
});
