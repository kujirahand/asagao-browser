// E2E for Issue #652: puppeteer-core connect -> newPage -> goto -> evaluate.
// Usage: node e2e.js <webSocketDebuggerUrl>
const puppeteer = require('puppeteer-core');
(async () => {
  const ws = process.argv[2];
  if (!ws) { console.error('usage: node e2e.js <webSocketDebuggerUrl>'); process.exit(2); }
  const browser = await puppeteer.connect({ browserWSEndpoint: ws });
  const page = await browser.newPage();
  await page.goto('http://127.0.0.1:18080/', { waitUntil: 'load', timeout: 20000 });
  const title = await page.title();
  const heading = await page.evaluate(() => document.querySelector('#h').textContent);
  const bodyText = await page.evaluate(() => document.body.innerText);
  console.log('title=' + title);
  console.log('heading=' + heading);
  console.log('bodyText-has-fixture=' + bodyText.includes('fixture-text-652'));
  if (title !== 'Asagao Fixture 652' || heading !== 'Hello CDP' || !bodyText.includes('fixture-text-652')) {
    console.log('E2E FAIL'); process.exit(1);
  }
  await browser.disconnect();
  console.log('E2E PASS');
})();
