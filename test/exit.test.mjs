import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {runInNewContext} from 'node:vm';

const script=readFileSync(new URL('../ui/exit.js',import.meta.url),'utf8');
function setup(pathname='/pub/app.html') {
  let listener;
  const window={addEventListener:(_,f)=>listener=f, removeEventListener:()=>listener=null};
  window.top=window;
  const result=runInNewContext(script,{window,location:{protocol:'orpheus:',host:'orpheus',pathname}});
  const click=(rendered,live,trusted=true)=>{
    const store={getState:()=>({setting:{closeFrameType:live}})};
    const root={memoizedProps:{value:{store}}};
    root.stateNode={current:root};
    const icon={__reactInternalInstance$test:{return:root,memoizedProps:{closeFrameType:rendered}}};
    listener({isTrusted:trusted,button:0,target:{closest:()=>icon}});
  };
  return {result,click};
}
test('메인 창의 실제 클릭과 두 종료 설정이 모두 일치해야 한다',async()=>{
  for(const [rendered,live,want] of [['exit','exit','exit'],['tray','tray','cancel'],['exit','tray','cancel'],['tray','exit','cancel'],['exit',undefined,'cancel'],[undefined,undefined,'cancel']]){
    const {result,click}=setup();
    click('exit','exit',false);
    click(rendered,live);
    assert.equal(await result,want);
  }
  assert.equal(setup('/pub/subApp.html').result,undefined);
  assert.equal(setup('/login.html').result,undefined);
});
