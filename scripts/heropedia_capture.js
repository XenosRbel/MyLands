// Heropedia capture. Paste the blocks into the browser console on
// https://ru.mlgame.org/robots.txt?viewType=HEROES&clientType=html
// Any same-origin static URL works. The query string selects the view.
// Start scripts/heropedia_recv.py first.
//
// Block 1: load the app into this window and save every FHeroConfig response (one per server tab).
// Use viewType=ARTIFACTS in the URL for the artifact catalog.
const html = await (await fetch('/heropedia?viewType=HEROES&clientType=html')).text();
const hook = `<script>(function(){var n=0,o=XMLHttpRequest.prototype.send;XMLHttpRequest.prototype.send=function(){
  this.addEventListener('load',function(){var t=(this.responseType===''||this.responseType==='text')?this.responseText:null;
  if(t&&t.indexOf('FHeroConfig')>-1)fetch('http://127.0.0.1:8799/cfg_'+(++n)+'.json',{method:'POST',body:t})});
  return o.apply(this,arguments)}})()<\/script>`;
document.open(); document.write(html.replace(/<head[^>]*>/i, m => m + hook)); document.close();

// Block 2, after the page is drawn (about 20 s): click each tab to load its config and read the tooltips.
// Tab 0 is the config sent at start. Tab 4 (Героический) repeats it.
// Tab 4 with legend=true adds the legendary classes.
window.__crawl = async function (tabIdx, legend) {
  const LV = [1, 3, 5], sleep = ms => new Promise(r => setTimeout(r, ms));
  const P = (e, t) => {
    const r = e.getBoundingClientRect();
    e.dispatchEvent(new (t.startsWith('pointer') ? PointerEvent : MouseEvent)(t, { bubbles: true, cancelable: true, view: window,
      button: 0, clientX: r.x + r.width / 2, clientY: r.y + r.height / 2 }));
  };
  const click = e => ['pointerdown', 'mousedown', 'pointerup', 'mouseup', 'click'].forEach(t => P(e, t));
  const tip = () => [...document.querySelectorAll('.tooltip')].map(e => e.innerText.replace(/\s*\n\s*/g, ' / ').trim()).filter(Boolean).join(' || ');
  // Each skill is two stacked images (frame, icon). The icon is the second one.
  const skills = () => [...document.querySelectorAll('.jewel.image')].filter(e => /SkillAssets/.test(e.getAttribute('style') || ''))
    .filter((_, i) => i % 2 == 1).map(e => ({ e, r: e.getBoundingClientRect(),
      st: (e.getAttribute('style').match(/url\("([^"]+)"\)\s*(-?\d+)px\s*(-?\d+)px/) || []).slice(1).join(',') }));
  let prev = '', prevE = null;
  const hover = async e => {
    if (prevE) { P(prevE, 'mouseout'); P(prevE, 'mouseleave'); }
    prevE = e;
    ['mouseover', 'mouseenter', 'mousemove'].forEach(t => P(e, t));
    let s = '';
    for (let i = 0; i < 40; i++) { await sleep(25); s = tip(); if (s && s !== prev) break; }
    prev = s;
    return s;
  };
  const tabs = [...document.querySelectorAll('.tabbarbutton')];
  click(tabs[tabIdx]); await sleep(4000);
  if (legend !== undefined) {
    const cb = document.querySelector('input[type=checkbox]');
    if (cb && cb.checked !== legend) { cb.click(); await sleep(2000); }
  }
  const setRadio = async (name, v) => {
    const i = document.querySelector(`input[name=${name}][value="${v}"]`);
    if (i && !i.checked) { i.click(); await sleep(250); }
  };
  const btn = () => document.querySelector('.jewel.combobox button');
  const items = async () => { click(btn()); await sleep(250); return [...document.querySelectorAll('.combobox-popup.open li')]; };
  for (const cls of [...document.querySelectorAll('input[name=heroClasses]')].map(i => i.value)) {
    const rec = { tab: tabIdx, tabName: tabs[tabIdx].innerText, legend: !!legend, cls, base: {}, branches: {}, branchNames: [] };
    await setRadio('heroClasses', cls); await sleep(600);
    await setRadio('baseSkillLevels', 1); await setRadio('specialitySkillLevels', 1);
    const cy = document.querySelector('.jewel.combobox').getBoundingClientRect().y;
    for (const bl of LV) {
      await setRadio('baseSkillLevels', bl);
      rec.base[bl] = [];
      for (const s of skills().filter(s => s.r.y < cy)) rec.base[bl].push({ st: s.st, tip: await hover(s.e) });
    }
    await setRadio('baseSkillLevels', 1);
    rec.branchNames = (await items()).map(l => l.innerText.trim());
    click(btn()); await sleep(200);
    for (let b = 0; b < rec.branchNames.length; b++) {
      click((await items())[b]); await sleep(450);
      const out = { levels: {}, adv: [] }, isAdv = s => s.r.y > cy + 300;
      for (const sl of LV) {
        await setRadio('specialitySkillLevels', sl);
        out.levels[sl] = [];
        for (const s of skills().filter(s => s.r.y > cy && !isAdv(s))) out.levels[sl].push({ st: s.st, tip: await hover(s.e) });
      }
      await setRadio('specialitySkillLevels', 1);
      for (const s of skills().filter(isAdv)) out.adv.push({ st: s.st, tip: await hover(s.e) });
      rec.branches[rec.branchNames[b]] = out;
    }
    await fetch(`http://127.0.0.1:8799/crawl_${tabIdx}${legend ? 'L' : ''}_${cls}.json`, { method: 'POST', body: JSON.stringify(rec) });
  }
};
// for (const t of [0, 1, 2, 3]) await window.__crawl(t); await window.__crawl(4, true);   // about 25 min
