// E2E for the CDP form-submission path: puppeteer-core connect ->
// newPage -> fill form controls -> submit -> read the server-side result.
// Usage: node puppeteer_form_e2e.js <webSocketDebuggerUrl> <fixtureBaseURL>
const puppeteer = require('puppeteer-core');

async function waitFor(fn, timeoutMs, what) {
  const start = Date.now();
  for (;;) {
    const v = await fn().catch(() => null);
    if (v) return v;
    if (Date.now() - start > timeoutMs) throw new Error('timeout waiting for ' + what);
    await new Promise((r) => setTimeout(r, 200));
  }
}

// フォーム部品に値を書き込み、input / change を配送する。
// 書き込めたか (読み戻し一致) を返す。
async function setValue(page, selector, value) {
  return page.evaluate((sel, v) => {
    const el = document.querySelector(sel);
    if (!el) return false;
    el.focus && el.focus();
    el.value = v;
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
    return el.value === v;
  }, selector, value);
}

// 送信を試み、/result へ遷移して JSON を読む。
// 標準の送信経路を順に試す: ボタンの click() → form.requestSubmit(btn)
// → form.submit()。どれかが実装されればこのスイートは通る。
// すべて失敗したら、利用できた経路の診断つきで例外にする。
async function submitAndRead(page, buttonSelector) {
  const onResult = async () => {
    const p = await page.evaluate(() => location.pathname).catch(() => '');
    return p === '/result';
  };
  const tryWait = async (ms) => {
    const start = Date.now();
    while (Date.now() - start < ms) {
      if (await onResult()) return true;
      await new Promise((r) => setTimeout(r, 150));
    }
    return onResult();
  };
  const routes = await page.evaluate((sel) => {
    const btn = document.querySelector(sel);
    const form = btn.form || document.querySelector('form');
    return {
      click: typeof btn.click,
      requestSubmit: typeof form.requestSubmit,
      submit: typeof form.submit,
    };
  }, buttonSelector);
  await page.evaluate((sel) => document.querySelector(sel).click(), buttonSelector);
  if (await tryWait(2500)) return readResult(page);
  if (routes.requestSubmit === 'function') {
    await page.evaluate((sel) => {
      const btn = document.querySelector(sel);
      (btn.form || document.querySelector('form')).requestSubmit(btn);
    }, buttonSelector);
    if (await tryWait(2500)) return readResult(page);
  }
  if (routes.submit === 'function') {
    await page.evaluate(() => document.querySelector('form').submit());
    if (await tryWait(2500)) return readResult(page);
  }
  throw new Error('no working submit route (routes=' + JSON.stringify(routes) + ')');
}

async function readResult(page) {
  const text = await page.evaluate(() => document.querySelector('#out').textContent);
  return JSON.parse(text);
}

let failures = 0;
function check(name, cond, detail) {
  if (cond) {
    console.log('PASS ' + name);
  } else {
    failures++;
    console.log('FAIL ' + name + (detail ? ' :: ' + detail : ''));
  }
}
function expectParams(name, got, want) {
  const ok = Object.entries(want).every(([k, v]) => got.params[k] === v);
  check(name, ok, 'got=' + JSON.stringify(got.params) + ' want>=' + JSON.stringify(want));
}

