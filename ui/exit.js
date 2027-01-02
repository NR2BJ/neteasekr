(() => {
  'use strict';
  if (window !== window.top || location.protocol !== 'orpheus:' ||
      location.host !== 'orpheus' || !/^\/(?:pub\/)?(?:v?\d+(?:\.\d+)*\/)?(app|index)(?:[.-][0-9a-f]{6,64})?\.html$/i.test(location.pathname)) return;

  // Read the same live setting used by NetEase's main window controls.
  // A stale React render, a different close button or an unknown option cannot opt in.
  function exits(icon) {
    const key = Object.keys(icon).find(k => k.startsWith('__reactFiber$') || k.startsWith('__reactInternalInstance$'));
    let f = icon[key];
    if (!f) return false;
    let root = f;
    while (root.return) root = root.return;
    if (root.stateNode?.current !== root) f = f.alternate;
    let rendered;
    for (; f; f = f.return) {
      const p = f.memoizedProps;
      if (p?.closeFrameType !== undefined) rendered = p.closeFrameType;
      const store = p?.value?.store;
      if (typeof store?.getState === 'function')
        return rendered === 'exit' && store.getState()?.setting?.closeFrameType === 'exit';
    }
    return false;
  }
  return new Promise(resolve => {
    function click(event) {
      if (!event.isTrusted || event.button !== 0) return;
      const icon = event.target?.closest?.('[class*="WindowOpBarContainer_"] > .cmd-icon-close');
      if (!icon) return;
      window.removeEventListener('click', click, true);
      let mode = 'cancel';
      try { if (exits(icon)) mode = 'exit'; } catch {}
      resolve(mode);
    }
    window.addEventListener('click', click, true);
  });
})()