(async () => {
  const ws = process.argv[2];
  const BASE = process.argv[3];
  if (!ws || !BASE) {
    console.error('usage: node puppeteer_form_e2e.js <webSocketDebuggerUrl> <fixtureBaseURL>');
    process.exit(2);
  }
  try {
    const browser = await puppeteer.connect({ browserWSEndpoint: ws });
    const page = await browser.newPage();
    const goto = (p) => page.goto(BASE + p, { waitUntil: 'load', timeout: 20000 });

    const run = async (name, fn) => {
      try {
        await fn();
      } catch (e) {
        failures++;
        console.log('FAIL ' + name + ': ' + (e && e.message ? e.message : e));
      }
    };

    // 1. GET: 空の text input に書いて送信
    await run('case1 get submit', async () => {
      await goto('/get-form');
      check('get: write accepted', await setValue(page, 'input[name=q]', 'hello-cdp'));
      const res = await submitAndRead(page, 'input[name=go]');
      check('get: method', res.method === 'GET', JSON.stringify(res));
      expectParams('get: params', res, { q: 'hello-cdp', go: 'Search' });
    });

    // 2. GET: 日本語の値が正しく往復する
    await run('case2 get japanese', async () => {
      await goto('/get-form');
      await setValue(page, 'input[name=q]', 'こんにちは世界');
      const res = await submitAndRead(page, 'input[name=go]');
      expectParams('get: japanese value', res, { q: 'こんにちは世界' });
    });

    // 3. POST: 既存値の再編集 (末尾に追記) と hidden の固定値
    await run('case3 post re-edit', async () => {
      await goto('/post-form');
      check('post: re-edit accepted', await page.evaluate(() => {
        const el = document.querySelector('input[name=title]');
        el.value = el.value + '-edit2';
        el.dispatchEvent(new Event('input', { bubbles: true }));
        el.dispatchEvent(new Event('change', { bubbles: true }));
        return el.value === 'old-title-edit2';
      }));
      const res = await submitAndRead(page, 'input[name=save]');
      check('post: method', res.method === 'POST', JSON.stringify(res));
      expectParams('post: re-edited title + hidden', res, { title: 'old-title-edit2', hid: 'fixed', save: 'yes' });
    });

    // 4. POST: textarea の改行と password の特殊文字
    await run('case4 post textarea/password', async () => {
      await goto('/post-form');
      await setValue(page, 'textarea[name=body]', 'line1\nline2');
      await setValue(page, 'input[name=pw]', 'p@ss w');
      const res = await submitAndRead(page, 'input[name=save]');
      expectParams('post: textarea newline + password chars', res, { body: 'line1\r\nline2', pw: 'p@ss w' });
    });

    // 5. POST: checkbox は未チェックなら送られず、チェックすると送られる
    await run('case5 checkbox', async () => {
      await goto('/post-form');
      let res = await submitAndRead(page, 'input[name=save]');
      check('post: checkbox absent when unchecked', !('chk' in res.params), JSON.stringify(res.params));
      await goto('/post-form');
      await page.evaluate(() => document.querySelector('input[name=chk]').click());
      res = await submitAndRead(page, 'input[name=save]');
      expectParams('post: checkbox checked', res, { chk: 'yes' });
    });

    // 6. POST: radio の切り替えと select の変更
    await run('case6 radio/select', async () => {
      await goto('/post-form');
      await page.evaluate(() => document.querySelector('input[name=r][value=b]').click());
      await setValue(page, 'select[name=sel]', 'b');
      const res = await submitAndRead(page, 'input[name=save]');
      expectParams('post: radio + select', res, { r: 'b', sel: 'b' });
    });

    // 7. POST multipart/form-data
    await run('case7 multipart', async () => {
      await goto('/multi-form');
      await setValue(page, 'input[name=m]', 'multi-value');
      const res = await submitAndRead(page, 'input[name=send]');
      check('multipart: method', res.method === 'POST', JSON.stringify(res));
      expectParams('multipart: params', res, { m: 'multi-value', send: 'Send' });
    });

    // 8. fetch PUT (フォームではなく fetch API 経由)
    await run('case8 fetch PUT', async () => {
      await goto('/get-form');
      const res = await page.evaluate(async () => {
        const r = await fetch('/api', {
          method: 'PUT',
          headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
          body: 'name=put-value&n=42',
        });
        return await r.json();
      });
      check('fetch PUT: method', res.method === 'PUT', JSON.stringify(res));
      expectParams('fetch PUT: params', res, { name: 'put-value', n: '42' });
    });

    // 9. fetch DELETE
    await run('case9 fetch DELETE', async () => {
      await goto('/get-form');
      const res = await page.evaluate(async () => {
        const r = await fetch('/api?id=42&mode=hard', { method: 'DELETE' });
        return await r.json();
      });
      check('fetch DELETE: method', res.method === 'DELETE', JSON.stringify(res));
      expectParams('fetch DELETE: params', res, { id: '42', mode: 'hard' });
    });

    await browser.disconnect();
  } catch (e) {
    failures++;
    console.log('FAIL harness: ' + (e && e.message ? e.message : e));
  }
  if (failures === 0) {
    console.log('FORM E2E PASS');
    process.exit(0);
  }
  console.log('FORM E2E FAIL: ' + failures + ' failure(s)');
  process.exit(1);
})();
